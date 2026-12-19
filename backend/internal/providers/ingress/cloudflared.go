package ingress

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/homeops-dev/homeops/internal/providers/spi"
)

// CloudflareTunnelProvider implements spi.IngressProvider using Cloudflare Tunnel (cloudflared)
// and optional Cloudflare Zero Trust API ingress synchronization.
type CloudflareTunnelProvider struct {
	mu          sync.RWMutex
	ingressDir  string
	binary      string
	tunnelToken string
	accountID   string
	tunnelID    string
	apiToken    string
	apiBaseURL  string
	routes      map[string]spi.RouteSpec
	client      *http.Client
}

var _ spi.IngressProvider = (*CloudflareTunnelProvider)(nil)

// NewCloudflareTunnelProvider creates a Cloudflare Tunnel IngressProvider.
func NewCloudflareTunnelProvider(ingressDir string) *CloudflareTunnelProvider {
	p := &CloudflareTunnelProvider{
		ingressDir: ingressDir,
		binary:     "cloudflared",
		apiBaseURL: "https://api.cloudflare.com/client/v4",
		routes:     make(map[string]spi.RouteSpec),
		client:     &http.Client{Timeout: 8 * time.Second},
	}
	_ = p.loadRoutes()
	return p
}

// Meta returns provider metadata and JSON Schema.
func (p *CloudflareTunnelProvider) Meta() spi.ProviderMeta {
	return spi.ProviderMeta{
		ID:           "cloudflared",
		Category:     spi.CategoryIngress,
		DisplayName:  "Cloudflare Tunnel",
		Version:      "0.1.0",
		Description:  "Outbound-only public HTTPS ingress via cloudflared without needing a Public IP or port forwarding.",
		Capabilities: []string{"reverse_proxy", "public_tunnel", "no_public_ip"},
		ConfigSchema: json.RawMessage(`{
			"type": "object",
			"properties": {
				"tunnelToken": { "type": "string", "title": "Tunnel Token", "format": "secret" },
				"accountId": { "type": "string", "title": "Cloudflare Account ID (for API route sync)" },
				"tunnelId": { "type": "string", "title": "Cloudflare Tunnel ID (for API route sync & CNAME)" },
				"apiToken": { "type": "string", "title": "Cloudflare API Token (Tunnel:Edit, Optional)", "format": "secret" },
				"binary": { "type": "string", "title": "cloudflared Binary", "default": "cloudflared" }
			}
		}`),
	}
}

// Configure updates Cloudflare Tunnel settings and secrets.
func (p *CloudflareTunnelProvider) Configure(ctx context.Context, cfg map[string]any, secrets spi.SecretReader) error {
	p.mu.Lock()
	defer p.mu.Unlock()

	if b, ok := cfg["binary"].(string); ok && strings.TrimSpace(b) != "" {
		p.binary = strings.TrimSpace(b)
	}
	if a, ok := cfg["accountId"].(string); ok {
		p.accountID = strings.TrimSpace(a)
	}
	if tid, ok := cfg["tunnelId"].(string); ok {
		p.tunnelID = strings.TrimSpace(tid)
	}
	if tt, ok := cfg["tunnelToken"].(string); ok && strings.TrimSpace(tt) != "" {
		p.tunnelToken = strings.TrimSpace(tt)
	} else if secrets != nil {
		if val, err := secrets.Get(ctx, "providers.ingress.cloudflared.tunnelToken"); err == nil && val != "" {
			p.tunnelToken = val
		}
	}
	if ak, ok := cfg["apiToken"].(string); ok && strings.TrimSpace(ak) != "" {
		p.apiToken = strings.TrimSpace(ak)
	} else if secrets != nil {
		if val, err := secrets.Get(ctx, "providers.ingress.cloudflared.apiToken"); err == nil && val != "" {
			p.apiToken = val
		}
	}
	if p.tunnelToken != "" && (p.accountID == "" || p.tunnelID == "") {
		if acc, tid := parseTunnelTokenIDs(p.tunnelToken); acc != "" || tid != "" {
			if p.accountID == "" {
				p.accountID = acc
			}
			if p.tunnelID == "" {
				p.tunnelID = tid
			}
		}
	}
	return nil
}

