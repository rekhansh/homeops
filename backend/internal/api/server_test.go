package api

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/homeops-dev/homeops/internal/core/events"
	"github.com/homeops-dev/homeops/internal/core/orchestrator"
	"github.com/homeops-dev/homeops/internal/core/reconciler"
	"github.com/homeops-dev/homeops/internal/platform"
	"github.com/homeops-dev/homeops/internal/providers/auth"
	"github.com/homeops-dev/homeops/internal/providers/catalog"
	"github.com/homeops-dev/homeops/internal/providers/cert"
	"github.com/homeops-dev/homeops/internal/providers/dns"
	"github.com/homeops-dev/homeops/internal/providers/ingress"
	"github.com/homeops-dev/homeops/internal/providers/registry"
	secretstore "github.com/homeops-dev/homeops/internal/providers/secret_store"
	"github.com/homeops-dev/homeops/internal/providers/spi"
	"github.com/homeops-dev/homeops/internal/store"
)

type fakeRuntime struct{}

func (fakeRuntime) Meta() spi.ProviderMeta {
	return spi.ProviderMeta{ID: "fake", Category: spi.CategoryRuntime, ConfigSchema: json.RawMessage(`{}`)}
}
func (fakeRuntime) Configure(context.Context, map[string]any, spi.SecretReader) error { return nil }
func (fakeRuntime) HealthCheck(context.Context) (spi.HealthStatus, error) {
	return spi.HealthStatus{State: spi.HealthHealthy, CheckedAt: time.Now()}, nil
}
func (fakeRuntime) Pull(context.Context, spi.StackSpec) error { return nil }
func (fakeRuntime) Up(context.Context, spi.StackSpec) error   { return nil }
func (fakeRuntime) Down(context.Context, string) error        { return nil }
func (fakeRuntime) Restart(context.Context, string) error     { return nil }
func (fakeRuntime) Status(context.Context, string) (spi.AppStatus, error) {
	return spi.AppStatus{State: "running"}, nil
}
func (fakeRuntime) Stats(context.Context, string) (spi.AppStats, error) {
	return spi.AppStats{CPUPercent: 2.0, MemoryMB: 64.0}, nil
}
func (fakeRuntime) StreamLogs(context.Context, string, spi.LogOptions) (<-chan spi.LogLine, error) {
	ch := make(chan spi.LogLine, 1)
	ch <- spi.LogLine{Service: "web", Line: "server listening", Timestamp: time.Now()}
	close(ch)
	return ch, nil
}
func (fakeRuntime) Exec(context.Context, string, string, []string) ([]byte, error) {
	return nil, nil
}

type stubRemote struct{}

func (stubRemote) Meta() spi.ProviderMeta {
	return spi.ProviderMeta{ID: "tailscale", Category: spi.CategoryRemoteAccess, ConfigSchema: json.RawMessage(`{}`)}
}
func (stubRemote) Configure(context.Context, map[string]any, spi.SecretReader) error { return nil }
func (stubRemote) HealthCheck(context.Context) (spi.HealthStatus, error) {
	return spi.HealthStatus{State: spi.HealthHealthy, CheckedAt: time.Now()}, nil
}
func (stubRemote) Connect(context.Context) error                                    { return nil }
func (stubRemote) Disconnect(context.Context) error                                 { return nil }
func (stubRemote) AuthURL(context.Context) (string, error)                          { return "", nil }
func (stubRemote) ExposeService(context.Context, string, int, spi.AccessMode) error { return nil }
func (stubRemote) NodeIdentity(context.Context) (spi.NodeIdentity, error) {
	return spi.NodeIdentity{NodeID: "n1", Hostname: "lab.ts.net", IP: "100.64.0.10", Online: true}, nil
}
func (stubRemote) ListPeers(context.Context) ([]spi.PeerInfo, error) {
	return []spi.PeerInfo{{ID: "p1", Hostname: "phone.ts.net", OS: "android", Online: true}}, nil
}

type unavailableRemote struct {
	stubRemote
}

type loginRequiredRemote struct {
	stubRemote
}

func (loginRequiredRemote) Connect(context.Context) error {
	return errors.New("tailscale sign-in required")
}
func (loginRequiredRemote) NodeIdentity(context.Context) (spi.NodeIdentity, error) {
	return spi.NodeIdentity{Online: false}, nil
}
func (loginRequiredRemote) AuthURL(context.Context) (string, error) {
	return "https://login.tailscale.com/a/example", nil
}

func (unavailableRemote) Connect(context.Context) error {
	return errors.New("tailscale service is not running")
}
func (unavailableRemote) NodeIdentity(context.Context) (spi.NodeIdentity, error) {
	return spi.NodeIdentity{}, errors.New("cannot connect to local tailscaled")
}

type offlineRemote struct {
	stubRemote
}

func (offlineRemote) NodeIdentity(context.Context) (spi.NodeIdentity, error) {
	return spi.NodeIdentity{Online: false}, nil
}

type startableRemote struct {
	stubRemote
	started bool
	err     error
}

func (r *startableRemote) StartService(context.Context) error {
	r.started = true
	return r.err
}

type lifecycleRemote struct {
	stubRemote
	disconnected bool
	loggedOut    bool
}

func (r *lifecycleRemote) Disconnect(context.Context) error {
	r.disconnected = true
	return nil
}

func (r *lifecycleRemote) Logout(context.Context) error {
	r.loggedOut = true
	return nil
}

type stubDNS struct{}

func (stubDNS) Meta() spi.ProviderMeta {
	return spi.ProviderMeta{ID: "cloudflare", Category: spi.CategoryDNS, ConfigSchema: json.RawMessage(`{}`)}
}
func (stubDNS) Configure(context.Context, map[string]any, spi.SecretReader) error { return nil }
func (stubDNS) HealthCheck(context.Context) (spi.HealthStatus, error) {
	return spi.HealthStatus{State: spi.HealthHealthy, CheckedAt: time.Now()}, nil
}
func (stubDNS) PresentTXT(context.Context, string, string) error          { return nil }
func (stubDNS) CleanTXT(context.Context, string, string) error            { return nil }
func (stubDNS) UpsertRecord(context.Context, string, spi.DNSRecord) error { return nil }
func (stubDNS) DeleteRecord(context.Context, string, string) error        { return nil }
func (stubDNS) ListZones(context.Context) ([]spi.DNSZone, error) {
	return []spi.DNSZone{{ID: "z1", Name: "home.example.com"}}, nil
}

type stubBackup struct{}

