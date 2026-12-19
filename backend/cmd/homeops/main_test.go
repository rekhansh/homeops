package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/homeops-dev/homeops/internal/platform"
	secretstore "github.com/homeops-dev/homeops/internal/providers/secret_store"
	"github.com/homeops-dev/homeops/internal/store"
)

func seedTempNode(t *testing.T) platform.Dirs {
	t.Helper()
	tmp := t.TempDir()
	dirs := platform.Dirs{
		ConfigDir: filepath.Join(tmp, "config"),
		StateDir:  filepath.Join(tmp, "state"),
		DataRoot:  filepath.Join(tmp, "data"),
	}
	_ = os.MkdirAll(dirs.ConfigDir, 0o755)
	_ = os.MkdirAll(filepath.Join(dirs.DataRoot, "apps", "vaultwarden"), 0o755)

	ctx := context.Background()
	st, err := store.OpenJSON(filepath.Join(dirs.StateDir, "state.json"))
	if err != nil {
		t.Fatalf("OpenJSON() error: %v", err)
	}
	_ = st.SaveNodeConfig(ctx, store.NodeConfig{
		Initialized: true,
		NodeName:    "lab",
		DataRoot:    dirs.DataRoot,
	})
	_ = st.SaveAuthState(ctx, store.AuthState{AdminHashB64: "hash", AdminSaltB64: "salt"})
	_ = st.SaveApp(ctx, store.AppRecord{ID: "vaultwarden", Status: "running"})
	_ = st.Close()

	vault := secretstore.NewEncryptedFileStore(filepath.Join(dirs.StateDir, "secrets.enc"))
	_ = vault.Unlock(ctx, "pass")
	return dirs
}

func TestResetDryRunAuthAndAllData(t *testing.T) {
	dirs := seedTempNode(t)

	// 1. Dry-run does not remove secrets.enc.
	msg, err := executeReset(dirs, resetOptions{Scope: "auth", Yes: false})
	if err != nil || !strings.Contains(msg, "Dry-run preview") {
		t.Fatalf("expected dry-run preview, got (%q, %v)", msg, err)
	}
	if _, err := os.Stat(filepath.Join(dirs.StateDir, "secrets.enc")); err != nil {
		t.Fatalf("dry-run should not delete secrets.enc")
	}

	// 2. Auth reset removes secrets.enc, clears auth & initialized, preserves apps and dataRoot.
	if _, err := executeReset(dirs, resetOptions{Scope: "auth", Yes: true}); err != nil {
		t.Fatalf("executeReset(auth) error: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dirs.StateDir, "secrets.enc")); !os.IsNotExist(err) {
		t.Fatalf("expected secrets.enc deleted after auth reset")
	}
	st, _ := store.OpenJSON(filepath.Join(dirs.StateDir, "state.json"))
	cfg, _ := st.GetNodeConfig(context.Background())
	authState, _ := st.GetAuthState(context.Background())
	apps, _ := st.ListApps(context.Background())
	_ = st.Close()
	if cfg.Initialized || authState.AdminHashB64 != "" || len(apps) != 1 {
		t.Fatalf("unexpected state after auth reset: cfg=%+v auth=%+v apps=%d", cfg, authState, len(apps))
	}
	if _, err := os.Stat(filepath.Join(dirs.DataRoot, "apps", "vaultwarden")); err != nil {
		t.Fatalf("auth reset must preserve app workload data")
	}

	// 3. Full factory reset (all-data) removes ConfigDir, StateDir, and DataRoot.
	if _, err := executeReset(dirs, resetOptions{Scope: "all-data", Yes: true}); err != nil {
		t.Fatalf("executeReset(all-data) error: %v", err)
	}
	for _, p := range []string{dirs.ConfigDir, dirs.StateDir, dirs.DataRoot} {
		if _, err := os.Stat(p); !os.IsNotExist(err) {
			t.Fatalf("expected %s deleted after all-data reset", p)
		}
	}
}
