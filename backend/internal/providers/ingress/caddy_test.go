package ingress

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/homeops-dev/homeops/internal/providers/spi"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestCaddyApplyRenderCertsAndHealth(t *testing.T) {
	ctx := context.Background()
	tmp := t.TempDir()
	ingressDir := filepath.Join(tmp, "ingress")
	certsDir := filepath.Join(tmp, "certs")
	_ = os.MkdirAll(certsDir, 0o755)
	_ = os.WriteFile(filepath.Join(certsDir, "vault.home.example.com.crt"), []byte("cert"), 0o644)
	_ = os.WriteFile(filepath.Join(certsDir, "vault.home.example.com.key"), []byte("key"), 0o600)

	var reloaded, adminDown bool
	p := NewCaddyProvider(ingressDir, certsDir)
	p.client = &http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			if adminDown {
				return nil, errors.New("connection refused")
			}
			rec := httptest.NewRecorder()
			switch {
			case r.Method == http.MethodGet && r.URL.Path == "/config/":
				rec.WriteHeader(http.StatusOK)
			case r.Method == http.MethodPost && r.URL.Path == "/load":
				reloaded = true
				rec.WriteHeader(http.StatusOK)
			default:
				rec.WriteHeader(http.StatusNotFound)
			}
			return rec.Result(), nil
		}),
	}
	_ = p.Configure(ctx, map[string]any{"adminUrl": "http://caddy.local:2019"}, nil)

	if h, _ := p.HealthCheck(ctx); h.State != spi.HealthHealthy {
		t.Fatalf("expected healthy Caddy, got %+v", h)
	}

	if err := p.ApplyRoute(ctx, spi.RouteSpec{
		ID:       "vaultwarden",
		Hostname: "vault.home.example.com",
		Upstream: "127.0.0.1:8081",
		Mode:     spi.AccessTailscalePrivate,
		TLS:      true,
	}); err != nil {
		t.Fatalf("ApplyRoute(vault) error: %v", err)
	}
	if err := p.ApplyRoute(ctx, spi.RouteSpec{
		ID:       "plain",
		Hostname: "plain.home.arpa",
		Upstream: "127.0.0.1:8082",
		Mode:     spi.AccessLANOnly,
		TLS:      false,
	}); err != nil {
		t.Fatalf("ApplyRoute(plain) error: %v", err)
	}
	if !reloaded {
		t.Fatalf("expected Caddy Admin API /load call")
	}

	raw, err := os.ReadFile(filepath.Join(ingressDir, "Caddyfile"))
	if err != nil {
		t.Fatalf("read Caddyfile: %v", err)
	}
	text := string(raw)
	if !strings.Contains(text, "vault.home.example.com.crt") || !strings.Contains(text, "http://plain.home.arpa") {
		t.Fatalf("unexpected Caddyfile:\n%s", text)
	}
	if !strings.Contains(text, "@private remote_ip 100.64.0.0/10") || !strings.Contains(text, "@lan remote_ip 10.0.0.0/8") {
		t.Fatalf("expected private IP matchers for non-public routes:\n%s", text)
	}

	if err := p.ApplyRoute(ctx, spi.RouteSpec{
		ID:       "pub",
		Hostname: "status.example.com",
		Upstream: "127.0.0.1:3001",
		Mode:     spi.AccessPublic,
		TLS:      true,
	}); err != nil {
		t.Fatalf("ApplyRoute(pub) error: %v", err)
	}
	pubRaw, _ := os.ReadFile(filepath.Join(ingressDir, "Caddyfile"))
	if !strings.Contains(string(pubRaw), "status.example.com {\n") {
		t.Fatalf("expected public route block:\n%s", string(pubRaw))
	}
	_ = p.RemoveRoute(ctx, "pub")

	if err := p.RemoveRoute(ctx, "vaultwarden"); err != nil {
		t.Fatalf("RemoveRoute() error: %v", err)
	}
	routes, _ := p.ListRoutes(ctx)
	if len(routes) != 1 || routes[0].ID != "plain" {
		t.Fatalf("expected 1 remaining route, got %+v", routes)
	}

	adminDown = true
	if h, _ := p.HealthCheck(ctx); h.State != spi.HealthDegraded {
		t.Fatalf("expected degraded health when admin API down, got %+v", h)
	}
}

func TestCaddySharedHostPathPrefixGrouping(t *testing.T) {
	ctx := context.Background()
	tmp := t.TempDir()
	p := NewCaddyProvider(filepath.Join(tmp, "ingress"), filepath.Join(tmp, "certs"))

	if err := p.ApplyRoute(ctx, spi.RouteSpec{
		ID:         "uptime",
		Hostname:   "lab.example.com",
		PathPrefix: "status/",
		Upstream:   "127.0.0.1:3001",
		Mode:       spi.AccessPublic,
		TLS:        true,
	}); err != nil {
		t.Fatalf("ApplyRoute(uptime) error: %v", err)
	}
	if err := p.ApplyRoute(ctx, spi.RouteSpec{
		ID:         "vault",
		Hostname:   "lab.example.com",
		PathPrefix: "/vault",
		Upstream:   "127.0.0.1:8081",
		Mode:       spi.AccessPublic,
		TLS:        true,
	}); err != nil {
		t.Fatalf("ApplyRoute(vault) error: %v", err)
	}

	rendered := p.RenderCaddyfile()
	if strings.Count(rendered, "lab.example.com {") != 1 {
		t.Fatalf("expected shared site block for lab.example.com, got:\n%s", rendered)
	}
	if !strings.Contains(rendered, "handle_path /status* {") || !strings.Contains(rendered, "handle_path /vault* {") {
		t.Fatalf("expected handle_path blocks for path prefixes, got:\n%s", rendered)
	}
}