func (stubBackup) Meta() spi.ProviderMeta {
	return spi.ProviderMeta{ID: "restic", Category: spi.CategoryBackup, ConfigSchema: json.RawMessage(`{}`)}
}
func (stubBackup) Configure(context.Context, map[string]any, spi.SecretReader) error { return nil }
func (stubBackup) HealthCheck(context.Context) (spi.HealthStatus, error) {
	return spi.HealthStatus{State: spi.HealthHealthy, CheckedAt: time.Now()}, nil
}
func (stubBackup) InitRepo(context.Context, map[string]any) error { return nil }
func (stubBackup) Snapshot(_ context.Context, appID string, _ []string) (spi.SnapshotInfo, error) {
	return spi.SnapshotInfo{ID: "snap_test_1", AppID: appID, CreatedAt: time.Now().UTC(), SizeBytes: 1024}, nil
}
func (stubBackup) ListSnapshots(_ context.Context, appID string) ([]spi.SnapshotInfo, error) {
	return []spi.SnapshotInfo{{ID: "snap_test_1", AppID: appID, CreatedAt: time.Now().UTC(), SizeBytes: 1024}}, nil
}
func (stubBackup) Restore(context.Context, string, string) error { return nil }

type stubNotifier struct{}

func (stubNotifier) Meta() spi.ProviderMeta {
	return spi.ProviderMeta{ID: "ntfy", Category: spi.CategoryNotifier, ConfigSchema: json.RawMessage(`{}`)}
}
func (stubNotifier) Configure(context.Context, map[string]any, spi.SecretReader) error { return nil }
func (stubNotifier) HealthCheck(context.Context) (spi.HealthStatus, error) {
	return spi.HealthStatus{State: spi.HealthHealthy, CheckedAt: time.Now()}, nil
}
func (stubNotifier) Send(context.Context, spi.Notification) error { return nil }

func newTestServer(t *testing.T) (*Server, *events.Bus) {
	t.Helper()
	tmp := t.TempDir()
	st, err := store.OpenJSON(filepath.Join(tmp, "state.json"))
	if err != nil {
		t.Fatalf("OpenJSON() error: %v", err)
	}
	vault := secretstore.NewEncryptedFileStore(filepath.Join(tmp, "secrets.enc"))
	authProv := auth.NewLocalTokenProvider(st, vault)
	catProv, err := catalog.NewBuiltinCatalog()
	if err != nil {
		t.Fatalf("NewBuiltinCatalog() error: %v", err)
	}
	rt := fakeRuntime{}
	bus := events.NewBus()
	plat := platform.New()
	ing := ingress.NewCaddyProvider(filepath.Join(tmp, "ingress"), filepath.Join(tmp, "certs"))
	ca := cert.NewLocalCAProvider(filepath.Join(tmp, "certs"))
	remote := stubRemote{}
	dnsStub := stubDNS{}
	rec := reconciler.New(remote, ing, ca, dnsStub)

	reg := registry.New()
	_ = reg.Register(func() spi.Provider { return vault })
	_ = reg.Register(func() spi.Provider { return authProv })
	_ = reg.Register(func() spi.Provider { return catProv })
	_ = reg.Register(func() spi.Provider { return rt })
	_ = reg.Register(func() spi.Provider { return ing })
	_ = reg.Register(func() spi.Provider { return ca })
	_ = reg.Register(func() spi.Provider { return dns.NewCloudflareProvider() })
	_ = reg.Register(func() spi.Provider { return stubBackup{} })
	_ = reg.Register(func() spi.Provider { return stubNotifier{} })

	mgr := orchestrator.NewManager(plat, st, vault, catProv, rt, bus)
	mgr.SetReconciler(rec)
	return NewServer(ServerDeps{
		Platform:     plat,
		Store:        st,
		Secrets:      vault,
		Registry:     reg,
		Auth:         authProv,
		Catalog:      catProv,
		Runtime:      rt,
		RemoteAccess: remote,
		Ingress:      ing,
		Cert:         ca,
		DNS:          dnsStub,
		Backup:       stubBackup{},
		Reconciler:   rec,
		Orchestrator: mgr,
		Bus:          bus,
	}), bus
}

func TestHealthProvidersAndEmbeddedUI(t *testing.T) {
	srv, _ := newTestServer(t)

	for _, path := range []string{"/api/v1/health", "/api/v1/nodes/preflight", "/api/v1/providers", "/"} {
		rec := httptest.NewRecorder()
		srv.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s status = %d, want 200", path, rec.Code)
		}
	}
}

