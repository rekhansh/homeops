// Package ingress implements reverse proxy IngressProvider backends.
package ingress

import (
	"bytes"
	"context"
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

// CaddyProvider implements spi.IngressProvider by managing a declarative Caddyfile
// and optionally reloading a running Caddy instance via its Admin API.
type CaddyProvider struct {
	mu            sync.RWMutex
	ingressDir    string
	certsDir      string
	adminURL      string
	containerMode bool
	upstreamHost  string
	routes        map[string]spi.RouteSpec
	client        *http.Client
}

// NewCaddyProvider creates a Caddy IngressProvider storing configs under ingressDir.
func NewCaddyProvider(ingressDir, certsDir string) *CaddyProvider {
	p := &CaddyProvider{
		ingressDir: ingressDir,
		certsDir:   certsDir,
		adminURL:   "http://127.0.0.1:2019",
		routes:     make(map[string]spi.RouteSpec),
		client:     &http.Client{Timeout: 5 * time.Second},
	}
	_ = p.loadRoutes()
	return p
}

// Meta returns provider metadata and JSON Schema.
func (p *CaddyProvider) Meta() spi.ProviderMeta {
	return spi.ProviderMeta{
		ID:           "caddy",
		Category:     spi.CategoryIngress,
		DisplayName:  "Caddy Reverse Proxy",
		Version:      "0.1.0",
		Description:  "Declarative reverse proxy and TLS termination via Caddyfile + Admin API.",
		Capabilities: []string{"reverse_proxy", "auto_tls", "hot_reload"},
		ConfigSchema: json.RawMessage(`{
			"type": "object",
			"properties": {
				"adminUrl": { "type": "string", "title": "Caddy Admin API URL", "default": "http://127.0.0.1:2019" },
				"containerMode": { "type": "boolean", "title": "Container Mode (rewrite localhost upstreams & use internal TLS)", "default": false },
				"upstreamHost": { "type": "string", "title": "Container Upstream Host Override", "default": "host.containers.internal" }
			}
		}`),
	}
}

// Configure updates Caddy settings.
func (p *CaddyProvider) Configure(_ context.Context, cfg map[string]any, _ spi.SecretReader) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if u, ok := cfg["adminUrl"].(string); ok && strings.TrimSpace(u) != "" {
		p.adminURL = strings.TrimRight(strings.TrimSpace(u), "/")
	}
	if dir, ok := cfg["ingressDir"].(string); ok && strings.TrimSpace(dir) != "" {
		p.ingressDir = strings.TrimSpace(dir)
	}
	if cm, ok := cfg["containerMode"].(bool); ok {
		p.containerMode = cm
	}
	if uh, ok := cfg["upstreamHost"].(string); ok && strings.TrimSpace(uh) != "" {
		p.upstreamHost = strings.TrimSpace(uh)
	}
	return nil
}

// HealthCheck checks whether Caddy Admin API responds (degraded if proxy is not running yet).
func (p *CaddyProvider) HealthCheck(ctx context.Context) (spi.HealthStatus, error) {
	p.mu.RLock()
	adminURL := p.adminURL
	p.mu.RUnlock()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, adminURL+"/config/", nil)
	if err != nil {
		return spi.HealthStatus{State: spi.HealthUnhealthy, Message: err.Error(), CheckedAt: time.Now()}, nil
	}
	resp, err := p.client.Do(req)
	if err != nil {
		if _, found := resolveCaddyBinary(); !found {
			return spi.HealthStatus{
				State:     spi.HealthDegraded,
				Message:   "caddy binary not installed on host PATH; install Caddy or deploy the Caddy app from the Catalog",
				CheckedAt: time.Now(),
			}, nil
		}
		return spi.HealthStatus{
			State:     spi.HealthDegraded,
			Message:   "Caddyfile ready; Caddy admin API unreachable (" + err.Error() + ")",
			CheckedAt: time.Now(),
		}, nil
	}
	_ = resp.Body.Close()
	return spi.HealthStatus{State: spi.HealthHealthy, Message: "Caddy admin API active", CheckedAt: time.Now()}, nil
}

