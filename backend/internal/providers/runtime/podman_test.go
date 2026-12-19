package runtime

import (
	"context"
	"testing"

	"github.com/homeops-dev/homeops/internal/providers/spi"
)

func TestPodmanComposeProviderMetaAndHealth(t *testing.T) {
	ctx := context.Background()
	p := NewPodmanComposeProvider(t.TempDir())
	if meta := p.Meta(); meta.ID != "podman" || meta.Category != spi.CategoryRuntime {
		t.Fatalf("unexpected podman meta: %+v", meta)
	}
	p.lookPath = func(bin string) (string, error) {
		if bin == "podman" {
			return "/usr/bin/podman", nil
		}
		return "", context.DeadlineExceeded
	}
	if h, err := p.HealthCheck(ctx); err != nil || h.State != spi.HealthHealthy {
		t.Fatalf("expected healthy podman, got (%+v, %v)", h, err)
	}
}
