package ingress

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/homeops-dev/homeops/internal/providers/spi"
)

// TraefikProvider implements spi.IngressProvider by writing Traefik dynamic file provider YAML.
type TraefikProvider struct {
	mu           sync.RWMutex
	dynamicDir   string
	certResolver string
	routes       map[string]spi.RouteSpec
}

// NewTraefikProvider creates a Traefik file-provider IngressProvider.
func NewTraefikProvider(dynamicDir string) *TraefikProvider {
	return &TraefikProvider{
		dynamicDir: dynamicDir,
		routes:     make(map[string]spi.RouteSpec),
	}
}

// Meta returns provider metadata and JSON Schema.
func (p *TraefikProvider) Meta() spi.ProviderMeta {
	return spi.ProviderMeta{
		ID:           "traefik",
		Category:     spi.CategoryIngress,
		DisplayName:  "Traefik Dynamic Ingress",
		Version:      "0.1.0",
		Description:  "Generates Traefik dynamic file-provider routers and services for LAN and public HTTPS.",
		Capabilities: []string{"dynamic_yaml", "tls", "path_routing"},
		ConfigSchema: json.RawMessage(`{
			"type":"object",
			"properties":{
				"dynamicDir":{"type":"string","title":"Traefik Dynamic Config Directory"},
				"certResolver":{"type":"string","title":"CertResolver Name (optional)","default":"letsencrypt"}
			}
		}`),
	}
}

// Configure updates Traefik dynamic directory and optional certResolver.
func (p *TraefikProvider) Configure(_ context.Context, cfg map[string]any, _ spi.SecretReader) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if dir, ok := cfg["dynamicDir"].(string); ok && strings.TrimSpace(dir) != "" {
		p.dynamicDir = strings.TrimSpace(dir)
	}
	if cr, ok := cfg["certResolver"].(string); ok {
		p.certResolver = strings.TrimSpace(cr)
	}
	return nil
}

// HealthCheck verifies dynamic config directory writability.
func (p *TraefikProvider) HealthCheck(_ context.Context) (spi.HealthStatus, error) {
	p.mu.RLock()
	dir := p.dynamicDir
	p.mu.RUnlock()
	if dir == "" {
		return spi.HealthStatus{State: spi.HealthDegraded, Message: "dynamicDir not configured", CheckedAt: time.Now()}, nil
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return spi.HealthStatus{State: spi.HealthUnhealthy, Message: err.Error(), CheckedAt: time.Now()}, nil
	}
	return spi.HealthStatus{State: spi.HealthHealthy, Message: "traefik dynamic config ready (" + dir + ")", CheckedAt: time.Now()}, nil
}

// ApplyRoute upserts a route and regenerates homeops-routes.yml.
func (p *TraefikProvider) ApplyRoute(_ context.Context, route spi.RouteSpec) error {
	if route.ID == "" || route.Upstream == "" {
		return fmt.Errorf("route id and upstream are required")
	}
	p.mu.Lock()
	p.routes[route.ID] = route
	p.mu.Unlock()
	return p.writeConfig()
}

// RemoveRoute deletes a route and regenerates homeops-routes.yml.
func (p *TraefikProvider) RemoveRoute(_ context.Context, routeID string) error {
	p.mu.Lock()
	delete(p.routes, routeID)
	p.mu.Unlock()
	return p.writeConfig()
}

// ListRoutes returns currently applied routes sorted by ID.
func (p *TraefikProvider) ListRoutes(_ context.Context) ([]spi.RouteSpec, error) {
	p.mu.RLock()
	defer p.mu.RUnlock()
	out := make([]spi.RouteSpec, 0, len(p.routes))
	for _, r := range p.routes {
		out = append(out, r)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

// Reload flushes the Traefik dynamic routes YAML file (Traefik watches file changes automatically).
func (p *TraefikProvider) Reload(_ context.Context) error {
	return p.writeConfig()
}

func (p *TraefikProvider) writeConfig() error {
	p.mu.RLock()
	dir := p.dynamicDir
	certResolver := p.certResolver
	routes := make([]spi.RouteSpec, 0, len(p.routes))
	for _, r := range p.routes {
		routes = append(routes, r)
	}
	p.mu.RUnlock()

	if dir == "" {
		return fmt.Errorf("traefik dynamicDir is not configured")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	sort.Slice(routes, func(i, j int) bool { return routes[i].ID < routes[j].ID })

	var b strings.Builder
	b.WriteString("# Managed by homeops TraefikProvider\n")
	if len(routes) == 0 {
		b.WriteString("http: {}\n")
	} else {
		b.WriteString("http:\n  routers:\n")
		for _, r := range routes {
			rule := fmt.Sprintf("Host(`%s`)", r.Hostname)
			if r.Hostname == "" && r.PathPrefix != "" {
				rule = fmt.Sprintf("PathPrefix(`%s`)", r.PathPrefix)
			} else if r.PathPrefix != "" {
				rule = fmt.Sprintf("Host(`%s`) && PathPrefix(`%s`)", r.Hostname, r.PathPrefix)
			}
			b.WriteString(fmt.Sprintf("    %s:\n      rule: \"%s\"\n      service: %s\n", r.ID, rule, r.ID))
			if r.TLS {
				if certResolver != "" {
					b.WriteString(fmt.Sprintf("      tls:\n        certResolver: %s\n", certResolver))
				} else {
					b.WriteString("      tls: {}\n")
				}
			}
		}
		b.WriteString("  services:\n")
		for _, r := range routes {
			upstream := r.Upstream
			if !strings.HasPrefix(upstream, "http://") && !strings.HasPrefix(upstream, "https://") {
				upstream = "http://" + upstream
			}
			b.WriteString(fmt.Sprintf("    %s:\n      loadBalancer:\n        servers:\n          - url: \"%s\"\n", r.ID, upstream))
		}
	}

	return os.WriteFile(filepath.Join(dir, "homeops-routes.yml"), []byte(b.String()), 0o644)
}
