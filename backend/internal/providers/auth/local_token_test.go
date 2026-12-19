package auth

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	secretstore "github.com/homeops-dev/homeops/internal/providers/secret_store"
	"github.com/homeops-dev/homeops/internal/providers/spi"
	"github.com/homeops-dev/homeops/internal/store"
)

func TestLocalTokenAuthAndPairingFlows(t *testing.T) {
	ctx := context.Background()
	tmp := t.TempDir()

	st, err := store.OpenJSON(filepath.Join(tmp, "state.json"))
	if err != nil {
		t.Fatalf("OpenJSON() error: %v", err)
	}
	vault := secretstore.NewEncryptedFileStore(filepath.Join(tmp, "secrets.enc"))
	if err := vault.Unlock(ctx, "vault-pass"); err != nil {
		t.Fatalf("Unlock() error: %v", err)
	}

	p := NewLocalTokenProvider(st, vault)
	if h, _ := p.HealthCheck(ctx); h.State != spi.HealthDegraded {
		t.Fatalf("expected degraded health before SetAdminPassword, got %+v", h)
	}

	if err := p.SetAdminPassword(ctx, "admin-secret"); err != nil {
		t.Fatalf("SetAdminPassword() error: %v", err)
	}
	if h, _ := p.HealthCheck(ctx); h.State != spi.HealthHealthy {
		t.Fatalf("expected healthy after SetAdminPassword, got %+v", h)
	}

	if _, err := p.Authenticate(ctx, map[string]string{"password": "wrong"}); err == nil {
		t.Fatalf("expected invalid password error")
	}

	jwt, err := p.Authenticate(ctx, map[string]string{"password": "admin-secret"})
	if err != nil {
		t.Fatalf("Authenticate() error: %v", err)
	}
	principal, err := p.VerifyRequest(ctx, jwt)
	if err != nil || principal.Subject != "admin" {
		t.Fatalf("VerifyRequest() = (%+v, %v)", principal, err)
	}

	// Tampered JWT must fail.
	if _, err := p.VerifyRequest(ctx, jwt+"tamper"); err == nil {
		t.Fatalf("expected tampered JWT to fail verification")
	}

	// Pairing token: one-time use and expiration.
	pairTok, err := p.CreatePairingToken(ctx, "operator", time.Minute)
	if err != nil {
		t.Fatalf("CreatePairingToken() error: %v", err)
	}
	devJWT, err := p.ExchangePairingToken(ctx, pairTok, "pixel-9")
	if err != nil {
		t.Fatalf("ExchangePairingToken() error: %v", err)
	}
	// Replay of consumed pairing token must fail.
	if _, err := p.ExchangePairingToken(ctx, pairTok, "pixel-9"); err == nil {
		t.Fatalf("expected consumed pairing token replay to fail")
	}

	devPrincipal, err := p.VerifyRequest(ctx, devJWT)
	if err != nil || devPrincipal.Role != "operator" {
		t.Fatalf("VerifyRequest(device) = (%+v, %v)", devPrincipal, err)
	}

	// Device listing and immediate revocation check.
	devs, err := p.ListDevices(ctx)
	if err != nil || len(devs) != 1 || devs[0].Name != "pixel-9" {
		t.Fatalf("ListDevices() = (%+v, %v)", devs, err)
	}
	if err := p.RevokeDevice(ctx, devs[0].ID); err != nil {
		t.Fatalf("RevokeDevice() error: %v", err)
	}
	if _, err := p.VerifyRequest(ctx, devJWT); err == nil {
		t.Fatalf("expected revoked device JWT to fail verification")
	}
	if err := p.RevokeDevice(ctx, "dev_missing"); err == nil {
		t.Fatalf("expected revoking missing device to fail")
	}

	// Expired pairing token must fail.
	p.mu.Lock()
	p.pairing["expired-tok"] = pairingEntry{Scope: "operator", ExpiresAt: time.Now().Add(-time.Second)}
	p.mu.Unlock()
	if _, err := p.ExchangePairingToken(ctx, "expired-tok", "late-phone"); err == nil {
		t.Fatalf("expected expired pairing token to fail")
	}

	// Simulate daemon restart: vault is locked until admin signs in with matching passphrase.
	dir := t.TempDir()
	st2, err := store.OpenJSON(filepath.Join(dir, "state.json"))
	if err != nil {
		t.Fatalf("OpenJSON() error: %v", err)
	}
	v1 := secretstore.NewEncryptedFileStore(filepath.Join(dir, "secrets.enc"))
	if err := v1.Unlock(ctx, "restart-pass"); err != nil {
		t.Fatalf("Unlock() error: %v", err)
	}
	p1 := NewLocalTokenProvider(st2, v1)
	if err := p1.SetAdminPassword(ctx, "restart-pass"); err != nil {
		t.Fatalf("SetAdminPassword() error: %v", err)
	}

	// Fresh vault instance starts locked (as happens on homeopsd restart without HOMEOPS_PASSPHRASE).
	v2 := secretstore.NewEncryptedFileStore(filepath.Join(dir, "secrets.enc"))
	p2 := NewLocalTokenProvider(st2, v2)
	if _, err := p2.Authenticate(ctx, map[string]string{"password": "wrong"}); err == nil {
		t.Fatalf("expected wrong password to fail on locked vault")
	}
	jwt2, err := p2.Authenticate(ctx, map[string]string{"password": "restart-pass"})
	if err != nil {
		t.Fatalf("expected login to unlock vault after restart, got: %v", err)
	}
	if _, err := p2.VerifyRequest(ctx, jwt2); err != nil {
		t.Fatalf("VerifyRequest() after unlock failed: %v", err)
	}

	// Custom sessionTtlHours & RefreshToken.
	if err := p2.Configure(ctx, map[string]any{"sessionTtlHours": 72}, nil); err != nil {
		t.Fatalf("Configure() error: %v", err)
	}
	refreshed, err := p2.RefreshToken(ctx, spi.Principal{Subject: "admin", Role: "admin", Scopes: []string{"*"}})
	if err != nil {
		t.Fatalf("RefreshToken() error: %v", err)
	}
	if rp, err := p2.VerifyRequest(ctx, refreshed); err != nil || rp.Subject != "admin" {
		t.Fatalf("VerifyRequest(refreshed) = (%+v, %v)", rp, err)
	}
}
