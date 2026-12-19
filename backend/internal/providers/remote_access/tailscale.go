// Package remoteaccess implements mesh/VPN RemoteAccessProvider backends.
package remoteaccess

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/homeops-dev/homeops/internal/providers/spi"
)

// CLIRunner abstracts tailscale CLI execution for testing.
type CLIRunner interface {
	Run(ctx context.Context, name string, args ...string) ([]byte, error)
}

type execRunner struct{}

func (execRunner) Run(ctx context.Context, name string, args ...string) ([]byte, error) {
	resolved := resolveTailscaleBinary(name)
	cmd := exec.CommandContext(ctx, resolved, args...)
	var buf bytes.Buffer
	cmd.Stdout = &buf
	cmd.Stderr = &buf
	err := cmd.Run()
	if err != nil {
		return buf.Bytes(), fmt.Errorf("%s %s: %w (%s)", name, strings.Join(args, " "), err, strings.TrimSpace(buf.String()))
	}
	return buf.Bytes(), nil
}

type commandRunner struct{}

func (commandRunner) Run(ctx context.Context, name string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return out, fmt.Errorf("%s %s: %w (%s)", name, strings.Join(args, " "), err, strings.TrimSpace(string(out)))
	}
	return out, nil
}

func resolveTailscaleBinary(configured string) string {
	bin := strings.TrimSpace(configured)
	if bin == "" {
		bin = "tailscale"
	}
	if p, err := exec.LookPath(bin); err == nil && strings.TrimSpace(p) != "" {
		return p
	}
	if strings.ContainsAny(bin, `/\`) {
		return bin
	}
	for _, candidate := range defaultTailscalePaths(runtime.GOOS) {
		if _, err := os.Stat(candidate); err == nil {
			return candidate
		}
	}
	return bin
}

func defaultTailscalePaths(goos string) []string {
	switch goos {
	case "windows":
		candidates := []string{
			`C:\Program Files\Tailscale\tailscale.exe`,
			`C:\Program Files (x86)\Tailscale\tailscale.exe`,
		}
		if local := strings.TrimSpace(os.Getenv("LOCALAPPDATA")); local != "" {
			candidates = append(candidates, filepath.Join(local, "Tailscale", "tailscale.exe"))
		}
		return candidates
	case "darwin":
		return []string{
			"/Applications/Tailscale.app/Contents/MacOS/Tailscale",
			"/opt/homebrew/bin/tailscale",
			"/usr/local/bin/tailscale",
		}
	default:
		return []string{
			"/usr/bin/tailscale",
			"/usr/local/bin/tailscale",
		}
	}
}

// TailscaleProvider implements spi.RemoteAccessProvider using the tailscale CLI/LocalAPI.
type TailscaleProvider struct {
	mu            sync.RWMutex
	binary        string
	authKey       string
	lastAuthURL   string
	exposeDaemon  bool
	runner        CLIRunner
	serviceRunner CLIRunner
}

// NewTailscaleProvider creates a Tailscale RemoteAccessProvider.
func NewTailscaleProvider() *TailscaleProvider {
	return &TailscaleProvider{
		binary:        "tailscale",
		exposeDaemon:  true,
		runner:        execRunner{},
		serviceRunner: commandRunner{},
	}
}

// ExposeDaemonEnabled reports whether homeopsd remote management should be exposed over the tailnet.
func (p *TailscaleProvider) ExposeDaemonEnabled() bool {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.exposeDaemon
}

// DaemonServeHint returns an optional Tailscale Serve CLI command for HTTPS daemon proxying.
func (p *TailscaleProvider) DaemonServeHint(daemonPort int) string {
	if daemonPort <= 0 {
		daemonPort = 8080
	}
	return fmt.Sprintf("tailscale serve --bg http://127.0.0.1:%d", daemonPort)
}

// ExposeDaemon is an alias for ExposeDaemonEnabled.
func (p *TailscaleProvider) ExposeDaemon() bool {
	return p.ExposeDaemonEnabled()
}

// Meta returns provider metadata and JSON Schema for dynamic UI generation.
func (p *TailscaleProvider) Meta() spi.ProviderMeta {
	return spi.ProviderMeta{
		ID:           "tailscale",
		Category:     spi.CategoryRemoteAccess,
		DisplayName:  "Tailscale",
		Version:      "0.1.0",
		Description:  "Zero-config WireGuard mesh VPN for private remote and mobile access.",
		Capabilities: []string{"mesh_ip", "magic_dns", "peer_discovery", "serve"},
		ConfigSchema: json.RawMessage(`{
			"type": "object",
			"properties": {
				"binary": { "type": "string", "title": "Tailscale Binary", "default": "tailscale" },
				"authKey": { "type": "string", "title": "Auth Key (Optional for headless)", "format": "secret" },
				"exposeDaemon": { "type": "boolean", "title": "Allow Remote Management over Tailscale", "default": true }
			}
		}`),
	}
}

// Configure applies user settings and optional authKey secret.
func (p *TailscaleProvider) Configure(ctx context.Context, cfg map[string]any, secrets spi.SecretReader) error {
	p.mu.Lock()
	defer p.mu.Unlock()

	if b, ok := cfg["binary"].(string); ok && strings.TrimSpace(b) != "" {
		p.binary = strings.TrimSpace(b)
	}
	if exp, ok := cfg["exposeDaemon"].(bool); ok {
		p.exposeDaemon = exp
	}
	if k, ok := cfg["authKey"].(string); ok && strings.TrimSpace(k) != "" {
		p.authKey = strings.TrimSpace(k)
	} else if secrets != nil {
		if secretVal, err := secrets.Get(ctx, "providers.remote_access.tailscale.authKey"); err == nil && secretVal != "" {
			p.authKey = secretVal
		}
	}
	return nil
}

// HealthCheck inspects Tailscale daemon state.
func (p *TailscaleProvider) HealthCheck(ctx context.Context) (spi.HealthStatus, error) {
	id, err := p.NodeIdentity(ctx)
	if err != nil {
		msg := err.Error()
		if errors.Is(err, exec.ErrNotFound) {
			msg = "tailscale CLI not found in PATH or standard install location; install Tailscale or set Tailscale Binary path"
		}
		return spi.HealthStatus{
			State:     spi.HealthUnhealthy,
			Message:   msg,
			CheckedAt: time.Now(),
		}, nil
	}
	if !id.Online {
		_, authKey := p.settings()
		if runtime.GOOS == "windows" && authKey == "" {
			if _, isExec := p.runner.(execRunner); isExec && !isWindowsTailscaleAppRunning(ctx) {
				return spi.HealthStatus{
					State:     spi.HealthDegraded,
					Message:   "Tailscale service is not running (Windows app is closed); choose Start Tailscale in HomeOps",
					CheckedAt: time.Now(),
				}, nil
			}
		}
		status, statusErr := p.rawStatus(ctx)
		if statusErr == nil {
			switch status.BackendState {
			case "NeedsLogin":
				return spi.HealthStatus{
					State:     spi.HealthDegraded,
					Message:   "Tailscale needs sign-in",
					CheckedAt: time.Now(),
				}, nil
			case "NeedsMachineAuth":
				return spi.HealthStatus{
					State:     spi.HealthDegraded,
					Message:   "Tailscale device needs approval in the tailnet admin console",
					CheckedAt: time.Now(),
				}, nil
			case "Stopped":
				return spi.HealthStatus{
					State:     spi.HealthDegraded,
					Message:   "Tailscale is stopped or has no active connection; choose Connect in HomeOps",
					CheckedAt: time.Now(),
				}, nil
			case "NoState":
				return spi.HealthStatus{
					State:     spi.HealthDegraded,
					Message:   "Tailscale service is not running or waiting for the Tailscale app to start; choose Start Tailscale in HomeOps",
					CheckedAt: time.Now(),
				}, nil
			}
		}
		return spi.HealthStatus{
			State:     spi.HealthDegraded,
			Message:   "tailscale is logged out or offline",
			CheckedAt: time.Now(),
		}, nil
	}
	return spi.HealthStatus{
		State:     spi.HealthHealthy,
		Message:   fmt.Sprintf("connected (%s / %s)", id.Hostname, id.IP),
		CheckedAt: time.Now(),
	}, nil
}

// Connect brings up the Tailscale connection (using authKey if configured).
func (p *TailscaleProvider) Connect(ctx context.Context) error {
	bin, authKey := p.settings()
	if runtime.GOOS == "windows" && authKey == "" {
		if _, isExec := p.runner.(execRunner); isExec && !isWindowsTailscaleAppRunning(ctx) {
			p.launchWindowsTailscaleApp()
			time.Sleep(1500 * time.Millisecond)
		}
	}
	args := []string{"up"}
	if authKey != "" {
		args = append(args, "--authkey="+authKey)
		if runtime.GOOS == "windows" {
			args = append(args, "--unattended")
		}
	}
	p.mu.Lock()
	p.lastAuthURL = ""
	p.mu.Unlock()
	out, err := p.runner.Run(ctx, bin, args...)
	if authURL := loginURLFromOutput(out); authURL != "" {
		p.mu.Lock()
		p.lastAuthURL = authURL
		p.mu.Unlock()
	}
	return err
}

// Disconnect brings down the Tailscale connection.
func (p *TailscaleProvider) Disconnect(ctx context.Context) error {
	bin, _ := p.settings()
	_, err := p.runner.Run(ctx, bin, "down")
	return err
}

// Logout expires the local Tailscale login; reconnecting requires authentication.
func (p *TailscaleProvider) Logout(ctx context.Context) error {
	bin, _ := p.settings()
	_, err := p.runner.Run(ctx, bin, "logout")
	if err == nil {
		p.mu.Lock()
		p.lastAuthURL = ""
		p.mu.Unlock()
	}
	return err
}

// StartService starts the local Tailscale service using the host OS service manager.
func (p *TailscaleProvider) StartService(ctx context.Context) error {
	_, isExec := p.runner.(execRunner)
	if st, err := p.rawStatus(ctx); err == nil && st.BackendState != "NoState" {
		if runtime.GOOS != "windows" || !isExec || isWindowsTailscaleAppRunning(ctx) {
			return nil
		}
	}
	if inContainer := strings.ToLower(strings.TrimSpace(os.Getenv("HOMEOPS_IN_CONTAINER"))); inContainer == "true" || inContainer == "1" {
		return errors.New("HomeOps is running in a container and cannot start the host Tailscale service; start Tailscale on the host")
	}

	name, args, err := tailscaleServiceStartCommand(runtime.GOOS)
	if err != nil {
		return err
	}
	runner := p.serviceRunner
	if runner == nil {
		runner = commandRunner{}
	}
	out, err := runner.Run(ctx, name, args...)
	if err != nil {
		detail := strings.ToLower(string(out) + " " + err.Error())
		if !strings.Contains(detail, "already running") && !strings.Contains(detail, "already been started") {
			return fmt.Errorf("could not start the Tailscale service; confirm it is installed and HomeOps has permission to start services: %w", err)
		}
	}
	if runtime.GOOS == "windows" {
		p.launchWindowsTailscaleApp()
	}

	ticker := time.NewTicker(500 * time.Millisecond)
	defer ticker.Stop()
	timeout := time.NewTimer(15 * time.Second)
	defer timeout.Stop()
	for {
		if st, err := p.rawStatus(ctx); err == nil && (runtime.GOOS != "windows" || st.BackendState != "NoState") {
			return nil
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("Tailscale service did not become ready: %w", ctx.Err())
		case <-timeout.C:
			if _, err := p.rawStatus(ctx); err == nil {
				return nil
			}
			return errors.New("Tailscale service did not respond after the start request; check its host service and permissions")
		case <-ticker.C:
		}
	}
}

func isWindowsTailscaleAppRunning(ctx context.Context) bool {
	if runtime.GOOS != "windows" {
		return true
	}
	out, err := exec.CommandContext(ctx, "tasklist", "/FI", "IMAGENAME eq tailscale-ipn.exe", "/NH").Output()
	if err != nil {
		return false
	}
	return strings.Contains(strings.ToLower(string(out)), "tailscale-ipn.exe")
}

func (p *TailscaleProvider) launchWindowsTailscaleApp() {
	bin, _ := p.settings()
	resolved := resolveTailscaleBinary(bin)
	candidates := []string{
		filepath.Join(filepath.Dir(resolved), "tailscale-ipn.exe"),
		`C:\Program Files\Tailscale\tailscale-ipn.exe`,
		`C:\Program Files (x86)\Tailscale\tailscale-ipn.exe`,
	}
	for _, candidate := range candidates {
		if _, err := os.Stat(candidate); err == nil {
			_ = exec.Command(candidate).Start()
			return
		}
	}
}

func tailscaleServiceStartCommand(goos string) (string, []string, error) {
	switch goos {
	case "windows":
		return "sc.exe", []string{"start", "Tailscale"}, nil
	case "linux":
		return "systemctl", []string{"start", "tailscaled"}, nil
	case "darwin":
		return "open", []string{"-a", "Tailscale"}, nil
	default:
		return "", nil, fmt.Errorf("starting the Tailscale service is not supported on %s", goos)
	}
}

// AuthURL requests an interactive login URL if Tailscale needs authentication.
func (p *TailscaleProvider) AuthURL(ctx context.Context) (string, error) {
	raw, err := p.rawStatus(ctx)
	if err == nil && raw.AuthURL != "" {
		return raw.AuthURL, nil
	}
	p.mu.RLock()
	authURL := p.lastAuthURL
	p.mu.RUnlock()
	if authURL != "" {
		return authURL, nil
	}
	if err != nil {
		return "", err
	}
	switch raw.BackendState {
	case "NeedsLogin":
		return "", errors.New("Tailscale needs sign-in, but no sign-in link was returned; open Tailscale on the HomeOps host and sign in there")
	case "NeedsMachineAuth":
		return "", errors.New("this Tailscale device needs approval in the tailnet admin console")
	case "Stopped":
		return "", errors.New("Tailscale is stopped but its service is responding; choose Connect in HomeOps or open Tailscale on the HomeOps host")
	case "NoState":
		return "", errors.New("Tailscale has no active connection and did not provide a sign-in link; open Tailscale on the HomeOps host")
	}
	return "", nil
}

func loginURLFromOutput(output []byte) string {
	for _, field := range strings.Fields(string(output)) {
		candidate := strings.TrimRight(field, ".,;:!?)]}")
		parsed, err := url.Parse(candidate)
		if err == nil && parsed.Scheme == "https" && parsed.Host == "login.tailscale.com" && parsed.Path != "" {
			return candidate
		}
	}
	return ""
}

// NodeIdentity returns the local node's tailnet identity and primary IPv4 address.
func (p *TailscaleProvider) NodeIdentity(ctx context.Context) (spi.NodeIdentity, error) {
	st, err := p.rawStatus(ctx)
	if err != nil {
		return spi.NodeIdentity{}, err
	}
	ip := ""
	if len(st.Self.TailscaleIPs) > 0 {
		ip = st.Self.TailscaleIPs[0]
	}
	return spi.NodeIdentity{
		NodeID:   st.Self.ID,
		Hostname: strings.TrimSuffix(st.Self.DNSName, "."),
		IP:       ip,
		Online:   st.Self.Online || strings.EqualFold(st.BackendState, "Running"),
	}, nil
}

// ListPeers returns all known tailnet peers sorted by hostname.
func (p *TailscaleProvider) ListPeers(ctx context.Context) ([]spi.PeerInfo, error) {
	st, err := p.rawStatus(ctx)
	if err != nil {
		return nil, err
	}
	peers := make([]spi.PeerInfo, 0, len(st.Peer))
	for _, peer := range st.Peer {
		host := strings.TrimSuffix(peer.DNSName, ".")
		if host == "" {
			host = peer.HostName
		}
		peers = append(peers, spi.PeerInfo{
			ID:       peer.ID,
			Hostname: host,
			IPs:      peer.TailscaleIPs,
			OS:       peer.OS,
			Online:   peer.Online,
		})
	}
	sort.Slice(peers, func(i, j int) bool { return peers[i].Hostname < peers[j].Hostname })
	return peers, nil
}

// ExposeService configures tailscale serve for tailscale_private services when localPort > 0.
func (p *TailscaleProvider) ExposeService(ctx context.Context, _ string, localPort int, mode spi.AccessMode) error {
	if mode != spi.AccessTailscalePrivate || localPort <= 0 {
		return nil
	}
	bin, _ := p.settings()
	_, err := p.runner.Run(ctx, bin, "serve", "--bg", "http://127.0.0.1:"+strconv.Itoa(localPort))
	return err
}

type tailscaleStatusJSON struct {
	BackendState string `json:"BackendState"`
	AuthURL      string `json:"AuthURL"`
	Self         struct {
		ID           string   `json:"ID"`
		HostName     string   `json:"HostName"`
		DNSName      string   `json:"DNSName"`
		TailscaleIPs []string `json:"TailscaleIPs"`
		Online       bool     `json:"Online"`
	} `json:"Self"`
	Peer map[string]struct {
		ID           string   `json:"ID"`
		HostName     string   `json:"HostName"`
		DNSName      string   `json:"DNSName"`
		TailscaleIPs []string `json:"TailscaleIPs"`
		OS           string   `json:"OS"`
		Online       bool     `json:"Online"`
	} `json:"Peer"`
}

func (p *TailscaleProvider) rawStatus(ctx context.Context) (tailscaleStatusJSON, error) {
	bin, _ := p.settings()
	out, err := p.runner.Run(ctx, bin, "status", "--json")
	if err != nil {
		return tailscaleStatusJSON{}, err
	}
	var parsed tailscaleStatusJSON
	if err := json.Unmarshal(out, &parsed); err != nil {
		return tailscaleStatusJSON{}, fmt.Errorf("parse tailscale status: %w", err)
	}
	return parsed, nil
}

func (p *TailscaleProvider) settings() (string, string) {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.binary, p.authKey
}