func parseTunnelTokenIDs(token string) (accountID, tunnelID string) {
	raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(token))
	if err != nil {
		raw, err = base64.RawStdEncoding.DecodeString(strings.TrimSpace(token))
		if err != nil {
			return "", ""
		}
	}
	var payload struct {
		A string `json:"a"`
		T string `json:"t"`
	}
	if json.Unmarshal(raw, &payload) != nil {
		return "", ""
	}
	return strings.TrimSpace(payload.A), strings.TrimSpace(payload.T)
}

// TunnelCNAMETarget returns `<tunnelId>.cfargotunnel.com` when tunnelId is configured.
func (p *CloudflareTunnelProvider) TunnelCNAMETarget() string {
	p.mu.RLock()
	defer p.mu.RUnlock()
	if p.tunnelID == "" {
		return ""
	}
	return p.tunnelID + ".cfargotunnel.com"
}

// HealthCheck inspects tunnel configuration, Cloudflare API status (if configured), or local cloudflared process.
func (p *CloudflareTunnelProvider) HealthCheck(ctx context.Context) (spi.HealthStatus, error) {
	p.mu.RLock()
	bin := p.binary
	tunnelToken := p.tunnelToken
	accountID := p.accountID
	tunnelID := p.tunnelID
	apiToken := p.apiToken
	apiBase := p.apiBaseURL
	p.mu.RUnlock()

	hasAPI := accountID != "" && tunnelID != "" && apiToken != ""
	if tunnelToken == "" && !hasAPI {
		return spi.HealthStatus{
			State:     spi.HealthDegraded,
			Message:   "cloudflared tunnelToken not configured",
			CheckedAt: time.Now(),
		}, nil
	}

	if hasAPI {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, fmt.Sprintf("%s/accounts/%s/cfd_tunnel/%s", apiBase, accountID, tunnelID), nil)
		if err == nil {
			req.Header.Set("Authorization", "Bearer "+apiToken)
			resp, err := p.client.Do(req)
			if err == nil {
				defer resp.Body.Close()
				if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
					return spi.HealthStatus{
						State:     spi.HealthDegraded,
						Message:   fmt.Sprintf("Cloudflare Tunnel API auth failed (HTTP %d)", resp.StatusCode),
						CheckedAt: time.Now(),
					}, nil
				}
				var parsed struct {
					Success bool `json:"success"`
					Result  struct {
						Status string `json:"status"`
						Name   string `json:"name"`
					} `json:"result"`
				}
				if json.NewDecoder(resp.Body).Decode(&parsed) == nil && parsed.Success {
					if strings.EqualFold(parsed.Result.Status, "healthy") {
						name := parsed.Result.Name
						if name == "" {
							name = tunnelID
						}
						return spi.HealthStatus{
							State:     spi.HealthHealthy,
							Message:   fmt.Sprintf("Cloudflare Tunnel %s active", name),
							CheckedAt: time.Now(),
						}, nil
					}
					if isCloudflaredRunning(ctx) {
						return spi.HealthStatus{
							State:     spi.HealthHealthy,
							Message:   "cloudflared process running (status: " + parsed.Result.Status + ")",
							CheckedAt: time.Now(),
						}, nil
					}
					return spi.HealthStatus{
						State:     spi.HealthDegraded,
						Message:   fmt.Sprintf("Cloudflare Tunnel is %s (service not running); choose Start Cloudflare Tunnel or deploy the cloudflared app", parsed.Result.Status),
						CheckedAt: time.Now(),
					}, nil
				}
			}
		}
	}

	if isCloudflaredRunning(ctx) {
		return spi.HealthStatus{
			State:     spi.HealthHealthy,
			Message:   "cloudflared tunnel process running",
			CheckedAt: time.Now(),
		}, nil
	}
	if _, ok := resolveCloudflaredBinary(bin); !ok {
		return spi.HealthStatus{
			State:     spi.HealthDegraded,
			Message:   "cloudflared binary not installed on host PATH; install cloudflared or deploy the cloudflared app from the Catalog",
			CheckedAt: time.Now(),
		}, nil
	}
	return spi.HealthStatus{
		State:     spi.HealthDegraded,
		Message:   "cloudflared tunnel is not running; choose Start Cloudflare Tunnel or deploy the cloudflared app",
		CheckedAt: time.Now(),
	}, nil
}