func TestEndToEndUserFlowsAndMobilePairing(t *testing.T) {
	srv, _ := newTestServer(t)

	// Flow 1: Onboarding init (and 409 on duplicate init).
	initBody, _ := json.Marshal(nodeInitRequest{
		NodeName:   "test-node",
		DataRoot:   t.TempDir(),
		Passphrase: "test-passphrase",
	})
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v1/nodes/init", bytes.NewReader(initBody)))
	if rec.Code != http.StatusOK {
		t.Fatalf("POST /nodes/init status = %d, body = %s", rec.Code, rec.Body.String())
	}
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v1/nodes/init", bytes.NewReader(initBody)))
	if rec.Code != http.StatusConflict {
		t.Fatalf("expected 409 on duplicate /nodes/init, got %d", rec.Code)
	}

	// Protected routes reject unauthenticated calls.
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/nodes/status", nil))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 before login, got %d", rec.Code)
	}

	// Login to get admin JWT.
	loginBody, _ := json.Marshal(loginRequest{Password: "test-passphrase"})
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewReader(loginBody)))
	if rec.Code != http.StatusOK {
		t.Fatalf("POST /auth/login status = %d", rec.Code)
	}
	var loginResp map[string]string
	_ = json.Unmarshal(rec.Body.Bytes(), &loginResp)
	token := loginResp["token"]

	authReq := func(method, path string, body any) *httptest.ResponseRecorder {
		var rBody io.Reader
		if body != nil {
			b, _ := json.Marshal(body)
			rBody = bytes.NewReader(b)
		}
		req := httptest.NewRequest(method, path, rBody)
		req.Header.Set("Authorization", "Bearer "+token)
		rr := httptest.NewRecorder()
		srv.ServeHTTP(rr, req)
		return rr
	}

	// Flow 2: Network peers, DNS zones, Trust Root PEM, Host metrics, Catalog, Compose import.
	if rr := authReq(http.MethodGet, "/api/v1/network/peers", nil); rr.Code != http.StatusOK {
		t.Fatalf("GET /network/peers = %d", rr.Code)
	}
	if rr := authReq(http.MethodGet, "/api/v1/network/remote-access-status", nil); rr.Code != http.StatusOK || !strings.Contains(rr.Body.String(), `"overlayIp"`) {
		t.Fatalf("GET /network/remote-access-status = %d %s", rr.Code, rr.Body.String())
	}
	if rr := authReq(http.MethodGet, "/api/v1/dns/zones", nil); rr.Code != http.StatusOK {
		t.Fatalf("GET /dns/zones = %d", rr.Code)
	}
	if rr := authReq(http.MethodGet, "/api/v1/certs/trust-root", nil); rr.Code != http.StatusOK || !strings.Contains(rr.Body.String(), "BEGIN CERTIFICATE") {
		t.Fatalf("GET /certs/trust-root = %d", rr.Code)
	}
	if rr := authReq(http.MethodGet, "/api/v1/host/metrics", nil); rr.Code != http.StatusOK {
		t.Fatalf("GET /host/metrics = %d", rr.Code)
	}
	if rr := authReq(http.MethodGet, "/api/v1/widgets", nil); rr.Code != http.StatusOK || !strings.Contains(rr.Body.String(), "host-resources") {
		t.Fatalf("GET /widgets = (%d, %s)", rr.Code, rr.Body.String())
	}
	if rr := authReq(http.MethodPut, "/api/v1/widgets/custom-kpi", map[string]any{
		"title":   "Custom KPI",
		"type":    "stat_card",
		"span":    "1x1",
		"order":   9,
		"enabled": true,
		"source":  map[string]any{"kind": "system_metric"},
		"fields":  []map[string]any{{"label": "Goroutines", "metric": "goroutines", "format": "number"}},
	}); rr.Code != http.StatusOK || !strings.Contains(rr.Body.String(), "custom-kpi") {
		t.Fatalf("PUT /widgets/custom-kpi = (%d, %s)", rr.Code, rr.Body.String())
	}
	if rr := authReq(http.MethodGet, "/api/v1/widgets/data", nil); rr.Code != http.StatusOK || !strings.Contains(rr.Body.String(), "custom-kpi") || !strings.Contains(rr.Body.String(), "host-resources") {
		t.Fatalf("GET /widgets/data = (%d, %s)", rr.Code, rr.Body.String())
	}
	if rr := authReq(http.MethodDelete, "/api/v1/widgets/custom-kpi", nil); rr.Code != http.StatusOK {
		t.Fatalf("DELETE /widgets/custom-kpi = (%d, %s)", rr.Code, rr.Body.String())
	}
	if rr := authReq(http.MethodPost, "/api/v1/auth/refresh", nil); rr.Code != http.StatusOK || !strings.Contains(rr.Body.String(), `"token"`) {
		t.Fatalf("POST /auth/refresh = %d %s", rr.Code, rr.Body.String())
	}
	if rr := authReq(http.MethodGet, "/api/v1/catalog/apps", nil); rr.Code != http.StatusOK {
		t.Fatalf("GET /catalog/apps = %d", rr.Code)
	}
	if rr := authReq(http.MethodPost, "/api/v1/catalog/import-compose", importComposeRequest{
		AppID:       "nginx",
		ComposeYAML: "services:\n  web:\n    image: nginx:alpine\n",
	}); rr.Code != http.StatusOK {
		t.Fatalf("POST /catalog/import-compose = %d", rr.Code)
	}

	// Flow 3 & 4: Deploy, Get Detail, Patch, Actions, Delete, 404.
	if rr := authReq(http.MethodPost, "/api/v1/apps", orchestrator.DeployRequest{
		CatalogID:  "vaultwarden",
		Subdomain:  "vault",
		AccessMode: "lan_only",
	}); rr.Code != http.StatusCreated {
		t.Fatalf("POST /apps = %d: %s", rr.Code, rr.Body.String())
	}
	if rr := authReq(http.MethodGet, "/api/v1/apps/vaultwarden", nil); rr.Code != http.StatusOK {
		t.Fatalf("GET /apps/vaultwarden = %d", rr.Code)
	}
	newSub := "pw"
	if rr := authReq(http.MethodPatch, "/api/v1/apps/vaultwarden", orchestrator.PatchRequest{Subdomain: &newSub}); rr.Code != http.StatusOK {
		t.Fatalf("PATCH /apps/vaultwarden = %d: %s", rr.Code, rr.Body.String())
	}
	if rr := authReq(http.MethodPost, "/api/v1/apps/vaultwarden/actions", appActionRequest{Action: "restart"}); rr.Code != http.StatusOK {
		t.Fatalf("POST /apps/vaultwarden/actions = %d", rr.Code)
	}

	// Phase 5: Backups lifecycle & Alerts test endpoint.
	if rr := authReq(http.MethodPost, "/api/v1/backups/targets", map[string]any{
		"id":            "nas-local",
		"name":          "NAS Local",
		"kind":          "local-disk",
		"path":          filepath.Join(t.TempDir(), "restic-repo"),
		"intervalHours": 24,
		"enabled":       true,
	}); rr.Code != http.StatusOK || !strings.Contains(rr.Body.String(), "nas-local") {
		t.Fatalf("POST /backups/targets = (%d, %s)", rr.Code, rr.Body.String())
	}
	if rr := authReq(http.MethodGet, "/api/v1/backups/targets", nil); rr.Code != http.StatusOK || !strings.Contains(rr.Body.String(), "nas-local") {
		t.Fatalf("GET /backups/targets = (%d, %s)", rr.Code, rr.Body.String())
	}
	if rr := authReq(http.MethodPost, "/api/v1/backups/apps/vaultwarden/snapshot", map[string]any{"targetId": "nas-local"}); rr.Code != http.StatusOK || !strings.Contains(rr.Body.String(), "snap_test_1") {
		t.Fatalf("POST /backups/apps/vaultwarden/snapshot = (%d, %s)", rr.Code, rr.Body.String())
	}
	if rr := authReq(http.MethodGet, "/api/v1/backups/apps/vaultwarden/snapshots", nil); rr.Code != http.StatusOK || !strings.Contains(rr.Body.String(), "snap_test_1") {
		t.Fatalf("GET /backups/apps/vaultwarden/snapshots = (%d, %s)", rr.Code, rr.Body.String())
	}
	if rr := authReq(http.MethodPost, "/api/v1/backups/restore", map[string]any{
		"appId":      "vaultwarden",
		"targetId":   "nas-local",
		"snapshotId": "snap_test_1",
	}); rr.Code != http.StatusOK || !strings.Contains(rr.Body.String(), `"restored":true`) {
		t.Fatalf("POST /backups/restore = (%d, %s)", rr.Code, rr.Body.String())
	}
	if rr := authReq(http.MethodDelete, "/api/v1/backups/targets/nas-local", nil); rr.Code != http.StatusOK {
		t.Fatalf("DELETE /backups/targets/nas-local = (%d, %s)", rr.Code, rr.Body.String())
	}
	if rr := authReq(http.MethodPut, "/api/v1/providers/notifier/ntfy", configureProviderRequest{
		Enabled:  true,
		Settings: map[string]any{"topic": "homelab"},
	}); rr.Code != http.StatusOK {
		t.Fatalf("PUT /providers/notifier/ntfy = (%d, %s)", rr.Code, rr.Body.String())
	}
	if rr := authReq(http.MethodPost, "/api/v1/alerts/test", map[string]any{"title": "Smoke Test"}); rr.Code != http.StatusOK || !strings.Contains(rr.Body.String(), `"sent":true`) {
		t.Fatalf("POST /alerts/test = (%d, %s)", rr.Code, rr.Body.String())
	}

	// Phase 6: AI diagnostics assistant (read-only + confirmation gate) and Tier 3 plugins.
	if rr := authReq(http.MethodPost, "/api/v1/ai/chat", map[string]any{
		"appId":    "vaultwarden",
		"messages": []map[string]string{{"role": "user", "content": "Inspect vaultwarden"}},
	}); rr.Code != http.StatusOK || !strings.Contains(rr.Body.String(), "inspect_app") {
		t.Fatalf("POST /ai/chat = (%d, %s)", rr.Code, rr.Body.String())
	}
	if rr := authReq(http.MethodPost, "/api/v1/ai/execute", map[string]any{
		"appId":     "vaultwarden",
		"action":    "restart",
		"confirmed": false,
	}); rr.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for unconfirmed /ai/execute, got %d", rr.Code)
	}
	if rr := authReq(http.MethodPost, "/api/v1/ai/execute", map[string]any{
		"appId":     "vaultwarden",
		"action":    "restart",
		"confirmed": true,
	}); rr.Code != http.StatusOK {
		t.Fatalf("POST /ai/execute(confirmed) = (%d, %s)", rr.Code, rr.Body.String())
	}

	if rr := authReq(http.MethodPost, "/api/v1/plugins", map[string]any{
		"name":    "Test Webhook",
		"kind":    "webhook",
		"url":     "https://hooks.lab.internal/events",
		"events":  []string{"deploy.progress"},
		"enabled": true,
	}); rr.Code != http.StatusOK || !strings.Contains(rr.Body.String(), "test-webhook") {
		t.Fatalf("POST /plugins = (%d, %s)", rr.Code, rr.Body.String())
	}
	if rr := authReq(http.MethodGet, "/api/v1/plugins", nil); rr.Code != http.StatusOK || !strings.Contains(rr.Body.String(), "test-webhook") {
		t.Fatalf("GET /plugins = (%d, %s)", rr.Code, rr.Body.String())
	}
	if rr := authReq(http.MethodDelete, "/api/v1/plugins/test-webhook", nil); rr.Code != http.StatusOK {
		t.Fatalf("DELETE /plugins/test-webhook = (%d, %s)", rr.Code, rr.Body.String())
	}
	if rr := authReq(http.MethodGet, "/api/v1/catalog/sources", nil); rr.Code != http.StatusOK {
		t.Fatalf("GET /catalog/sources = (%d, %s)", rr.Code, rr.Body.String())
	}

	// Flow 5: Mobile QR pairing exchange -> paired device token accesses /api/v1/apps -> list & revoke device.
	pairCreate := authReq(http.MethodPost, "/api/v1/auth/pairing-tokens", pairingCreateRequest{
		Scope:      "operator",
		TTLSeconds: 60,
		BaseURL:    "http://100.64.0.10:8080",
	})
	if pairCreate.Code != http.StatusOK {
		t.Fatalf("POST /auth/pairing-tokens = %d", pairCreate.Code)
	}
	var pairPayload map[string]any
	_ = json.Unmarshal(pairCreate.Body.Bytes(), &pairPayload)
	if qr, _ := pairPayload["qrPayload"].(string); !strings.HasPrefix(qr, "homeops://pair?") {
		t.Fatalf("expected qrPayload homeops://pair URI, got %v", pairPayload["qrPayload"])
	}

	exBody, _ := json.Marshal(pairExchangeRequest{
		PairingToken: pairPayload["pairingToken"].(string),
		DeviceName:   "iphone-16",
		Platform:     "ios",
	})
	exRec := httptest.NewRecorder()
	srv.ServeHTTP(exRec, httptest.NewRequest(http.MethodPost, "/api/v1/auth/pair", bytes.NewReader(exBody)))
	if exRec.Code != http.StatusOK {
		t.Fatalf("POST /auth/pair = %d", exRec.Code)
	}
	var devResp struct {
		Token    string             `json:"token"`
		DeviceID string             `json:"deviceId"`
		Device   store.DeviceRecord `json:"device"`
	}
	_ = json.Unmarshal(exRec.Body.Bytes(), &devResp)
	if devResp.DeviceID == "" || devResp.Device.Platform != "ios" {
		t.Fatalf("expected deviceId and platform in pair response, got %s", exRec.Body.String())
	}

	devReq := httptest.NewRequest(http.MethodGet, "/api/v1/apps", nil)
	devReq.Header.Set("Authorization", "Bearer "+devResp.Token)
	devRR := httptest.NewRecorder()
	srv.ServeHTTP(devRR, devReq)
	if devRR.Code != http.StatusOK {
		t.Fatalf("paired device GET /apps = %d", devRR.Code)
	}

	// List devices & revoke paired device.
	listDevs := authReq(http.MethodGet, "/api/v1/auth/devices", nil)
	if listDevs.Code != http.StatusOK || !strings.Contains(listDevs.Body.String(), "iphone-16") {
		t.Fatalf("GET /auth/devices = (%d, %s)", listDevs.Code, listDevs.Body.String())
	}
	if rev := authReq(http.MethodDelete, "/api/v1/auth/devices/"+devResp.DeviceID, nil); rev.Code != http.StatusOK {
		t.Fatalf("DELETE /auth/devices/{id} = (%d, %s)", rev.Code, rev.Body.String())
	}
	if revMissing := authReq(http.MethodDelete, "/api/v1/auth/devices/dev_missing", nil); revMissing.Code != http.StatusNotFound {
		t.Fatalf("expected 404 deleting missing device, got %d", revMissing.Code)
	}
	// Revoked device token must be rejected immediately.
	revokedReq := httptest.NewRequest(http.MethodGet, "/api/v1/apps", nil)
	revokedReq.Header.Set("Authorization", "Bearer "+devResp.Token)
	revokedRR := httptest.NewRecorder()
	srv.ServeHTTP(revokedRR, revokedReq)
	if revokedRR.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 for revoked device token, got %d", revokedRR.Code)
	}

	// Delete + 404 check.
	if rr := authReq(http.MethodDelete, "/api/v1/apps/vaultwarden?purgeData=true", nil); rr.Code != http.StatusOK {
		t.Fatalf("DELETE /apps/vaultwarden = %d", rr.Code)
	}
	if rr := authReq(http.MethodGet, "/api/v1/apps/vaultwarden", nil); rr.Code != http.StatusNotFound {
		t.Fatalf("expected 404 after delete, got %d", rr.Code)
	}

	// Provider configure + verify.
	if rr := authReq(http.MethodPut, "/api/v1/providers/dns/cloudflare", configureProviderRequest{
		Enabled:  true,
		Settings: map[string]any{"apiToken": "cf-secret-token", "baseDomain": "home.example.com"},
	}); rr.Code != http.StatusOK {
		t.Fatalf("PUT /providers/dns/cloudflare = %d", rr.Code)
	}
	if rr := authReq(http.MethodPost, "/api/v1/providers/dns/cloudflare/verify", nil); rr.Code != http.StatusOK {
		t.Fatalf("POST /providers/dns/cloudflare/verify = %d", rr.Code)
	}
	if rr := authReq(http.MethodGet, "/api/v1/providers", nil); rr.Code != http.StatusOK || !strings.Contains(rr.Body.String(), "configuredSecrets") || !strings.Contains(rr.Body.String(), "home.example.com") {
		t.Fatalf("expected saved settings and configuredSecrets in GET /providers, got %s", rr.Body.String())
	}
	if rr := authReq(http.MethodPut, "/api/v1/routing/defaults", store.RoutingDefaults{
		DefaultAccessMode: "tailscale_private",
		DNSProviderID:     "cloudflare",
		PrivateCertID:     "local_ca",
		PublicIP:          "203.0.113.10",
	}); rr.Code != http.StatusOK || !strings.Contains(rr.Body.String(), "tailscale_private") || !strings.Contains(rr.Body.String(), "203.0.113.10") {
		t.Fatalf("PUT /routing/defaults = (%d, %s)", rr.Code, rr.Body.String())
	}
	if rr := authReq(http.MethodGet, "/api/v1/routing/defaults", nil); rr.Code != http.StatusOK || !strings.Contains(rr.Body.String(), "cloudflare") {
		t.Fatalf("GET /routing/defaults = (%d, %s)", rr.Code, rr.Body.String())
	}
	if rr := authReq(http.MethodGet, "/api/v1/nodes/status", nil); rr.Code != http.StatusOK || !strings.Contains(rr.Body.String(), "tailscale_private") {
		t.Fatalf("expected routing defaults on GET /nodes/status, got %s", rr.Body.String())
	}
	remote := srv.deps.RemoteAccess
	srv.deps.RemoteAccess = loginRequiredRemote{}
	if rr := authReq(http.MethodPost, "/api/v1/network/connect", nil); rr.Code != http.StatusOK || !strings.Contains(rr.Body.String(), "https://login.tailscale.com/a/example") {
		t.Fatalf("POST /network/connect with sign-in required = (%d, %s)", rr.Code, rr.Body.String())
	}
	srv.deps.RemoteAccess = unavailableRemote{}
	if rr := authReq(http.MethodPost, "/api/v1/network/connect", nil); rr.Code != http.StatusBadGateway || !strings.Contains(rr.Body.String(), "tailscale service is not running") {
		t.Fatalf("POST /network/connect with unavailable Tailscale = (%d, %s)", rr.Code, rr.Body.String())
	}
	logs, err := srv.deps.Store.ListLogs(context.Background(), "system", "error", "tailscale", 20)
	if err != nil {
		t.Fatalf("ListLogs() after failed Tailscale connect: %v", err)
	}
	foundConnectFailure := false
	for _, entry := range logs {
		if entry.Source == "remote_access" && entry.Action == "connect" && strings.Contains(entry.Detail, "tailscale service is not running") {
			foundConnectFailure = true
			break
		}
	}
	if !foundConnectFailure {
		t.Fatalf("failed Tailscale connect was not persisted in system logs: %+v", logs)
	}
	srv.deps.RemoteAccess = offlineRemote{}
	if rr := authReq(http.MethodPost, "/api/v1/network/connect", nil); rr.Code != http.StatusBadGateway || !strings.Contains(rr.Body.String(), "did not return a sign-in link") {
		t.Fatalf("POST /network/connect without sign-in URL = (%d, %s)", rr.Code, rr.Body.String())
	}
	srv.deps.RemoteAccess = remote
	if rr := authReq(http.MethodPost, "/api/v1/network/connect", nil); rr.Code != http.StatusOK || !strings.Contains(rr.Body.String(), `"online":true`) {
		t.Fatalf("POST /network/connect = (%d, %s)", rr.Code, rr.Body.String())
	}
	srv.deps.RemoteAccess = remote
	if rr := authReq(http.MethodPost, "/api/v1/network/logout", nil); rr.Code != http.StatusNotImplemented {
		t.Fatalf("POST /network/logout for provider without logout support = (%d, %s)", rr.Code, rr.Body.String())
	}
	lifecycle := &lifecycleRemote{}
	srv.deps.RemoteAccess = lifecycle
	if rr := authReq(http.MethodPost, "/api/v1/network/disconnect", nil); rr.Code != http.StatusOK || !strings.Contains(rr.Body.String(), `"disconnected":true`) || !lifecycle.disconnected {
		t.Fatalf("POST /network/disconnect = (%d, %s), disconnected=%v", rr.Code, rr.Body.String(), lifecycle.disconnected)
	}
	if rr := authReq(http.MethodPost, "/api/v1/network/logout", nil); rr.Code != http.StatusOK || !strings.Contains(rr.Body.String(), `"loggedOut":true`) || !lifecycle.loggedOut {
		t.Fatalf("POST /network/logout = (%d, %s), loggedOut=%v", rr.Code, rr.Body.String(), lifecycle.loggedOut)
	}
	starter := &startableRemote{}
	srv.deps.RemoteAccess = starter
	if rr := authReq(http.MethodPost, "/api/v1/network/start", nil); rr.Code != http.StatusOK || !strings.Contains(rr.Body.String(), `"started":true`) || !starter.started {
		t.Fatalf("POST /network/start = (%d, %s), started=%v", rr.Code, rr.Body.String(), starter.started)
	}
	srv.deps.RemoteAccess = remote
	if rr := authReq(http.MethodGet, "/api/v1/network/wifi-status?port=8080&appId=vaultwarden", nil); rr.Code != http.StatusOK || !strings.Contains(rr.Body.String(), "daemonAddr") || !strings.Contains(rr.Body.String(), "lanIp") {
		t.Fatalf("GET /network/wifi-status = (%d, %s)", rr.Code, rr.Body.String())
	}

	tempHosts := filepath.Join(t.TempDir(), "hosts")
	_ = os.WriteFile(tempHosts, []byte("127.0.0.1 localhost\n"), 0o644)
	srv.deps.Hosts = reconciler.NewOSHostsManager(tempHosts)
	if rr := authReq(http.MethodPost, "/api/v1/network/hosts", hostsEntryRequest{
		Action:   "add",
		Hostname: "status.home.arpa",
		IP:       "127.0.0.1",
		AppID:    "uptime-kuma",
	}); rr.Code != http.StatusOK || !strings.Contains(rr.Body.String(), `"exists":true`) {
		t.Fatalf("POST /network/hosts(add) = (%d, %s)", rr.Code, rr.Body.String())
	}
	if rr := authReq(http.MethodGet, "/api/v1/network/hosts?hostname=status.home.arpa", nil); rr.Code != http.StatusOK || !strings.Contains(rr.Body.String(), `"exists":true`) {
		t.Fatalf("GET /network/hosts = (%d, %s)", rr.Code, rr.Body.String())
	}
	if rr := authReq(http.MethodPost, "/api/v1/network/hosts", hostsEntryRequest{
		Action:   "remove",
		Hostname: "status.home.arpa",
		AppID:    "uptime-kuma",
	}); rr.Code != http.StatusOK || !strings.Contains(rr.Body.String(), `"exists":false`) {
		t.Fatalf("POST /network/hosts(remove) = (%d, %s)", rr.Code, rr.Body.String())
	}
}

