package secretstore

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"github.com/homeops-dev/homeops/internal/providers/spi"
)

func TestEncryptedFileStoreLifecycle(t *testing.T) {
	ctx := context.Background()
	vaultPath := filepath.Join(t.TempDir(), "secrets.enc")

	store := NewEncryptedFileStore(vaultPath)
	// Locked store checks.
	if h, _ := store.HealthCheck(ctx); h.State != spi.HealthDegraded {
		t.Fatalf("expected degraded health when locked, got %+v", h)
	}
	if _, err := store.Get(ctx, "k"); !errors.Is(err, ErrLocked) {
		t.Fatalf("expected ErrLocked before Unlock, got %v", err)
	}
	if err := store.Set(ctx, "k", "v"); !errors.Is(err, ErrLocked) {
		t.Fatalf("expected ErrLocked on Set before Unlock, got %v", err)
	}

	if err := store.Unlock(ctx, "master-pass-123"); err != nil {
		t.Fatalf("Unlock(init) error: %v", err)
	}
	if h, _ := store.HealthCheck(ctx); h.State != spi.HealthHealthy {
		t.Fatalf("expected healthy after Unlock, got %+v", h)
	}
	if err := store.Set(ctx, "cloudflare_api_token", "cf-secret-xyz"); err != nil {
		t.Fatalf("Set() error: %v", err)
	}
	if err := store.Set(ctx, "aws_key", "AKIA123"); err != nil {
		t.Fatalf("Set(aws_key) error: %v", err)
	}

	keys, err := store.ListKeys(ctx)
	if err != nil || len(keys) != 2 || keys[0] != "aws_key" {
		t.Fatalf("unexpected ListKeys: (%+v, %v)", keys, err)
	}

	// Re-open with wrong passphrase must fail.
	wrong := NewEncryptedFileStore(vaultPath)
	if err := wrong.Unlock(ctx, "wrong-pass"); err == nil {
		t.Fatalf("expected Unlock with wrong passphrase to fail")
	}

	// Re-open with correct passphrase must decrypt.
	reopened := NewEncryptedFileStore(vaultPath)
	if err := reopened.Unlock(ctx, "master-pass-123"); err != nil {
		t.Fatalf("Unlock(reopen) error: %v", err)
	}
	got, err := reopened.Get(ctx, "cloudflare_api_token")
	if err != nil || got != "cf-secret-xyz" {
		t.Fatalf("Get() = (%q, %v), want (%q, nil)", got, err, "cf-secret-xyz")
	}
	if _, err := reopened.Get(ctx, "missing"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound for missing key, got %v", err)
	}

	if err := reopened.Delete(ctx, "aws_key"); err != nil {
		t.Fatalf("Delete() error: %v", err)
	}
	if _, err := reopened.Get(ctx, "aws_key"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound after Delete, got %v", err)
	}
}
