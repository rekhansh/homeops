package orchestrator

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/homeops-dev/homeops/internal/core/events"
	"github.com/homeops-dev/homeops/internal/core/reconciler"
	"github.com/homeops-dev/homeops/internal/platform"
	"github.com/homeops-dev/homeops/internal/providers/catalog"
	"github.com/homeops-dev/homeops/internal/providers/cert"
	"github.com/homeops-dev/homeops/internal/providers/ingress"
	secretstore "github.com/homeops-dev/homeops/internal/providers/secret_store"
	"github.com/homeops-dev/homeops/internal/providers/spi"
	"github.com/homeops-dev/homeops/internal/store"
)

type stubRuntime struct {
	pullErr   error
	upErr     error
	status    spi.AppStatus
	stats     spi.AppStats
	upCalls   int
	downCalls int
}

func (s *stubRuntime) Meta() spi.ProviderMeta {
	return spi.ProviderMeta{ID: "stub", Category: spi.CategoryRuntime, ConfigSchema: json.RawMessage(`{}`)}
}
func (s *stubRuntime) Configure(context.Context, map[string]any, spi.SecretReader) error { return nil }
func (s *stubRuntime) HealthCheck(context.Context) (spi.HealthStatus, error) {
	return spi.HealthStatus{State: spi.HealthHealthy, CheckedAt: time.Now()}, nil
}
func (s *stubRuntime) Pull(context.Context, spi.StackSpec) error { return s.pullErr }
func (s *stubRuntime) Up(context.Context, spi.StackSpec) error {
	s.upCalls++
	return s.upErr
}
func (s *stubRuntime) Down(context.Context, string) error {
	s.downCalls++
	return nil
}
func (s *stubRuntime) Restart(context.Context, string) error { return nil }
func (s *stubRuntime) Status(context.Context, string) (spi.AppStatus, error) {
	return s.status, nil
}
func (s *stubRuntime) Stats(context.Context, string) (spi.AppStats, error) {
	return s.stats, nil
}
func (s *stubRuntime) StreamLogs(context.Context, string, spi.LogOptions) (<-chan spi.LogLine, error) {
	ch := make(chan spi.LogLine)
	close(ch)
	return ch, nil
}
func (s *stubRuntime) Exec(context.Context, string, string, []string) ([]byte, error) {
	return nil, nil
}