type hijackRecorder struct {
	header http.Header
	conn   net.Conn
}

func (h *hijackRecorder) Header() http.Header         { return h.header }
func (h *hijackRecorder) Write(b []byte) (int, error) { return len(b), nil }
func (h *hijackRecorder) WriteHeader(int)             {}
func (h *hijackRecorder) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	return h.conn, bufio.NewReadWriter(bufio.NewReader(h.conn), bufio.NewWriter(h.conn)), nil
}

func TestWebSocketEventsAndLogsStreaming(t *testing.T) {
	srv, bus := newTestServer(t)

	// 1. Events WebSocket stream over in-memory net.Pipe()
	clientConn, serverConn := net.Pipe()
	defer clientConn.Close()
	_ = clientConn.SetDeadline(time.Now().Add(5 * time.Second))

	req := httptest.NewRequest(http.MethodGet, "/api/v1/events", nil)
	req.Header.Set("Upgrade", "websocket")
	req.Header.Set("Sec-WebSocket-Key", "dGhlIHNhbXBsZSBub25jZQ==")

	done := make(chan struct{})
	go func() {
		defer close(done)
		srv.ServeHTTP(&hijackRecorder{header: make(http.Header), conn: serverConn}, req)
	}()

	reader := bufio.NewReader(clientConn)
	handshakeResp, err := reader.ReadString('\n')
	if err != nil || !strings.Contains(handshakeResp, "101 Switching Protocols") {
		t.Fatalf("expected 101 WebSocket handshake, got %q (%v)", handshakeResp, err)
	}
	for {
		line, _ := reader.ReadString('\n')
		if line == "\r\n" || line == "" {
			break
		}
	}

	bus.Publish(events.Event{Type: "deploy.progress", AppID: "vaultwarden", Step: "running", Message: "ready"})

	var hdr [2]byte
	if _, err := io.ReadFull(reader, hdr[:]); err != nil {
		t.Fatalf("read ws frame header: %v", err)
	}
	payloadLen := int(hdr[1] & 0x7F)
	payload := make([]byte, payloadLen)
	if _, err := io.ReadFull(reader, payload); err != nil {
		t.Fatalf("read ws payload: %v", err)
	}
	if !strings.Contains(string(payload), "vaultwarden") {
		t.Fatalf("expected event payload in ws frame, got %q", string(payload))
	}
	_ = clientConn.Close()
	<-done
}

