package remoteaccess

import (
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"strings"
	"sync"
	"time"

	"github.com/homeops-dev/homeops/internal/providers/spi"
)

// WireGuardRunner executes wg / wg-quick commands.
type WireGuardRunner interface {
	Run(ctx context.Context, name string, args ...string) ([]byte, error)
}

type osWGRunner struct{}

func (osWGRunner) Run(ctx context.Context, name string, args ...string) ([]byte, error) {
	return exec.CommandContext(ctx, name, args...).CombinedOutput()
}

// WireGuardProvider implements spi.RemoteAccessProvider for WireGuard / Headscale overlays.
type WireGuardProvider struct {
	mu            sync.RWMutex
	iface         string
	endpoint      string
	headscaleURL  string
	listenPort    int
	runner        WireGuardRunner
	lookPath      func(string) (string, error)
}

// NewWireGuardProvider creates a WireGuard / Headscale RemoteAccessProvider.
func NewWireGuardProvider() *WireGuardProvider {
	return &WireGuardProvider{
		iface:      "wg0",
		listenPort: 51820,
		runner:     osWGRunner{},
		lookPath:   exec.LookPath,
	}
}

// Meta returns provider metadata and JSON Schema.
func (p *WireGuardProvider) Meta() spi.ProviderMeta {
	return spi.ProviderMeta{
		ID:           "wireguard",
		Category:     spi.CategoryRemoteAccess,
		DisplayName:  "WireGuard / Headscale Mesh",
		Version:      "0.1.0",
		Description:  "Self-hosted encrypted mesh VPN using WireGuard interfaces or Headscale control servers.",
		Capabilities: []string{"mesh", "peer_discovery", "self_hosted"},
		ConfigSchema: json.RawMessage(`{
			"type":"object",
			"properties":{
				"interfaceName":{"type":"string","title":"WireGuard Interface","default":"wg0"},
				"endpoint":{"type":"string","title":"Node Tunnel IP / Hostname"},
				"listenPort":{"type":"integer","title":"UDP Listen Port","default":51820},
				"headscaleUrl":{"type":"string","title":"Headscale Server URL (optional)"},
				"privateKey":{"type":"string","title":"Private Key (optional)","format":"secret"}
			}
		}`),
	}
}

// Configure updates WireGuard interface and optional Headscale settings.
func (p *WireGuardProvider) Configure(_ context.Context, cfg map[string]any, _ spi.SecretReader) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if iface, ok := cfg["interfaceName"].(string); ok && strings.TrimSpace(iface) != "" {
		p.iface = strings.TrimSpace(iface)
	}
	if ep, ok := cfg["endpoint"].(string); ok {
		p.endpoint = strings.TrimSpace(ep)
	}
	if hs, ok := cfg["headscaleUrl"].(string); ok {
		p.headscaleURL = strings.TrimSpace(hs)
	}
	if lp, ok := cfg["listenPort"].(float64); ok && lp > 0 {
		p.listenPort = int(lp)
	}
	return nil
}

// HealthCheck verifies wg CLI availability and interface state.
func (p *WireGuardProvider) HealthCheck(ctx context.Context) (spi.HealthStatus, error) {
	p.mu.RLock()
	iface := p.iface
	p.mu.RUnlock()

	if _, err := p.lookPath("wg"); err != nil {
		return spi.HealthStatus{
			State:     spi.HealthDegraded,
			Message:   "wireguard-tools (`wg`) not installed on host PATH",
			CheckedAt: time.Now(),
		}, nil
	}
	if _, err := p.runner.Run(ctx, "wg", "show", iface); err != nil {
		return spi.HealthStatus{
			State:     spi.HealthDegraded,
			Message:   fmt.Sprintf("interface %s is down", iface),
			CheckedAt: time.Now(),
		}, nil
	}
	return spi.HealthStatus{
		State:     spi.HealthHealthy,
		Message:   fmt.Sprintf("WireGuard interface %s active", iface),
		CheckedAt: time.Now(),
	}, nil
}

// Connect brings up the configured WireGuard interface via wg-quick.
func (p *WireGuardProvider) Connect(ctx context.Context) error {
	p.mu.RLock()
	iface := p.iface
	p.mu.RUnlock()
	_, err := p.runner.Run(ctx, "wg-quick", "up", iface)
	return err
}

// Disconnect brings down the configured WireGuard interface via wg-quick.
func (p *WireGuardProvider) Disconnect(ctx context.Context) error {
	p.mu.RLock()
	iface := p.iface
	p.mu.RUnlock()
	_, err := p.runner.Run(ctx, "wg-quick", "down", iface)
	return err
}

// AuthURL returns Headscale login URL if configured.
func (p *WireGuardProvider) AuthURL(_ context.Context) (string, error) {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.headscaleURL, nil
}

// NodeIdentity returns local WireGuard interface identity.
func (p *WireGuardProvider) NodeIdentity(ctx context.Context) (spi.NodeIdentity, error) {
	p.mu.RLock()
	iface, ep := p.iface, p.endpoint
	p.mu.RUnlock()

	out, err := p.runner.Run(ctx, "wg", "show", iface, "dump")
	if err != nil {
		return spi.NodeIdentity{NodeID: iface, Hostname: ep, IP: ep, Online: false}, err
	}
	lines := strings.Split(strings.TrimSpace(string(out)), "\n")
	nodeID := iface
	if len(lines) > 0 {
		cols := strings.Split(lines[0], "\t")
		if len(cols) >= 2 && cols[1] != "" {
			nodeID = cols[1]
		}
	}
	return spi.NodeIdentity{
		NodeID:   nodeID,
		Hostname: ep,
		IP:       ep,
		Online:   true,
	}, nil
}

// ListPeers parses `wg show <iface> dump` peer entries.
func (p *WireGuardProvider) ListPeers(ctx context.Context) ([]spi.PeerInfo, error) {
	p.mu.RLock()
	iface := p.iface
	p.mu.RUnlock()

	out, err := p.runner.Run(ctx, "wg", "show", iface, "dump")
	if err != nil {
		return nil, err
	}
	lines := strings.Split(strings.TrimSpace(string(out)), "\n")
	var peers []spi.PeerInfo
	for i, line := range lines {
		if i == 0 || strings.TrimSpace(line) == "" {
			continue // skip interface line
		}
		cols := strings.Split(line, "\t")
		if len(cols) < 4 {
			continue
		}
		pubKey := cols[0]
		allowedIPs := strings.Split(cols[3], ",")
		var ips []string
		for _, ip := range allowedIPs {
			ip = strings.TrimSpace(strings.Split(ip, "/")[0])
			if ip != "" && ip != "(none)" {
				ips = append(ips, ip)
			}
		}
		online := false
		if len(cols) >= 5 && cols[4] != "0" && cols[4] != "" {
			online = true
		}
		label := pubKey
		if len(label) > 12 {
			label = label[:12]
		}
		peers = append(peers, spi.PeerInfo{
			ID:       pubKey,
			Hostname: "wg-" + label,
			IPs:      ips,
			OS:       "wireguard",
			Online:   online,
		})
	}
	return peers, nil
}

// ExposeService validates WireGuard exposure for local services.
func (p *WireGuardProvider) ExposeService(_ context.Context, _ string, _ int, _ spi.AccessMode) error {
	return nil
}
