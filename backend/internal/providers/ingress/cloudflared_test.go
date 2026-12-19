package ingress

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/homeops-dev/homeops/internal/providers/spi"
)

func TestCloudflareTunnelProviderRoutesAndAPISync(t *testing.T) {
	ctx := context.Background()
	tmp := t.TempDir()

	var syncedBody map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/accounts/acc-1/cfd_tunnel/tun-1":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"success": true,
				"result":  map[string]any{"status": "healthy", "name": "homeops-tunnel"},
			})
		case r.Method == http.MethodPut && r.URL.Path == "/accounts/acc-1/cfd_tunnel/tun-1/configurations":
			_ = json.NewDecoder(r.Body).Decode(&syncedBody)
			_ = json.NewEncoder(w).Encode(map[string]any{"success": true})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	p := NewCloudflareTunnelProvider(tmp)
	p.apiBaseURL = srv.URL

	if h, _ := p.HealthCheck(ctx); h.State != spi.HealthDegraded {
		t.Fatalf("expected degraded when unconfigured, got %+v", h)
	}

	if err := p.Configure(ctx, map[string]any{
		"accountId": "acc-1",
		"tunnelId":  "tun-1",
		"apiToken":  "cf-secret",
	}, nil); err != nil {
		t.Fatalf("Configure() error: %v", err)
	}

	if got := p.TunnelCNAMETarget(); got != "tun-1.cfargotunnel.com" {
		t.Fatalf("TunnelCNAMETarget() = %q", got)
	}

	h, err := p.HealthCheck(ctx)
	if err != nil || h.State != spi.HealthHealthy {
		t.Fatalf("expected healthy tunnel, got (%+v, %v)", h, err)
	}

	if err := p.ApplyRoute(ctx, spi.RouteSpec{
		ID:       "immich",
		Hostname: "photos.example.com",
		Upstream: "127.0.0.1:2283",
		Mode:     spi.AccessPublic,
		TLS:      true,
	}); err != nil {
		t.Fatalf("ApplyRoute() error: %v", err)
	}

	rawCfg, err := os.ReadFile(filepath.Join(tmp, "cloudflared-config.yml"))
	if err != nil || !strings.Contains(string(rawCfg), "photos.example.com") {
		t.Fatalf("expected cloudflared-config.yml written, got (%q, %v)", string(rawCfg), err)
	}
	if syncedBody == nil {
		t.Fatalf("expected Cloudflare API configuration sync")
	}
}

func TestCloudflareTunnelTokenParsesAccountAndTunnelID(t *testing.T) {
	// {"a":"acc-from-tok","t":"tun-from-tok","s":"secret"}
	tok := "eyJhIjoiYWNjLWZyb20tdG9rIiwidCI6InR1bi1mcm9tLXRvayIsInMiOiJzZWNyZXQifQ=="
	p := NewCloudflareTunnelProvider(t.TempDir())
	if err := p.Configure(context.Background(), map[string]any{"tunnelToken": tok}, nil); err != nil {
		t.Fatalf("Configure() error: %v", err)
	}
	if got := p.TunnelCNAMETarget(); got != "tun-from-tok.cfargotunnel.com" {
		t.Fatalf("TunnelCNAMETarget() = %q, want tun-from-tok.cfargotunnel.com", got)
	}
	if err := p.ApplyRoute(context.Background(), spi.RouteSpec{
		ID:       "app",
		Hostname: "app.example.com",
		Upstream: "127.0.0.1:8080",
		Mode:     spi.AccessPublic,
	}); err == nil {
		t.Fatalf("expected ApplyRoute to fail when tunnelToken is set without apiToken")
	}
}