// StartService starts a local Caddy instance using the generated Caddyfile.
func (p *CaddyProvider) StartService(ctx context.Context) error {
	if st, err := p.HealthCheck(ctx); err == nil && st.State == spi.HealthHealthy {
		return nil
	}
	bin, ok := resolveCaddyBinary()
	if !ok {
		return errors.New("caddy binary not found on host PATH; install Caddy (winget install CaddyServer.Caddy) or deploy the Caddy app from the Catalog")
	}
	p.mu.Lock()
	caddyfilePath := filepath.Join(p.ingressDir, "Caddyfile")
	if err := p.persistLocked(); err != nil {
		p.mu.Unlock()
		return fmt.Errorf("prepare Caddyfile: %w", err)
	}
	adminURL := p.adminURL
	p.mu.Unlock()

	cmd := exec.Command(bin, "run", "--config", caddyfilePath)
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("start caddy: %w", err)
	}

	ticker := time.NewTicker(300 * time.Millisecond)
	defer ticker.Stop()
	timeout := time.NewTimer(10 * time.Second)
	defer timeout.Stop()
	for {
		req, _ := http.NewRequestWithContext(ctx, http.MethodGet, adminURL+"/config/", nil)
		if req != nil {
			if resp, err := p.client.Do(req); err == nil {
				_ = resp.Body.Close()
				return nil
			}
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-timeout.C:
			return errors.New("Caddy started but admin API did not respond on " + adminURL)
		case <-ticker.C:
		}
	}
}

func resolveCaddyBinary() (string, bool) {
	if p, err := exec.LookPath("caddy"); err == nil && strings.TrimSpace(p) != "" {
		return p, true
	}
	var candidates []string
	switch runtime.GOOS {
	case "windows":
		candidates = []string{
			`C:\Program Files\Caddy\caddy.exe`,
		}
		if local := strings.TrimSpace(os.Getenv("LOCALAPPDATA")); local != "" {
			candidates = append(candidates,
				filepath.Join(local, "Microsoft", "WinGet", "Links", "caddy.exe"),
				filepath.Join(local, "Programs", "Caddy", "caddy.exe"),
			)
		}
	case "darwin":
		candidates = []string{"/opt/homebrew/bin/caddy", "/usr/local/bin/caddy"}
	default:
		candidates = []string{"/usr/bin/caddy", "/usr/local/bin/caddy"}
	}
	for _, c := range candidates {
		if _, err := os.Stat(c); err == nil {
			return c, true
		}
	}
	return "", false
}

// ApplyRoute adds or updates a reverse proxy route and rewrites the Caddyfile.
func (p *CaddyProvider) ApplyRoute(ctx context.Context, route spi.RouteSpec) error {
	if route.ID == "" || route.Hostname == "" || route.Upstream == "" {
		return fmt.Errorf("route id, hostname, and upstream are required")
	}
	if route.PathPrefix != "" {
		clean := "/" + strings.Trim(strings.TrimSpace(route.PathPrefix), "/")
		if clean == "/" {
			clean = ""
		}
		route.PathPrefix = clean
	}
	p.mu.Lock()
	p.routes[route.ID] = route
	err := p.persistLocked()
	p.mu.Unlock()
	if err != nil {
		return err
	}
	_ = p.Reload(ctx)
	return nil
}

// RemoveRoute deletes a route and rewrites the Caddyfile.
func (p *CaddyProvider) RemoveRoute(ctx context.Context, routeID string) error {
	p.mu.Lock()
	delete(p.routes, routeID)
	err := p.persistLocked()
	p.mu.Unlock()
	if err != nil {
		return err
	}
	_ = p.Reload(ctx)
	return nil
}

// ListRoutes returns all configured routes sorted by ID.
func (p *CaddyProvider) ListRoutes(_ context.Context) ([]spi.RouteSpec, error) {
	p.mu.RLock()
	defer p.mu.RUnlock()
	out := make([]spi.RouteSpec, 0, len(p.routes))
	for _, r := range p.routes {
		out = append(out, r)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

// Reload pushes the rendered Caddyfile to Caddy's Admin API if reachable.
func (p *CaddyProvider) Reload(ctx context.Context) error {
	p.mu.RLock()
	caddyfilePath := filepath.Join(p.ingressDir, "Caddyfile")
	adminURL := p.adminURL
	p.mu.RUnlock()

	raw, err := os.ReadFile(caddyfilePath)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, adminURL+"/load", bytes.NewReader(raw))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "text/caddyfile")
	resp, err := p.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return fmt.Errorf("caddy reload failed with status %d", resp.StatusCode)
	}
	return nil
}

