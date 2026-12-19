package auth

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/homeops-dev/homeops/internal/providers/spi"
)

// OIDCProvider implements spi.AuthProvider metadata, discovery checks, and token delegation
// for external identity providers (Authentik, Authelia, Keycloak).
type OIDCProvider struct {
	mu           sync.RWMutex
	issuerURL    string
	clientID     string
	clientSecret string
	redirectURI  string
	fallback     *LocalTokenProvider
	httpClient   *http.Client
}

// NewOIDCProvider constructs an OIDC AuthProvider.
func NewOIDCProvider(fallback *LocalTokenProvider) *OIDCProvider {
	return &OIDCProvider{
		fallback:   fallback,
		httpClient: &http.Client{Timeout: 5 * time.Second},
	}
}

// Meta returns provider metadata and JSON Schema.
func (p *OIDCProvider) Meta() spi.ProviderMeta {
	return spi.ProviderMeta{
		ID:           "oidc",
		Category:     spi.CategoryAuth,
		DisplayName:  "OpenID Connect (OIDC)",
		Version:      "0.1.0",
		Description:  "Integrate Authentik, Authelia, or Keycloak SSO via OpenID Connect discovery.",
		Capabilities: []string{"sso", "oidc_discovery", "jwt"},
		ConfigSchema: json.RawMessage(`{
			"type":"object",
			"required":["issuerUrl","clientId"],
			"properties":{
				"issuerUrl":{"type":"string","title":"OIDC Issuer URL"},
				"clientId":{"type":"string","title":"Client ID"},
				"clientSecret":{"type":"string","title":"Client Secret","format":"secret"},
				"redirectUri":{"type":"string","title":"Callback Redirect URI"}
			}
		}`),
	}
}

// Configure stores OIDC client configuration and resolves clientSecret from SecretStore.
func (p *OIDCProvider) Configure(ctx context.Context, cfg map[string]any, secrets spi.SecretReader) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if iss, ok := cfg["issuerUrl"].(string); ok {
		p.issuerURL = strings.TrimRight(strings.TrimSpace(iss), "/")
	}
	if cid, ok := cfg["clientId"].(string); ok {
		p.clientID = strings.TrimSpace(cid)
	}
	if redir, ok := cfg["redirectUri"].(string); ok {
		p.redirectURI = strings.TrimSpace(redir)
	}
	if sec, ok := cfg["clientSecret"].(string); ok && strings.TrimSpace(sec) != "" {
		p.clientSecret = strings.TrimSpace(sec)
	} else if secrets != nil {
		if stored, err := secrets.Get(ctx, "providers.auth.oidc.clientSecret"); err == nil {
			p.clientSecret = strings.TrimSpace(stored)
		}
	}
	return nil
}

// HealthCheck queries `<issuerUrl>/.well-known/openid-configuration` when configured.
func (p *OIDCProvider) HealthCheck(ctx context.Context) (spi.HealthStatus, error) {
	p.mu.RLock()
	issuer, clientID, client := p.issuerURL, p.clientID, p.httpClient
	p.mu.RUnlock()

	if issuer == "" || clientID == "" {
		return spi.HealthStatus{
			State:     spi.HealthDegraded,
			Message:   "OIDC issuerUrl and clientId not configured",
			CheckedAt: time.Now(),
		}, nil
	}
	discoveryURL := issuer + "/.well-known/openid-configuration"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, discoveryURL, nil)
	if err != nil {
		return spi.HealthStatus{State: spi.HealthUnhealthy, Message: err.Error(), CheckedAt: time.Now()}, nil
	}
	resp, err := client.Do(req)
	if err != nil {
		return spi.HealthStatus{State: spi.HealthUnhealthy, Message: err.Error(), CheckedAt: time.Now()}, nil
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return spi.HealthStatus{
			State:     spi.HealthUnhealthy,
			Message:   fmt.Sprintf("OIDC discovery HTTP %d", resp.StatusCode),
			CheckedAt: time.Now(),
		}, nil
	}
	return spi.HealthStatus{
		State:     spi.HealthHealthy,
		Message:   "OIDC discovery verified (" + issuer + ")",
		CheckedAt: time.Now(),
	}, nil
}

// AuthorizationURL constructs an OIDC authorize redirect URL.
func (p *OIDCProvider) AuthorizationURL(state string) (string, error) {
	p.mu.RLock()
	issuer, clientID, redirectURI := p.issuerURL, p.clientID, p.redirectURI
	p.mu.RUnlock()
	if issuer == "" || clientID == "" {
		return "", fmt.Errorf("oidc issuerUrl and clientId are required")
	}
	q := url.Values{
		"response_type": {"code"},
		"client_id":     {clientID},
		"scope":         {"openid profile email"},
		"state":         {state},
	}
	if redirectURI != "" {
		q.Set("redirect_uri", redirectURI)
	}
	return issuer + "/authorize?" + q.Encode(), nil
}

// Authenticate validates credentials via fallback LocalTokenProvider when present.
func (p *OIDCProvider) Authenticate(ctx context.Context, credentials map[string]string) (string, error) {
	if p.fallback != nil {
		return p.fallback.Authenticate(ctx, credentials)
	}
	return "", ErrInvalidCredentials
}

// CreatePairingToken delegates pairing token creation.
func (p *OIDCProvider) CreatePairingToken(ctx context.Context, scope string, ttl time.Duration) (string, error) {
	if p.fallback != nil {
		return p.fallback.CreatePairingToken(ctx, scope, ttl)
	}
	return "", fmt.Errorf("pairing requires local token store")
}

// ExchangePairingToken delegates pairing token exchange.
func (p *OIDCProvider) ExchangePairingToken(ctx context.Context, token, deviceName string) (string, error) {
	if p.fallback != nil {
		return p.fallback.ExchangePairingToken(ctx, token, deviceName)
	}
	return "", ErrInvalidToken
}

// VerifyRequest verifies local HS256 JWT tokens.
func (p *OIDCProvider) VerifyRequest(ctx context.Context, token string) (spi.Principal, error) {
	if p.fallback != nil {
		return p.fallback.VerifyRequest(ctx, token)
	}
	return spi.Principal{}, ErrInvalidToken
}