type minimalAuthStub struct{}

func (minimalAuthStub) Meta() spi.ProviderMeta {
	return spi.ProviderMeta{ID: "oidc_stub", Category: spi.CategoryAuth, DisplayName: "OIDC Stub", ConfigSchema: json.RawMessage(`{}`)}
}
func (minimalAuthStub) Configure(context.Context, map[string]any, spi.SecretReader) error { return nil }
func (minimalAuthStub) HealthCheck(context.Context) (spi.HealthStatus, error) {
	return spi.HealthStatus{State: spi.HealthHealthy, CheckedAt: time.Now()}, nil
}
func (minimalAuthStub) Authenticate(_ context.Context, creds map[string]string) (string, error) {
	if creds["password"] != "valid-pass" {
		return "", spi.ErrInvalidCredentials
	}
	return "oidc-session-token", nil
}
func (minimalAuthStub) CreatePairingToken(context.Context, string, time.Duration) (string, error) {
	return "pair-stub", nil
}
func (minimalAuthStub) ExchangePairingToken(context.Context, string, string) (string, error) {
	return "device-stub-token", nil
}
func (minimalAuthStub) VerifyRequest(_ context.Context, token string) (spi.Principal, error) {
	if token != "oidc-session-token" {
		return spi.Principal{}, errors.New("unauthorized")
	}
	return spi.Principal{Subject: "oidc-user", Role: "admin", Scopes: []string{"*"}}, nil
}