func TestDeployPatchActionsRollbackAndDelete(t *testing.T) {
	ctx := context.Background()
	tmp := t.TempDir()

	st, err := store.OpenJSON(filepath.Join(tmp, "state.json"))
	if err != nil {
		t.Fatalf("OpenJSON() error: %v", err)
	}
	dataRoot := filepath.Join(tmp, "data")
	if err := st.SaveNodeConfig(ctx, store.NodeConfig{
		Initialized: true,
		NodeName:    "test-node",
		DataRoot:    dataRoot,
	}); err != nil {
		t.Fatalf("SaveNodeConfig() error: %v", err)
	}

	vault := secretstore.NewEncryptedFileStore(filepath.Join(tmp, "secrets.enc"))
	if err := vault.Unlock(ctx, "vault-pass"); err != nil {
		t.Fatalf("Unlock() error: %v", err)
	}
	cat, err := catalog.NewBuiltinCatalog()
	if err != nil {
		t.Fatalf("NewBuiltinCatalog() error: %v", err)
	}

	ing := ingress.NewCaddyProvider(filepath.Join(tmp, "ingress"), filepath.Join(tmp, "certs"))
	ca := cert.NewLocalCAProvider(filepath.Join(tmp, "certs"))
	rec := reconciler.New(nil, ing, ca, nil)

	rt := &stubRuntime{
		status: spi.AppStatus{AppID: "vaultwarden", State: "running"},
		stats:  spi.AppStats{AppID: "vaultwarden", CPUPercent: 1.5, MemoryMB: 42.0},
	}
	bus := events.NewBus()
	evCh, unsub := bus.Subscribe(32)
	defer unsub()

	mgr := NewManager(platform.New(), st, vault, cat, rt, bus)
	mgr.SetReconciler(rec)

	// 1. Deploy from catalog with subdomain -> reconciles TLS route.
	deployed, err := mgr.Deploy(ctx, DeployRequest{
		CatalogID:  "vaultwarden",
		Subdomain:  "vault",
		AccessMode: "lan_only",
	})
	if err != nil {
		t.Fatalf("Deploy() error: %v", err)
	}
	if deployed.Status != "running" || deployed.Env["ADMIN_TOKEN"] == "" || deployed.URL != "https://vault.home.arpa" {
		t.Fatalf("unexpected deployed record: %+v", deployed)
	}

	// Drain event.
	select {
	case ev := <-evCh:
		if ev.AppID != "vaultwarden" {
			t.Fatalf("unexpected event appId: %+v", ev)
		}
	default:
		t.Fatalf("expected deploy progress event")
	}

	// 2. GetDetail combines Record + Live + Stats.
	detail, err := mgr.GetDetail(ctx, "vaultwarden")
	if err != nil || detail.Stats.MemoryMB != 42.0 {
		t.Fatalf("unexpected GetDetail: (%+v, %v)", detail, err)
	}

	// 3. PatchApp changes subdomain & env.
	newSub := "pw"
	patched, err := mgr.PatchApp(ctx, "vaultwarden", PatchRequest{
		Subdomain: &newSub,
		Env:       map[string]string{"SIGNUPS_ALLOWED": "true"},
	})
	if err != nil || patched.URL != "https://pw.home.arpa" {
		t.Fatalf("PatchApp() = (%+v, %v)", patched, err)
	}

	// 4. Stop, start, restart, unsupported action.
	if stopped, err := mgr.Action(ctx, "vaultwarden", "stop"); err != nil || stopped.Status != "stopped" {
		t.Fatalf("Action(stop) = (%+v, %v)", stopped, err)
	}
	if started, err := mgr.Action(ctx, "vaultwarden", "start"); err != nil || started.Status != "running" {
		t.Fatalf("Action(start) = (%+v, %v)", started, err)
	}
	if _, err := mgr.Action(ctx, "vaultwarden", "restart"); err != nil {
		t.Fatalf("Action(restart) error: %v", err)
	}
	if _, err := mgr.Action(ctx, "vaultwarden", "invalid_action"); err == nil {
		t.Fatalf("expected error on unsupported action")
	}

	// 5. Update failure triggers rollback, and explicit rollback succeeds afterwards.
	rt.upErr = errors.New("bad new image")
	if _, err := mgr.Action(ctx, "vaultwarden", "update"); err == nil {
		t.Fatalf("expected update error")
	}
	rt.upErr = nil
	if rolled, err := mgr.Action(ctx, "vaultwarden", "rollback"); err != nil || rolled.Status != "running" {
		t.Fatalf("Action(rollback) = (%+v, %v)", rolled, err)
	}

	// 6. Custom Compose YAML deploy + Delete(purgeData=false) preserves dir vs purgeData=true removes it.
	customRec, err := mgr.Deploy(ctx, DeployRequest{
		AppID:       "my-nginx",
		ComposeYAML: "services:\n  web:\n    image: nginx:alpine\n",
	})
	if err != nil || customRec.ID != "my-nginx" {
		t.Fatalf("Deploy(custom compose) = (%+v, %v)", customRec, err)
	}
	if err := mgr.Delete(ctx, "my-nginx", false); err != nil {
		t.Fatalf("Delete(purge=false) error: %v", err)
	}
	if _, err := os.Stat(customRec.WorkingDir); err != nil {
		t.Fatalf("expected workingDir preserved when purgeData=false")
	}

	if err := mgr.Delete(ctx, "vaultwarden", true); err != nil {
		t.Fatalf("Delete(purge=true) error: %v", err)
	}
	if _, err := os.Stat(deployed.WorkingDir); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expected workingDir deleted when purgeData=true")
	}
	routes, _ := ing.ListRoutes(ctx)
	if len(routes) != 0 {
		t.Fatalf("expected ingress routes cleaned up, got %+v", routes)
	}

	// 7. Pull failure marks app failed.
	rt.pullErr = errors.New("registry timeout")
	if failRec, err := mgr.Deploy(ctx, DeployRequest{CatalogID: "uptime-kuma"}); err == nil || failRec.Status != "failed" {
		t.Fatalf("expected failed record on Pull error, got (%+v, %v)", failRec, err)
	}
}