// StartService launches cloudflared with the configured tunnelToken on the host.
func (p *CloudflareTunnelProvider) StartService(ctx context.Context) error {
	if isCloudflaredRunning(ctx) {
		return nil
	}
	p.mu.RLock()
	bin := p.binary
	token := p.tunnelToken
	p.mu.RUnlock()

	if token == "" {
		return errors.New("Tunnel Token is required before starting cloudflared")
	}
	resolved, ok := resolveCloudflaredBinary(bin)
	if !ok {
		return errors.New("cloudflared binary not found on host PATH; install cloudflared or deploy the cloudflared app from the Catalog")
	}
	cmd := exec.Command(resolved, "tunnel", "--no-autoupdate", "run", "--token", token)
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("start cloudflared: %w", err)
	}
	return nil
}

// ApplyRoute adds/updates a tunnel ingress route and syncs to Cloudflare Zero Trust API if configured.
func (p *CloudflareTunnelProvider) ApplyRoute(ctx context.Context, route spi.RouteSpec) error {
	if route.ID == "" || route.Hostname == "" || route.Upstream == "" {
		return fmt.Errorf("route id, hostname, and upstream are required")
	}
	p.mu.Lock()
	p.routes[route.ID] = route
	err := p.persistLocked()
	p.mu.Unlock()
	if err != nil {
		return err
	}
	return p.syncRemoteConfig(ctx)
}

// RemoveRoute deletes a tunnel ingress route and syncs to Cloudflare Zero Trust API if configured.
func (p *CloudflareTunnelProvider) RemoveRoute(ctx context.Context, routeID string) error {
	p.mu.Lock()
	delete(p.routes, routeID)
	err := p.persistLocked()
	p.mu.Unlock()
	if err != nil {
		return err
	}
	return p.syncRemoteConfig(ctx)
}

// ListRoutes returns all configured tunnel routes sorted by ID.
func (p *CloudflareTunnelProvider) ListRoutes(_ context.Context) ([]spi.RouteSpec, error) {
	p.mu.RLock()
	defer p.mu.RUnlock()
	out := make([]spi.RouteSpec, 0, len(p.routes))
	for _, r := range p.routes {
		out = append(out, r)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

// Reload re-syncs the current tunnel ingress configuration.
func (p *CloudflareTunnelProvider) Reload(ctx context.Context) error {
	return p.syncRemoteConfig(ctx)
}

func (p *CloudflareTunnelProvider) syncRemoteConfig(ctx context.Context) error {
	p.mu.RLock()
	tunnelToken := p.tunnelToken
	accountID := p.accountID
	tunnelID := p.tunnelID
	apiToken := p.apiToken
	apiBase := p.apiBaseURL
	routes := make([]spi.RouteSpec, 0, len(p.routes))
	for _, r := range p.routes {
		routes = append(routes, r)
	}
	p.mu.RUnlock()

	if accountID == "" || tunnelID == "" || apiToken == "" {
		if tunnelToken != "" {
			return errors.New("Cloudflare Tunnel route sync failed: set Cloudflare API Token (Account → Cloudflare Tunnel → Edit) in Integrations → Cloudflare Tunnel")
		}
		return nil
	}
	sort.Slice(routes, func(i, j int) bool { return routes[i].ID < routes[j].ID })

	type ingressRule struct {
		Hostname string `json:"hostname,omitempty"`
		Path     string `json:"path,omitempty"`
		Service  string `json:"service"`
	}
	rules := make([]ingressRule, 0, len(routes)+1)
	for _, r := range routes {
		svc := r.Upstream
		if !strings.Contains(svc, "://") {
			svc = "http://" + svc
		}
		rule := ingressRule{
			Hostname: r.Hostname,
			Service:  svc,
		}
		if r.PathPrefix != "" {
			rule.Path = strings.TrimRight(r.PathPrefix, "/") + "/*"
		}
		rules = append(rules, rule)
	}
	rules = append(rules, ingressRule{Service: "http_status:404"})

	body, err := json.Marshal(map[string]any{
		"config": map[string]any{
			"ingress": rules,
		},
	})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(
		ctx,
		http.MethodPut,
		fmt.Sprintf("%s/accounts/%s/cfd_tunnel/%s/configurations", apiBase, accountID, tunnelID),
		bytes.NewReader(body),
	)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+apiToken)
	req.Header.Set("Content-Type", "application/json")
	resp, err := p.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return fmt.Errorf("cloudflare tunnel config sync failed with status %d", resp.StatusCode)
	}
	return nil
}

