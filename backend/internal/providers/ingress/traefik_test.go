package ingress

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/homeops-dev/homeops/internal/providers/spi"
)

func TestTraefikProviderApplyListRemove(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	p := NewTraefikProvider(dir)

	if h, _ := p.HealthCheck(ctx); h.State != spi.HealthHealthy {
		t.Fatalf("expected healthy traefik, got %+v", h)
	}
	if err := p.ApplyRoute(ctx, spi.RouteSpec{
		ID:       "jellyfin",
		Hostname: "media.home.example.com",
		Upstream: "127.0.0.1:8096",
		Mode:     spi.AccessLANOnly,
		TLS:      true,
	}); err != nil {
		t.Fatalf("ApplyRoute() error: %v", err)
	}

	raw, err := os.ReadFile(filepath.Join(dir, "homeops-routes.yml"))
	if err != nil || !strings.Contains(string(raw), "Host(`media.home.example.com`)") || !strings.Contains(string(raw), "http://127.0.0.1:8096") {
		t.Fatalf("unexpected traefik routes file: %v\n%s", err, string(raw))
	}

	routes, _ := p.ListRoutes(ctx)
	if len(routes) != 1 || routes[0].ID != "jellyfin" {
		t.Fatalf("ListRoutes() = %+v", routes)
	}
	if err := p.RemoveRoute(ctx, "jellyfin"); err != nil {
		t.Fatalf("RemoveRoute() error: %v", err)
	}
	routes, _ = p.ListRoutes(ctx)
	if len(routes) != 0 {
		t.Fatalf("expected 0 routes after removal, got %+v", routes)
	}
}
