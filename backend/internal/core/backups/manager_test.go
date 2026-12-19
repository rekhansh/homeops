package backups

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/homeops-dev/homeops/internal/core/events"
	"github.com/homeops-dev/homeops/internal/platform"
	"github.com/homeops-dev/homeops/internal/providers/catalog"
	secretstore "github.com/homeops-dev/homeops/internal/providers/secret_store"
	"github.com/homeops-dev/homeops/internal/providers/spi"
	"github.com/homeops-dev/homeops/internal/store"
)

type fakeBackupProvider struct {
	initCalled    bool
	snapCalled    bool
	restoreCalled bool
	restoredTo    string
}

func (f *fakeBackupProvider) Meta() spi.ProviderMeta {
	return spi.ProviderMeta{ID: "restic", Category: spi.CategoryBackup, ConfigSchema: json.RawMessage(`{}`)}
}
func (f *fakeBackupProvider) Configure(context.Context, map[string]any, spi.SecretReader) error {
	return nil
}
func (f *fakeBackupProvider) HealthCheck(context.Context) (spi.HealthStatus, error) {
	return spi.HealthStatus{State: spi.HealthHealthy, CheckedAt: time.Now()}, nil
}
func (f *fakeBackupProvider) InitRepo(context.Context, map[string]any) error {
	f.initCalled = true
	return nil
}
func (f *fakeBackupProvider) Snapshot(_ context.Context, appID string, _ []string) (spi.SnapshotInfo, error) {
	f.snapCalled = true
	return spi.SnapshotInfo{ID: "snap_001", AppID: appID, CreatedAt: time.Now().UTC(), SizeBytes: 2048}, nil
}
func (f *fakeBackupProvider) ListSnapshots(_ context.Context, appID string) ([]spi.SnapshotInfo, error) {
	return []spi.SnapshotInfo{{ID: "snap_001", AppID: appID, CreatedAt: time.Now().UTC(), SizeBytes: 2048}}, nil
}
func (f *fakeBackupProvider) Restore(_ context.Context, _ string, destPath string) error {
	f.restoreCalled = true
	f.restoredTo = destPath
	return os.MkdirAll(destPath, 0o755)
}

type fakeRuntime struct {
	execCalls [][]string
	downCalls int
	upCalls   int
}

func (f *fakeRuntime) Meta() spi.ProviderMeta {
	return spi.ProviderMeta{ID: "fake", Category: spi.CategoryRuntime, ConfigSchema: json.RawMessage(`{}`)}
}
func (f *fakeRuntime) Configure(context.Context, map[string]any, spi.SecretReader) error { return nil }
func (f *fakeRuntime) HealthCheck(context.Context) (spi.HealthStatus, error) {
	return spi.HealthStatus{State: spi.HealthHealthy, CheckedAt: time.Now()}, nil
}
func (f *fakeRuntime) Pull(context.Context, spi.StackSpec) error    { return nil }
func (f *fakeRuntime) Up(context.Context, spi.StackSpec) error      { f.upCalls++; return nil }
func (f *fakeRuntime) Down(context.Context, string) error           { f.downCalls++; return nil }
func (f *fakeRuntime) Restart(context.Context, string) error        { return nil }
func (f *fakeRuntime) Status(context.Context, string) (spi.AppStatus, error) {
	return spi.AppStatus{State: "running"}, nil
}
func (f *fakeRuntime) Stats(context.Context, string) (spi.AppStats, error) { return spi.AppStats{}, nil }
func (f *fakeBackupProvider) String() string                               { return "fake" }
func (f *fakeRuntime) StreamLogs(context.Context, string, spi.LogOptions) (<-chan spi.LogLine, error) {
	ch := make(chan spi.LogLine)
	close(ch)
	return ch, nil
}
func (f *fakeRuntime) Exec(_ context.Context, _ string, _ string, cmd []string) ([]byte, error) {
	f.execCalls = append(f.execCalls, cmd)
	return nil, nil
}

func TestBackupManagerPreHooksScheduleAndRestore(t *testing.T) {
	ctx := context.Background()
	tmp := t.TempDir()

	st, _ := store.OpenJSON(filepath.Join(tmp, "state.json"))
	vault := secretstore.NewEncryptedFileStore(filepath.Join(tmp, "secrets.enc"))
	_ = vault.Unlock(ctx, "pass")
	cat, _ := catalog.NewBuiltinCatalog()
	rt := &fakeRuntime{}
	bp := &fakeBackupProvider{}
	bus := events.NewBus()

	appDir := filepath.Join(tmp, "apps", "vaultwarden")
	_ = os.MkdirAll(appDir, 0o755)
	_ = os.WriteFile(filepath.Join(appDir, "compose.yaml"), []byte("services:\n  web:\n    image: alpine\n"), 0o644)
	_ = st.SaveApp(ctx, store.AppRecord{
		ID:         "vaultwarden",
		CatalogID:  "vaultwarden",
		Name:       "Vaultwarden",
		Status:     "running",
		WorkingDir: appDir,
	})

	mgr := NewManager(platform.New(), st, vault, bp, rt, cat, bus)
	target, err := mgr.SaveTarget(ctx, SaveTargetRequest{
		Name:           "NAS Local",
		Kind:           "local-disk",
		Path:           filepath.Join(tmp, "repo"),
		IntervalHours:  24,
		Enabled:        true,
		ResticPassword: "secret",
	})
	if err != nil || !bp.initCalled {
		t.Fatalf("SaveTarget() = (%+v, %v)", target, err)
	}

	// Scheduled backup runs because LastRunAt is zero.
	if count := mgr.RunDueSchedules(ctx); count != 1 || !bp.snapCalled {
		t.Fatalf("RunDueSchedules() = %d, snapCalled=%v", count, bp.snapCalled)
	}

	snaps, err := mgr.ListSnapshots(ctx, "vaultwarden", target.ID)
	if err != nil || len(snaps) != 1 || snaps[0].ID != "snap_001" {
		t.Fatalf("ListSnapshots() = (%+v, %v)", snaps, err)
	}

	res, err := mgr.RestoreApp(ctx, RestoreRequest{
		AppID:      "vaultwarden",
		TargetID:   target.ID,
		SnapshotID: "snap_001",
	})
	if err != nil || !bp.restoreCalled || rt.downCalls != 1 || rt.upCalls != 1 || res["restarted"] != true {
		t.Fatalf("RestoreApp() = (%+v, %v), down=%d up=%d", res, err, rt.downCalls, rt.upCalls)
	}

	// Fresh machine restore to custom destination without existing app record.
	freshDest := filepath.Join(tmp, "fresh-machine", "immich")
	freshRes, err := mgr.RestoreApp(ctx, RestoreRequest{
		AppID:      "immich",
		TargetID:   target.ID,
		SnapshotID: "snap_001",
		DestPath:   freshDest,
	})
	if err != nil || freshRes["destPath"] != freshDest {
		t.Fatalf("fresh machine RestoreApp() = (%+v, %v)", freshRes, err)
	}
}