func (p *CloudflareTunnelProvider) persistLocked() error {
	if err := os.MkdirAll(p.ingressDir, 0o755); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(p.routes, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(p.ingressDir, "cloudflared-routes.json"), raw, 0o644); err != nil {
		return err
	}
	var b strings.Builder
	b.WriteString("# Managed by homeops\ningress:\n")
	keys := make([]string, 0, len(p.routes))
	for k := range p.routes {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		r := p.routes[k]
		svc := r.Upstream
		if !strings.Contains(svc, "://") {
			svc = "http://" + svc
		}
		b.WriteString("  - hostname: " + r.Hostname + "\n")
		if r.PathPrefix != "" {
			b.WriteString("    path: " + strings.TrimRight(r.PathPrefix, "/") + "/*\n")
		}
		b.WriteString("    service: " + svc + "\n")
	}
	b.WriteString("  - service: http_status:404\n")
	return os.WriteFile(filepath.Join(p.ingressDir, "cloudflared-config.yml"), []byte(b.String()), 0o644)
}

func (p *CloudflareTunnelProvider) loadRoutes() error {
	raw, err := os.ReadFile(filepath.Join(p.ingressDir, "cloudflared-routes.json"))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	return json.Unmarshal(raw, &p.routes)
}

func resolveCloudflaredBinary(configured string) (string, bool) {
	bin := strings.TrimSpace(configured)
	if bin == "" {
		bin = "cloudflared"
	}
	if p, err := exec.LookPath(bin); err == nil && strings.TrimSpace(p) != "" {
		return p, true
	}
	var candidates []string
	switch runtime.GOOS {
	case "windows":
		candidates = []string{
			`C:\Program Files (x86)\cloudflared\cloudflared.exe`,
			`C:\Program Files\cloudflared\cloudflared.exe`,
		}
		if local := strings.TrimSpace(os.Getenv("LOCALAPPDATA")); local != "" {
			candidates = append(candidates, filepath.Join(local, "Microsoft", "WinGet", "Links", "cloudflared.exe"))
		}
	case "darwin":
		candidates = []string{"/opt/homebrew/bin/cloudflared", "/usr/local/bin/cloudflared"}
	default:
		candidates = []string{"/usr/bin/cloudflared", "/usr/local/bin/cloudflared"}
	}
	for _, c := range candidates {
		if _, err := os.Stat(c); err == nil {
			return c, true
		}
	}
	return "", false
}

func isCloudflaredRunning(ctx context.Context) bool {
	switch runtime.GOOS {
	case "windows":
		out, err := exec.CommandContext(ctx, "tasklist", "/FI", "IMAGENAME eq cloudflared.exe", "/NH").Output()
		return err == nil && strings.Contains(strings.ToLower(string(out)), "cloudflared.exe")
	default:
		err := exec.CommandContext(ctx, "pgrep", "-x", "cloudflared").Run()
		return err == nil
	}
}