type minimalCatalogStub struct{}

func (minimalCatalogStub) Meta() spi.ProviderMeta {
	return spi.ProviderMeta{ID: "git_catalog", Category: spi.CategoryCatalog, DisplayName: "Git Catalog", ConfigSchema: json.RawMessage(`{}`)}
}
func (minimalCatalogStub) Configure(context.Context, map[string]any, spi.SecretReader) error {
	return nil
}
func (minimalCatalogStub) HealthCheck(context.Context) (spi.HealthStatus, error) {
	return spi.HealthStatus{State: spi.HealthHealthy, CheckedAt: time.Now()}, nil
}
func (minimalCatalogStub) Sync(context.Context) error { return nil }
func (minimalCatalogStub) ListApps(context.Context, string) ([]spi.CatalogAppSummary, error) {
	return []spi.CatalogAppSummary{{ID: "custom-app", Name: "Custom App", Version: "1.0.0", Compatible: true}}, nil
}
func (minimalCatalogStub) GetApp(context.Context, string, string) (spi.CatalogAppDetail, error) {
	return spi.CatalogAppDetail{}, errors.New("not found")
}

func TestMinimalAuthAndCatalogSPIProviders(t *testing.T) {
	tmp := t.TempDir()
	st, err := store.OpenJSON(filepath.Join(tmp, "state.json"))
	if err != nil {
		t.Fatalf("OpenJSON() error: %v", err)
	}
	vault := secretstore.NewEncryptedFileStore(filepath.Join(tmp, "secrets.enc"))
	reg := registry.New()
	authStub := minimalAuthStub{}
	catStub := minimalCatalogStub{}
	_ = reg.Register(func() spi.Provider { return authStub })
	_ = reg.Register(func() spi.Provider { return catStub })

	srv := NewServer(ServerDeps{
		Platform: platform.New(),
		Store:    st,
		Secrets:  vault,
		Registry: reg,
		Auth:     authStub,
		Catalog:  catStub,
	})

	initRR := httptest.NewRecorder()
	initBody, _ := json.Marshal(nodeInitRequest{NodeName: "spi-node", Passphrase: "vault-pass-only"})
	srv.ServeHTTP(initRR, httptest.NewRequest(http.MethodPost, "/api/v1/nodes/init", bytes.NewReader(initBody)))
	if initRR.Code != http.StatusOK {
		t.Fatalf("POST /nodes/init with minimal AuthProvider = (%d, %s)", initRR.Code, initRR.Body.String())
	}

	badLogin := httptest.NewRecorder()
	badBody, _ := json.Marshal(loginRequest{Password: "wrong"})
	srv.ServeHTTP(badLogin, httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewReader(badBody)))
	if badLogin.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 on spi.ErrInvalidCredentials, got %d", badLogin.Code)
	}

	goodLogin := httptest.NewRecorder()
	goodBody, _ := json.Marshal(loginRequest{Password: "valid-pass"})
	srv.ServeHTTP(goodLogin, httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewReader(goodBody)))
	if goodLogin.Code != http.StatusOK {
		t.Fatalf("expected 200 on valid minimal login, got (%d, %s)", goodLogin.Code, goodLogin.Body.String())
	}

	authReq := func(method, path string, body any) *httptest.ResponseRecorder {
		var rdr io.Reader
		if body != nil {
			b, _ := json.Marshal(body)
			rdr = bytes.NewReader(b)
		}
		req := httptest.NewRequest(method, path, rdr)
		req.Header.Set("Authorization", "Bearer oidc-session-token")
		rr := httptest.NewRecorder()
		srv.ServeHTTP(rr, req)
		return rr
	}

	if rr := authReq(http.MethodGet, "/api/v1/auth/devices", nil); rr.Code != http.StatusOK || !strings.Contains(rr.Body.String(), `"devices":[]`) {
		t.Fatalf("GET /auth/devices without DevicePairingManager = (%d, %s)", rr.Code, rr.Body.String())
	}
	if rr := authReq(http.MethodPost, "/api/v1/auth/refresh", nil); rr.Code != http.StatusNotImplemented {
		t.Fatalf("POST /auth/refresh without TokenRefresher = %d", rr.Code)
	}
	if rr := authReq(http.MethodGet, "/api/v1/catalog/apps", nil); rr.Code != http.StatusOK || !strings.Contains(rr.Body.String(), "custom-app") {
		t.Fatalf("GET /catalog/apps with minimal CatalogSource = (%d, %s)", rr.Code, rr.Body.String())
	}
	if rr := authReq(http.MethodPost, "/api/v1/catalog/import-compose", importComposeRequest{AppID: "a", ComposeYAML: "services:\n  web:\n    image: nginx\n"}); rr.Code != http.StatusNotImplemented {
		t.Fatalf("POST /catalog/import-compose without ComposeParser = %d", rr.Code)
	}
}

