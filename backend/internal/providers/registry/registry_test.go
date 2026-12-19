package registry

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/homeops-dev/homeops/internal/providers/spi"
)

type stubProvider struct {
	id  string
	cat spi.ProviderCategory
}

func (s *stubProvider) Meta() spi.ProviderMeta {
	return spi.ProviderMeta{
		ID:           s.id,
		Category:     s.cat,
		DisplayName:  s.id,
		Version:      "0.1.0",
		ConfigSchema: json.RawMessage(`{"type":"object"}`),
	}
}

func (s *stubProvider) Configure(context.Context, map[string]any, spi.SecretReader) error {
	return nil
}

func (s *stubProvider) HealthCheck(context.Context) (spi.HealthStatus, error) {
	return spi.HealthStatus{State: spi.HealthHealthy, CheckedAt: time.Now()}, nil
}

func TestRegistryRegisterCreateAndErrors(t *testing.T) {
	reg := New()
	if err := reg.Register(nil); err == nil {
		t.Fatalf("expected error on nil factory")
	}

	cfFactory := func() spi.Provider { return &stubProvider{id: "cloudflare", cat: spi.CategoryDNS} }
	if err := reg.Register(cfFactory); err != nil {
		t.Fatalf("Register(cloudflare) error: %v", err)
	}
	if err := reg.Register(cfFactory); err == nil {
		t.Fatalf("expected error on duplicate registration")
	}
	if err := reg.Register(func() spi.Provider { return &stubProvider{id: "caddy", cat: spi.CategoryIngress} }); err != nil {
		t.Fatalf("Register(caddy) error: %v", err)
	}

	p, err := reg.Create(spi.CategoryDNS, "cloudflare")
	if err != nil || p.Meta().ID != "cloudflare" {
		t.Fatalf("Create() = (%+v, %v)", p, err)
	}
	if _, err := reg.Create(spi.CategoryDNS, "missing"); err == nil {
		t.Fatalf("expected error on unknown provider")
	}

	list := reg.ListMeta()
	if len(list) != 2 || list[0].Category != spi.CategoryDNS || list[1].Category != spi.CategoryIngress {
		t.Fatalf("unexpected sorted ListMeta output: %+v", list)
	}
}
