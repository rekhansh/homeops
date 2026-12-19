package store

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
)

func TestJSONStorePersistenceAndAllRecords(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "state.json")

	s, err := OpenJSON(path)
	if err != nil {
		t.Fatalf("OpenJSON() error: %v", err)
	}
	if err := s.SaveNodeConfig(ctx, NodeConfig{
		Initialized: true,
		NodeName:    "desk-lab",
		DataRoot:    "/srv/homeops",
	}); err != nil {
		t.Fatalf("SaveNodeConfig() error: %v", err)
	}

	if err := s.UpsertProviderConfig(ctx, ProviderConfig{
		Category: "dns",
		ID:       "cloudflare",
		Enabled:  true,
		Settings: map[string]any{"baseDomain": "home.example.com"},
	}); err != nil {
		t.Fatalf("UpsertProviderConfig() error: %v", err)
	}

	if err := s.SaveAuthState(ctx, AuthState{
		AdminHashB64: "hash",
		AdminSaltB64: "salt",
		Devices:      []DeviceRecord{{ID: "dev1", Name: "phone", Scope: "operator"}},
	}); err != nil {
		t.Fatalf("SaveAuthState() error: %v", err)
	}

	_ = s.SaveApp(ctx, AppRecord{ID: "vaultwarden", Name: "Vaultwarden", Status: "running"})
	_ = s.SaveApp(ctx, AppRecord{ID: "filebrowser", Name: "File Browser", Status: "stopped"})
	if err := s.SaveWidget(ctx, WidgetSpec{
		ID:      "custom-stat",
		Title:   "Custom Stat",
		Type:    "stat_card",
		Span:    "1x1",
		Order:   1,
		Enabled: true,
		Source:  WidgetSourceSpec{Kind: "system_metric"},
	}); err != nil {
		t.Fatalf("SaveWidget() error: %v", err)
	}

	reopened, err := OpenJSON(path)
	if err != nil {
		t.Fatalf("OpenJSON(reopen) error: %v", err)
	}
	got, err := reopened.GetNodeConfig(ctx)
	if err != nil || !got.Initialized || got.NodeName != "desk-lab" {
		t.Fatalf("unexpected NodeConfig: (%+v, %v)", got, err)
	}

	providers, err := reopened.ListProviderConfigs(ctx)
	if err != nil || len(providers) != 1 || providers[0].ID != "cloudflare" {
		t.Fatalf("unexpected ProviderConfigs: (%+v, %v)", providers, err)
	}

	authState, err := reopened.GetAuthState(ctx)
	if err != nil || len(authState.Devices) != 1 || authState.Devices[0].Name != "phone" {
		t.Fatalf("unexpected AuthState: (%+v, %v)", authState, err)
	}

	apps, err := reopened.ListApps(ctx)
	if err != nil || len(apps) != 2 || apps[0].ID != "filebrowser" || apps[1].ID != "vaultwarden" {
		t.Fatalf("expected sorted apps list, got (%+v, %v)", apps, err)
	}

	if err := reopened.DeleteApp(ctx, "vaultwarden"); err != nil {
		t.Fatalf("DeleteApp() error: %v", err)
	}
	if err := reopened.DeleteApp(ctx, "vaultwarden"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound deleting missing app, got %v", err)
	}
	widgets, err := reopened.ListWidgets(ctx)
	if err != nil || len(widgets) != 1 || widgets[0].ID != "custom-stat" {
		t.Fatalf("expected persisted widgets, got (%+v, %v)", widgets, err)
	}
	if err := reopened.DeleteWidget(ctx, "custom-stat"); err != nil {
		t.Fatalf("DeleteWidget() error: %v", err)
	}
	if err := reopened.DeleteWidget(ctx, "custom-stat"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound deleting missing widget, got %v", err)
	}
}

func TestJSONStoreSystemAndAuditLogs(t *testing.T) {
	ctx := context.Background()
	st, err := OpenJSON(filepath.Join(t.TempDir(), "state.json"))
	if err != nil {
		t.Fatalf("OpenJSON() error: %v", err)
	}
	defer func() { _ = st.Close() }()

	_ = st.AppendLog(ctx, SystemLogEntry{
		Kind:    "system",
		Level:   "error",
		Source:  "orchestrator",
		AppID:   "ollama-webui",
		Message: "compose up failed",
		Detail:  "permission denied",
	})
	_ = st.AppendLog(ctx, SystemLogEntry{
		Kind:    "audit",
		Level:   "info",
		Source:  "api",
		Action:  "app.deploy",
		AppID:   "ollama-webui",
		Actor:   "admin",
		Message: "Deployed ollama-webui",
	})

	sysLogs, err := st.ListLogs(ctx, "system", "", "", 50)
	if err != nil || len(sysLogs) != 1 || sysLogs[0].AppID != "ollama-webui" {
		t.Fatalf("unexpected system logs: (%+v, %v)", sysLogs, err)
	}
	auditLogs, err := st.ListLogs(ctx, "audit", "", "", 50)
	if err != nil || len(auditLogs) != 1 || auditLogs[0].Action != "app.deploy" {
		t.Fatalf("unexpected audit logs: (%+v, %v)", auditLogs, err)
	}
	if err := st.ClearLogs(ctx, "system"); err != nil {
		t.Fatalf("ClearLogs(system) error: %v", err)
	}
	remaining, err := st.ListLogs(ctx, "", "", "", 50)
	if err != nil || len(remaining) != 1 || remaining[0].Kind != "audit" {
		t.Fatalf("expected only audit log remaining, got (%+v, %v)", remaining, err)
	}
}