func TestSystemAndAuditLogsEndpoints(t *testing.T) {
	tmp := t.TempDir()
	st, err := store.OpenJSON(filepath.Join(tmp, "state.json"))
	if err != nil {
		t.Fatalf("OpenJSON() error: %v", err)
	}
	defer func() { _ = st.Close() }()
	vault := secretstore.NewEncryptedFileStore(filepath.Join(tmp, "secrets.enc"))
	reg := registry.New()
	authStub := minimalAuthStub{}
	_ = reg.Register(func() spi.Provider { return authStub })

	srv := NewServer(ServerDeps{
		Platform: platform.New(),
		Store:    st,
		Secrets:  vault,
		Registry: reg,
		Auth:     authStub,
		Catalog:  minimalCatalogStub{},
	})
	initRR := httptest.NewRecorder()
	initBody, _ := json.Marshal(nodeInitRequest{NodeName: "log-node", Passphrase: "vault-pass-only"})
	srv.ServeHTTP(initRR, httptest.NewRequest(http.MethodPost, "/api/v1/nodes/init", bytes.NewReader(initBody)))
	if initRR.Code != http.StatusOK {
		t.Fatalf("POST /nodes/init = (%d, %s)", initRR.Code, initRR.Body.String())
	}
	token := "oidc-session-token"

	_ = st.AppendLog(context.Background(), store.SystemLogEntry{
		Kind:    "system",
		Level:   "error",
		Source:  "orchestrator",
		AppID:   "ollama-webui",
		Message: "compose up failed",
		Detail:  "port 11434 already in use",
	})
	_ = st.AppendLog(context.Background(), store.SystemLogEntry{
		Kind:    "audit",
		Level:   "info",
		Source:  "api",
		Action:  "app.deploy",
		AppID:   "ollama-webui",
		Actor:   "admin",
		Message: "Deploy app ollama-webui",
	})

	req := httptest.NewRequest(http.MethodGet, "/api/v1/system/logs?kind=system", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	rr := httptest.NewRecorder()
	srv.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK || !strings.Contains(rr.Body.String(), "port 11434 already in use") {
		t.Fatalf("GET /api/v1/system/logs?kind=system = (%d, %s)", rr.Code, rr.Body.String())
	}

	delReq := httptest.NewRequest(http.MethodDelete, "/api/v1/system/logs?kind=system", nil)
	delReq.Header.Set("Authorization", "Bearer "+token)
	delRR := httptest.NewRecorder()
	srv.ServeHTTP(delRR, delReq)
	if delRR.Code != http.StatusOK {
		t.Fatalf("DELETE /api/v1/system/logs?kind=system = %d", delRR.Code)
	}

	reqAll := httptest.NewRequest(http.MethodGet, "/api/v1/system/logs", nil)
	reqAll.Header.Set("Authorization", "Bearer "+token)
	rrAll := httptest.NewRecorder()
	srv.ServeHTTP(rrAll, reqAll)
	if rrAll.Code != http.StatusOK || strings.Contains(rrAll.Body.String(), "port 11434") || !strings.Contains(rrAll.Body.String(), "app.deploy") {
		t.Fatalf("unexpected remaining logs after clear: (%d, %s)", rrAll.Code, rrAll.Body.String())
	}
}

func TestRedactRemoteAccessLogDetail(t *testing.T) {
	got := redactRemoteAccessLogDetail(
		"tailscale up --authkey=tskey-auth-secret https://login.tailscale.com/a/private-token failed",
	)
	if strings.Contains(got, "tskey-auth-secret") || strings.Contains(got, "https://login.tailscale.com") {
		t.Fatalf("sensitive values were not redacted: %q", got)
	}
	if !strings.Contains(got, "--authkey=<redacted>") || !strings.Contains(got, "<redacted-url>") {
		t.Fatalf("expected redaction markers in %q", got)
	}
}

func TestApplyFirewallRuleEndpoint(t *testing.T) {
	tmp := t.TempDir()
	st, err := store.OpenJSON(filepath.Join(tmp, "state.json"))
	if err != nil {
		t.Fatalf("OpenJSON() error: %v", err)
	}
	defer func() { _ = st.Close() }()
	vault := secretstore.NewEncryptedFileStore(filepath.Join(tmp, "secrets.enc"))
	reg := registry.New()
	authStub := minimalAuthStub{}
	_ = reg.Register(func() spi.Provider { return authStub })

	var ranBin string
	var ranArgs []string
	srv := NewServer(ServerDeps{
		Platform: platform.New(),
		Store:    st,
		Secrets:  vault,
		Registry: reg,
		Auth:     authStub,
		Catalog:  minimalCatalogStub{},
		FirewallRunner: func(_ context.Context, name string, args ...string) ([]byte, error) {
			ranBin = name
			ranArgs = append([]string{}, args...)
			return []byte("ok"), nil
		},
	})
	initRR := httptest.NewRecorder()
	initBody, _ := json.Marshal(nodeInitRequest{NodeName: "fw-node", Passphrase: "vault-pass-only"})
	srv.ServeHTTP(initRR, httptest.NewRequest(http.MethodPost, "/api/v1/nodes/init", bytes.NewReader(initBody)))
	if initRR.Code != http.StatusOK {
		t.Fatalf("POST /nodes/init = %d", initRR.Code)
	}

	body, _ := json.Marshal(firewallRuleRequest{Ports: []int{8080, 3001}, Name: "HomeOps Wi-Fi!"})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/network/firewall", bytes.NewReader(body))
	req.Header.Set("Authorization", "Bearer oidc-session-token")
	rr := httptest.NewRecorder()
	srv.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK || !strings.Contains(rr.Body.String(), `"applied":true`) {
		t.Fatalf("POST /network/firewall = (%d, %s)", rr.Code, rr.Body.String())
	}
	if ranBin == "" || len(ranArgs) == 0 {
		t.Fatalf("expected FirewallRunner to be invoked, got bin=%q args=%v", ranBin, ranArgs)
	}
	if runtime.GOOS == "windows" {
		joined := strings.Join(ranArgs, " ")
		if !strings.Contains(joined, "-EncodedCommand") || !strings.Contains(joined, "$p.ExitCode") {
			t.Fatalf("expected Windows firewall command to use EncodedCommand and ExitCode propagation, got %q", joined)
		}
		if !strings.Contains(rr.Body.String(), "-Profile Private,Public") {
			t.Fatalf("expected Windows firewall command in response to include Private,Public profile, got %s", rr.Body.String())
		}
	}

	chkReq := httptest.NewRequest(http.MethodGet, "/api/v1/network/firewall?name=HomeOps+Wi-Fi", nil)
	chkReq.Header.Set("Authorization", "Bearer oidc-session-token")
	chkRR := httptest.NewRecorder()
	srv.ServeHTTP(chkRR, chkReq)
	if chkRR.Code != http.StatusOK {
		t.Fatalf("GET /network/firewall = (%d, %s)", chkRR.Code, chkRR.Body.String())
	}

	delReq := httptest.NewRequest(http.MethodDelete, "/api/v1/network/firewall", bytes.NewReader(body))
	delReq.Header.Set("Authorization", "Bearer oidc-session-token")
	delRR := httptest.NewRecorder()
	srv.ServeHTTP(delRR, delReq)
	if delRR.Code != http.StatusOK || !strings.Contains(delRR.Body.String(), `"removed":true`) {
		t.Fatalf("DELETE /network/firewall = (%d, %s)", delRR.Code, delRR.Body.String())
	}
}

func TestPatchAppCloudflaredIngress(t *testing.T) {
	ctx := context.Background()
	srv, _ := newTestServer(t)
	cfProv := ingress.NewCloudflareTunnelProvider(t.TempDir())
	_ = srv.deps.Registry.Register(func() spi.Provider { return cfProv })

	initBody, _ := json.Marshal(nodeInitRequest{NodeName: "lab", DataRoot: t.TempDir(), Passphrase: "test"})
	initReq := httptest.NewRequest(http.MethodPost, "/api/v1/nodes/init", bytes.NewReader(initBody))
	initRR := httptest.NewRecorder()
	srv.ServeHTTP(initRR, initReq)
	if initRR.Code != http.StatusOK {
		t.Fatalf("POST /nodes/init = %d (%s)", initRR.Code, initRR.Body.String())
	}
	loginReq := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewReader([]byte(`{"password":"test"}`)))
	loginRR := httptest.NewRecorder()
	srv.ServeHTTP(loginRR, loginReq)
	var initResp struct {
		Token string `json:"token"`
	}
	_ = json.Unmarshal(loginRR.Body.Bytes(), &initResp)

	// Enable cloudflared in store WITHOUT pre-registering it in Reconciler.
	_ = srv.deps.Store.UpsertProviderConfig(ctx, store.ProviderConfig{
		Category: "ingress",
		ID:       "cloudflared",
		Enabled:  true,
		Settings: map[string]any{"tunnelId": "tun-test"},
	})
	_ = srv.deps.Store.SaveApp(ctx, store.AppRecord{
		ID:         "uptime-kuma",
		Name:       "Uptime Kuma",
		Status:     "running",
		HostPort:   3001,
		AccessMode: "no_domain",
	})
	srv.deps.Reconciler.SetDefaults(reconciler.Defaults{
		DefaultBaseDomain: "homeops.example.com",
		IngressID:         "cloudflared",
	})

	body, _ := json.Marshal(map[string]any{
		"accessMode":        "public",
		"ingressProviderId": "cloudflared",
		"subdomain":         "status",
	})
	req := httptest.NewRequest(http.MethodPatch, "/api/v1/apps/uptime-kuma", bytes.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+initResp.Token)
	rr := httptest.NewRecorder()
	srv.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("PATCH /apps/uptime-kuma = (%d, %s)", rr.Code, rr.Body.String())
	}
	if !strings.Contains(rr.Body.String(), "https://status.homeops.example.com") {
		t.Fatalf("expected https://status.homeops.example.com, got %s", rr.Body.String())
	}
}