func TestListAppsSyncsCrashedContainerStatus(t *testing.T) {
	ctx := context.Background()
	tmp := t.TempDir()
	st, err := store.OpenJSON(filepath.Join(tmp, "state.json"))
	if err != nil {
		t.Fatalf("OpenJSON() error: %v", err)
	}
	_ = st.SaveApp(ctx, store.AppRecord{
		ID:     "filebrowser",
		Name:   "File Browser",
		Status: "running",
	})
	_ = st.SaveApp(ctx, store.AppRecord{
		ID:     "uptime-kuma",
		Name:   "Uptime Kuma",
		Status: "stopped",
	})
	rt := &stubRuntime{
		status: spi.AppStatus{
			AppID: "filebrowser",
			State: "error",
			Containers: []spi.ContainerInfo{
				{Name: "homeops-filebrowser-filebrowser-1", State: "error"},
			},
		},
	}
	mgr := NewManager(platform.New(), st, nil, nil, rt, nil)
	apps, err := mgr.ListApps(ctx)
	if err != nil || len(apps) != 2 {
		t.Fatalf("unexpected ListApps result: (%+v, %v)", apps, err)
	}
	var fb, kuma store.AppRecord
	for _, a := range apps {
		switch a.ID {
		case "filebrowser":
			fb = a
		case "uptime-kuma":
			kuma = a
		}
	}
	if fb.Status != "error" || fb.LastError == "" {
		t.Fatalf("expected filebrowser synced to error with LastError, got %+v", fb)
	}
	if kuma.Status != "error" || kuma.LastError == "" {
		t.Fatalf("expected stale stopped app synced to live runtime status, got %+v", kuma)
	}
}

func TestPatchAppComposeYAMLAndResetToCatalog(t *testing.T) {
	ctx := context.Background()
	tmp := t.TempDir()
	st, err := store.OpenJSON(filepath.Join(tmp, "state.json"))
	if err != nil {
		t.Fatalf("OpenJSON() error: %v", err)
	}
	_ = st.SaveNodeConfig(ctx, store.NodeConfig{
		Initialized: true,
		NodeName:    "test-node",
		DataRoot:    filepath.Join(tmp, "data"),
	})
	vault := secretstore.NewEncryptedFileStore(filepath.Join(tmp, "secrets.enc"))
	_ = vault.Unlock(ctx, "pass")
	cat, err := catalog.NewBuiltinCatalog()
	if err != nil {
		t.Fatalf("NewBuiltinCatalog() error: %v", err)
	}
	rt := &stubRuntime{status: spi.AppStatus{AppID: "uptime-kuma", State: "running"}}
	mgr := NewManager(platform.New(), st, vault, cat, rt, nil)

	deployed, err := mgr.Deploy(ctx, DeployRequest{CatalogID: "uptime-kuma"})
	if err != nil {
		t.Fatalf("Deploy() error: %v", err)
	}

	customYAML := "services:\n  uptime-kuma:\n    image: louislam/uptime-kuma:2.0.0\n    ports:\n      - \"3001:3001\"\n"
	patched, err := mgr.PatchApp(ctx, "uptime-kuma", PatchRequest{ComposeYAML: &customYAML})
	if err != nil {
		t.Fatalf("PatchApp(composeYaml) error: %v", err)
	}
	if !patched.CustomCompose || patched.PreviousCompose != deployed.ComposeYML || patched.ComposeYML != customYAML {
		t.Fatalf("expected custom compose & previous backup, got %+v", patched)
	}

	// Failed Up on invalid compose apply rolls back to customYAML and preserves CustomCompose.
	badYAML := "services:\n  uptime-kuma:\n    image: louislam/uptime-kuma:broken\n"
	rt.upErr = errors.New("bad image")
	if _, err := mgr.PatchApp(ctx, "uptime-kuma", PatchRequest{ComposeYAML: &badYAML}); err == nil {
		t.Fatalf("expected error on failed compose apply")
	}
	rt.upErr = nil
	afterFail, _ := st.GetApp(ctx, "uptime-kuma")
	if afterFail.ComposeYML != customYAML || !afterFail.CustomCompose {
		t.Fatalf("expected rollback to customYAML on failure, got %+v", afterFail)
	}

	// ResetCompose restores embedded catalog template.
	resetRec, err := mgr.PatchApp(ctx, "uptime-kuma", PatchRequest{ResetCompose: true})
	if err != nil {
		t.Fatalf("PatchApp(resetCompose) error: %v", err)
	}
	if resetRec.CustomCompose || resetRec.ComposeYML != deployed.ComposeYML {
		t.Fatalf("expected ResetCompose to restore catalog template, got %+v", resetRec)
	}
}

