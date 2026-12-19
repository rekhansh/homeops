package backup

import (
	"context"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	secretstore "github.com/homeops-dev/homeops/internal/providers/secret_store"
	"github.com/homeops-dev/homeops/internal/providers/spi"
)

type recordedCall struct {
	env  []string
	args []string
}

type fakeRunner struct {
	calls        []recordedCall
	failSnapshot bool
}

func (f *fakeRunner) Run(_ context.Context, env []string, args ...string) ([]byte, error) {
	f.calls = append(f.calls, recordedCall{env: env, args: args})
	if len(args) > 0 {
		switch args[0] {
		case "snapshots":
			if f.failSnapshot {
				f.failSnapshot = false
				return nil, fmt.Errorf("repo does not exist")
			}
			return []byte(`[{"id":"abcdef123456","short_id":"abcdef12","time":"2026-12-08T10:00:00Z","tags":["homeops","app:vaultwarden"]}]`), nil
		case "backup":
			return []byte(`{"message_type":"summary","snapshot_id":"snap9988","total_bytes_processed":4096}`), nil
		case "init":
			return []byte(`created restic repository`), nil
		case "restore":
			return []byte(`restored`), nil
		}
	}
	return nil, nil
}

func TestBuildRepositoryURIAllTargets(t *testing.T) {
	cases := []struct {
		name string
		cfg  map[string]any
		want string
	}{
		{
			name: "local-disk",
			cfg:  map[string]any{"targetKind": "local-disk", "path": "/mnt/backups"},
			want: filepath.Clean("/mnt/backups"),
		},
		{
			name: "s3",
			cfg:  map[string]any{"targetKind": "s3", "endpoint": "s3.us-west-2.amazonaws.com", "bucket": "homelab-bak", "path": "homeops"},
			want: "s3:s3.us-west-2.amazonaws.com/homelab-bak/homeops",
		},
		{
			name: "b2",
			cfg:  map[string]any{"targetKind": "b2", "bucket": "b2-homelab", "path": "restic"},
			want: "b2:b2-homelab:restic",
		},
		{
			name: "sftp",
			cfg:  map[string]any{"targetKind": "sftp", "user": "backup", "host": "nas.local", "path": "/volume1/restic"},
			want: "sftp:backup@nas.local:/volume1/restic",
		},
	}

	for _, tc := range cases {
		got, err := BuildRepositoryURI(tc.cfg)
		if err != nil || got != tc.want {
			t.Fatalf("%s: BuildRepositoryURI() = (%q, %v), want %q", tc.name, got, err, tc.want)
		}
	}
}

func TestResticLifecycleAndSecrets(t *testing.T) {
	ctx := context.Background()
	tmp := t.TempDir()
	vault := secretstore.NewEncryptedFileStore(filepath.Join(tmp, "secrets.enc"))
	_ = vault.Unlock(ctx, "pass")
	_ = vault.Set(ctx, "providers.backup.restic.resticPassword", "repo-secret")
	_ = vault.Set(ctx, "providers.backup.restic.accessKeyId", "AKIA123")
	_ = vault.Set(ctx, "providers.backup.restic.secretAccessKey", "SECRET456")

	runner := &fakeRunner{failSnapshot: true}
	p := NewResticProvider()
	p.runner = runner
	p.lookPath = func(string) (string, error) { return "/usr/bin/restic", nil }

	if h, _ := p.HealthCheck(ctx); h.State != spi.HealthHealthy {
		t.Fatalf("expected healthy restic health check, got %+v", h)
	}
	if err := p.Configure(ctx, map[string]any{
		"targetKind": "s3",
		"bucket":     "my-bucket",
		"endpoint":   "minio.local:9000",
	}, vault); err != nil {
		t.Fatalf("Configure() error: %v", err)
	}

	if err := p.InitRepo(ctx, nil); err != nil {
		t.Fatalf("InitRepo() error: %v", err)
	}
	snap, err := p.Snapshot(ctx, "vaultwarden", []string{filepath.Join(tmp, "data")})
	if err != nil || snap.ID != "snap9988" || snap.SizeBytes != 4096 {
		t.Fatalf("Snapshot() = (%+v, %v)", snap, err)
	}
	list, err := p.ListSnapshots(ctx, "vaultwarden")
	if err != nil || len(list) != 1 || list[0].ID != "abcdef12" || list[0].AppID != "vaultwarden" {
		t.Fatalf("ListSnapshots() = (%+v, %v)", list, err)
	}
	restoreDir := filepath.Join(tmp, "restore")
	if err := p.Restore(ctx, "abcdef12", restoreDir); err != nil {
		t.Fatalf("Restore() error: %v", err)
	}

	if len(runner.calls) < 5 {
		t.Fatalf("expected init + snapshot + list + restore calls, got %d", len(runner.calls))
	}
	backupCall := runner.calls[2]
	if !slices.Contains(backupCall.env, "RESTIC_PASSWORD=repo-secret") ||
		!slices.Contains(backupCall.env, "AWS_ACCESS_KEY_ID=AKIA123") {
		t.Fatalf("expected secret env vars on restic call, got %v", backupCall.env)
	}
	if !strings.HasPrefix(strings.Join(backupCall.args, " "), "backup --json --tag homeops --tag app:vaultwarden") {
		t.Fatalf("unexpected backup args: %v", backupCall.args)
	}
}
