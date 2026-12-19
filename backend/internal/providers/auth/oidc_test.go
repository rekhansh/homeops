package auth

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/homeops-dev/homeops/internal/providers/spi"
)

type roundTripFn func(*http.Request) (*http.Response, error)

func (f roundTripFn) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestOIDCProviderDiscoveryAndAuthURL(t *testing.T) {
	ctx := context.Background()
	p := NewOIDCProvider(nil)
	p.httpClient = &http.Client{
		Transport: roundTripFn(func(r *http.Request) (*http.Response, error) {
			rec := httptest.NewRecorder()
			if strings.HasSuffix(r.URL.Path, "/.well-known/openid-configuration") {
				rec.WriteHeader(http.StatusOK)
				_, _ = rec.WriteString(`{"issuer":"https://sso.lab.internal"}`)
			} else {
				rec.WriteHeader(http.StatusNotFound)
			}
			return rec.Result(), nil
		}),
	}

	_ = p.Configure(ctx, map[string]any{
		"issuerUrl":   "https://sso.lab.internal",
		"clientId":    "homeops-client",
		"redirectUri": "https://homeops.lab.internal/callback",
	}, nil)

	if h, _ := p.HealthCheck(ctx); h.State != spi.HealthHealthy {
		t.Fatalf("expected healthy oidc discovery, got %+v", h)
	}
	u, err := p.AuthorizationURL("state123")
	if err != nil || !strings.Contains(u, "client_id=homeops-client") || !strings.Contains(u, "state=state123") {
		t.Fatalf("AuthorizationURL() = (%q, %v)", u, err)
	}
}