func TestClearErrorAndLiveRunningHealsStaleError(t *testing.T) {
	ctx := context.Background()
	tmp := t.TempDir()
	st, err := store.OpenJSON(filepath.Join(tmp, "state.json"))
	if err != nil {
		t.Fatalf("OpenJSON() error: %v", err)
	}
	_ = st.SaveApp(ctx, store.AppRecord{
		ID:        "uptime-kuma",
		Name:      "Uptime Kuma",
		Status:    "running",
		LastError: "stale error banner",
	})
	rt := &stubRuntime{status: spi.AppStatus{AppID: "uptime-kuma", State: "running"}}
	mgr := NewManager(platform.New(), st, nil, nil, rt, nil)

	// ListApps clears LastError when live container is running, even if Status was already running.
	apps, err := mgr.ListApps(ctx)
	if err != nil || len(apps) != 1 || apps[0].Status != "running" || apps[0].LastError != "" {
		t.Fatalf("expected stale LastError cleared on running status, got (%+v, %v)", apps, err)
	}

	// Action(clear_error) clears LastError explicitly.
	_ = st.SaveApp(ctx, store.AppRecord{
		ID:        "uptime-kuma",
		Name:      "Uptime Kuma",
		Status:    "failed",
		LastError: "waiting for user action",
	})
	cleared, err := mgr.Action(ctx, "uptime-kuma", "clear_error")
	if err != nil || cleared.Status != "running" || cleared.LastError != "" {
		t.Fatalf("expected clear_error action to restore running and clear LastError, got (%+v, %v)", cleared, err)
	}
}

func TestHostPortDeployPatchActionsAndDelete(t *testing.T) {
	ctx := context.Background()
	tmp := t.TempDir()

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("net.Listen() error: %v", err)
	}
	defer ln.Close()
	port := ln.Addr().(*net.TCPAddr).Port

	st, err := store.OpenJSON(filepath.Join(tmp, "state.json"))
	if err != nil {
		t.Fatalf("OpenJSON() error: %v", err)
	}
	_ = st.SaveNodeConfig(ctx, store.NodeConfig{
		Initialized: true,
		NodeName:    "test-node",
		DataRoot:    filepath.Join(tmp, "data"),
	})

	ing := ingress.NewCaddyProvider(filepath.Join(tmp, "ingress"), filepath.Join(tmp, "certs"))
	crt := cert.NewLocalCAProvider(filepath.Join(tmp, "ca"))
	rec := reconciler.New(nil, ing, crt, nil)
	rt := &stubRuntime{}
	mgr := NewManager(platform.New(), st, nil, nil, rt, events.NewBus())
	mgr.SetReconciler(rec)

	deployed, err := mgr.Deploy(ctx, DeployRequest{
		SourceType: SourceTypeHostPort,
		Name:       "My Vite App",
		HostPort:   port,
		AccessMode: string(spi.AccessLANOnly),
	})
	if err != nil {
		t.Fatalf("Deploy(host_port) error: %v", err)
	}
	if deployed.ID != "my-vite-app" || deployed.SourceType != SourceTypeHostPort || deployed.HostPort != port {
		t.Fatalf("unexpected deployed host_port record: %+v", deployed)
	}
	if deployed.URL == "" || rt.upCalls != 0 {
		t.Fatalf("expected reconciled URL and 0 runtime Up calls, got url=%q upCalls=%d", deployed.URL, rt.upCalls)
	}

	detail, err := mgr.GetDetail(ctx, deployed.ID)
	if err != nil {
		t.Fatalf("GetDetail() error: %v", err)
	}
	if detail.Live.State != "running" || len(detail.Live.Containers) != 1 || detail.Live.Containers[0].Health != "listening" {
		t.Fatalf("expected live listening state, got %+v", detail.Live)
	}

	newPort := port + 1
	newSub := "vite-dev"
	patched, err := mgr.PatchApp(ctx, deployed.ID, PatchRequest{
		HostPort:  &newPort,
		Subdomain: &newSub,
	})
	if err != nil {
		t.Fatalf("PatchApp() error: %v", err)
	}
	if patched.HostPort != newPort || patched.Subdomain != newSub || rt.upCalls != 0 {
		t.Fatalf("unexpected patched record: %+v (upCalls=%d)", patched, rt.upCalls)
	}

	stopped, err := mgr.Action(ctx, deployed.ID, "stop")
	if err != nil || stopped.Status != "stopped" {
		t.Fatalf("Action(stop) failed: %+v, %v", stopped, err)
	}
	started, err := mgr.Action(ctx, deployed.ID, "start")
	if err != nil || started.Status != "running" {
		t.Fatalf("Action(start) failed: %+v, %v", started, err)
	}
	if _, err := mgr.Action(ctx, deployed.ID, "update"); err == nil {
		t.Fatalf("expected Action(update) to fail for host_port app")
	}

	if err := mgr.Delete(ctx, deployed.ID, true); err != nil {
		t.Fatalf("Delete() error: %v", err)
	}
	if rt.downCalls != 0 {
		t.Fatalf("expected 0 runtime Down calls for host_port app, got %d", rt.downCalls)
	}
}