// RenderCaddyfile renders the current route table into Caddyfile syntax.
func (p *CaddyProvider) RenderCaddyfile() string {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.renderLocked()
}

func (p *CaddyProvider) renderLocked() string {
	type siteGroup struct {
		siteAddr string
		hostname string
		tls      bool
		routes   []spi.RouteSpec
	}

	keys := make([]string, 0, len(p.routes))
	for k := range p.routes {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	groupsByAddr := make(map[string]*siteGroup)
	groupOrder := make([]string, 0, len(keys))
	for _, k := range keys {
		r := p.routes[k]
		siteAddr := r.Hostname
		if !r.TLS {
			siteAddr = "http://" + r.Hostname
		}
		g, ok := groupsByAddr[siteAddr]
		if !ok {
			g = &siteGroup{siteAddr: siteAddr, hostname: r.Hostname, tls: r.TLS}
			groupsByAddr[siteAddr] = g
			groupOrder = append(groupOrder, siteAddr)
		}
		g.routes = append(g.routes, r)
	}

	var b strings.Builder
	b.WriteString("# Managed by homeops\n\n")
	for _, addr := range groupOrder {
		g := groupsByAddr[addr]
		b.WriteString(g.siteAddr)
		b.WriteString(" {\n")
		if g.tls {
			if p.containerMode {
				b.WriteString("    tls internal\n")
			} else {
				certFile := filepath.Join(p.certsDir, g.hostname+".crt")
				keyFile := filepath.Join(p.certsDir, g.hostname+".key")
				if fileExists(certFile) && fileExists(keyFile) {
					b.WriteString(fmt.Sprintf("    tls %s %s\n", filepath.ToSlash(certFile), filepath.ToSlash(keyFile)))
				} else {
					b.WriteString("    tls internal\n")
				}
			}
		}

		writeRouteProxy := func(r spi.RouteSpec, indent string) {
			upstream := r.Upstream
			if p.containerMode {
				host := p.upstreamHost
				if host == "" {
					host = "host.containers.internal"
				}
				upstream = strings.ReplaceAll(upstream, "127.0.0.1:", host+":")
				upstream = strings.ReplaceAll(upstream, "localhost:", host+":")
			}
			if r.PathPrefix != "" {
				b.WriteString(fmt.Sprintf("%shandle_path %s* {\n", indent, r.PathPrefix))
				b.WriteString(fmt.Sprintf("%s    reverse_proxy %s\n", indent, upstream))
				b.WriteString(fmt.Sprintf("%s}\n", indent))
				return
			}
			b.WriteString(fmt.Sprintf("%sreverse_proxy %s\n", indent, upstream))
		}

		mode := g.routes[0].Mode
		switch mode {
		case spi.AccessTailscalePrivate:
			b.WriteString("    @private remote_ip 100.64.0.0/10 10.0.0.0/8 172.16.0.0/12 192.168.0.0/16 127.0.0.0/8 ::1\n")
			b.WriteString("    handle @private {\n")
			for _, r := range g.routes {
				writeRouteProxy(r, "        ")
			}
			b.WriteString("    }\n")
			b.WriteString("    respond 403\n")
		case spi.AccessLANOnly:
			b.WriteString("    @lan remote_ip 10.0.0.0/8 172.16.0.0/12 192.168.0.0/16 127.0.0.0/8 ::1 fc00::/7 fe80::/10\n")
			b.WriteString("    handle @lan {\n")
			for _, r := range g.routes {
				writeRouteProxy(r, "        ")
			}
			b.WriteString("    }\n")
			b.WriteString("    respond 403\n")
		default:
			for _, r := range g.routes {
				writeRouteProxy(r, "    ")
			}
		}
		b.WriteString("}\n\n")
	}
	return b.String()
}

func (p *CaddyProvider) persistLocked() error {
	if err := os.MkdirAll(p.ingressDir, 0o755); err != nil {
		return err
	}
	routesJSON, err := json.MarshalIndent(p.routes, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(p.ingressDir, "routes.json"), routesJSON, 0o644); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(p.ingressDir, "Caddyfile"), []byte(p.renderLocked()), 0o644)
}

func (p *CaddyProvider) loadRoutes() error {
	raw, err := os.ReadFile(filepath.Join(p.ingressDir, "routes.json"))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	return json.Unmarshal(raw, &p.routes)
}

func fileExists(path string) bool {
	if path == "" {
		return false
	}
	_, err := os.Stat(path)
	return err == nil
}
