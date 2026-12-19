package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/homeops-dev/homeops/internal/platform"
	"github.com/homeops-dev/homeops/internal/providers/auth"
	"github.com/homeops-dev/homeops/internal/providers/registry"
	secretstore "github.com/homeops-dev/homeops/internal/providers/secret_store"
	"github.com/homeops-dev/homeops/internal/providers/spi"
	"github.com/homeops-dev/homeops/internal/store"
)

func TestSecurityHeadersStrictCORSAndLoginRateLimit(t *testing.T) {
	tmp := t.TempDir()
	st, err := store.OpenJSON(filepath.Join(tmp, "state.json"))
	if err != nil {
		t.Fatalf("OpenJSON() error: %v", err)
	}
	defer func() { _ = st.Close() }()

	vault := secretstore.NewEncryptedFileStore(filepath.Join(tmp, "secrets.enc"))
	reg := registry.New()
	_ = reg.Register(func() spi.Provider { return auth.NewLocalTokenProvider(st, vault) })
	srv := NewServer(ServerDeps{
		Platform: platform.New(),
		Store:    st,
		Secrets:  vault,
		Registry: reg,
		Auth:     auth.NewLocalTokenProvider(st, vault),
	})

	initBody, _ := json.Marshal(nodeInitRequest{NodeName: "sec-node", Passphrase: "strong-password"})
	initRR := httptest.NewRecorder()
	srv.ServeHTTP(initRR, httptest.NewRequest(http.MethodPost, "/api/v1/nodes/init", bytes.NewReader(initBody)))
	if initRR.Code != http.StatusOK {
		t.Fatalf("POST /nodes/init = %d (%s)", initRR.Code, initRR.Body.String())
	}

	// Verify security headers and strict CORS (reject localhost.evil.com, allow localhost:8080).
	preflight := httptest.NewRequest(http.MethodOptions, "/api/v1/health", nil)
	preflight.Header.Set("Origin", "http://localhost.evil.com")
	preflightRR := httptest.NewRecorder()
	srv.ServeHTTP(preflightRR, preflight)
	if got := preflightRR.Header().Get("Access-Control-Allow-Origin"); got != "" {
		t.Fatalf("expected evil origin to be rejected, got %q", got)
	}
	if preflightRR.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("expected X-Content-Type-Options: nosniff")
	}
	if preflightRR.Header().Get("X-Frame-Options") != "SAMEORIGIN" {
		t.Fatalf("expected X-Frame-Options: SAMEORIGIN")
	}

	okOrigin := httptest.NewRequest(http.MethodOptions, "/api/v1/health", nil)
	okOrigin.Header.Set("Origin", "http://localhost:8080")
	okOriginRR := httptest.NewRecorder()
	srv.ServeHTTP(okOriginRR, okOrigin)
	if got := okOriginRR.Header().Get("Access-Control-Allow-Origin"); got != "http://localhost:8080" {
		t.Fatalf("expected localhost:8080 origin allowed, got %q", got)
	}

	// Verify rate limiting after 10 failed login attempts from the same IP.
	badBody, _ := json.Marshal(loginRequest{Password: "wrong"})
	for i := 0; i < authMaxFailures; i++ {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewReader(badBody))
		req.RemoteAddr = "203.0.113.10:12345"
		rr := httptest.NewRecorder()
		srv.ServeHTTP(rr, req)
		if rr.Code != http.StatusUnauthorized {
			t.Fatalf("attempt %d: expected 401, got %d", i+1, rr.Code)
		}
	}

	blockedReq := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewReader(badBody))
	blockedReq.RemoteAddr = "203.0.113.10:12345"
	blockedRR := httptest.NewRecorder()
	srv.ServeHTTP(blockedRR, blockedReq)
	if blockedRR.Code != http.StatusTooManyRequests {
		t.Fatalf("expected 429 Too Many Requests, got %d", blockedRR.Code)
	}
	if blockedRR.Header().Get("Retry-After") == "" {
		t.Fatalf("expected Retry-After header on 429 response")
	}

	// A different IP can still log in cleanly.
	goodBody, _ := json.Marshal(loginRequest{Password: "strong-password"})
	goodReq := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewReader(goodBody))
	goodReq.RemoteAddr = "203.0.113.11:12345"
	goodRR := httptest.NewRecorder()
	srv.ServeHTTP(goodRR, goodReq)
	if goodRR.Code != http.StatusOK {
		t.Fatalf("expected 200 from separate IP, got %d (%s)", goodRR.Code, goodRR.Body.String())
	}
}
