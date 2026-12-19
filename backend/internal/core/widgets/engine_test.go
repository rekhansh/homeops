package widgets

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/homeops-dev/homeops/internal/platform"
	secretstore "github.com/homeops-dev/homeops/internal/providers/secret_store"
	"github.com/homeops-dev/homeops/internal/providers/spi"
	"github.com/homeops-dev/homeops/internal/store"
)

type fakeRemote struct{}

func (fakeRemote) Meta() spi.ProviderMeta {
	return spi.ProviderMeta{ID: "tailscale", Category: spi.CategoryRemoteAccess}
}
func (fakeRemote) Configure(context.Context, map[string]any, spi.SecretReader) error { return nil }
func (fakeRemote) HealthCheck(context.Context) (spi.HealthStatus, error) {
	return spi.HealthStatus{State: spi.HealthHealthy, CheckedAt: time.Now()}, nil
}
func (fakeRemote) Connect(context.Context) error                              { return nil }
func (fakeRemote) Disconnect(context.Context) error                           { return nil }
func (fakeRemote) AuthURL(context.Context) (string, error)                    { return "", nil }
func (fakeRemote) ExposeService(context.Context, string, int, spi.AccessMode) error { return nil }
func (fakeRemote) NodeIdentity(context.Context) (spi.NodeIdentity, error) {
	return spi.NodeIdentity{NodeID: "n1", Hostname: "rpi.ts.net", IP: "100.64.0.5", Online: true}, nil
}
func (fakeRemote) ListPeers(context.Context) ([]spi.PeerInfo, error) {
	return []spi.PeerInfo{
		{ID: "p1", Hostname: "phone.ts.net", IPs: []string{"100.64.0.8"}, OS: "android", Online: true},
	}, nil
}

type handlerRoundTripper struct {
	handler http.Handler
}

func (rt handlerRoundTripper) RoundTrip(req *http.Request) (*http.Response, error) {
	rec := httptest.NewRecorder()
	rt.handler.ServeHTTP(rec, req)
	return rec.Result(), nil
}

func TestWidgetEngineBuiltinsHTTPJSONAndPrometheus(t *testing.T) {
	ctx := context.Background()
	tmp := t.TempDir()

	st, err := store.OpenJSON(filepath.Join(tmp, "state.json"))
	if err != nil {
		t.Fatalf("OpenJSON() error: %v", err)
	}
	_ = st.SaveApp(ctx, store.AppRecord{
		ID:         "adguard",
		Name:       "AdGuard Home",
		Status:     "running",
		AccessMode: "lan_only",
		HostPort:   3000,
	})

	vault := secretstore.NewEncryptedFileStore(filepath.Join(tmp, "secrets.enc"))
	_ = vault.Unlock(ctx, "pass")
	_ = vault.Set(ctx, "adguard_creds", "secret-token")

	// Mock HTTP JSON + Prometheus upstream handler (in-memory RoundTripper works in network-isolated sandboxes).
	var authMu sync.Mutex
	authByPath := map[string]string{}
	baseURL := "http://adguard.local:3000"
	httpClient := &http.Client{
		Transport: handlerRoundTripper{
			handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				authMu.Lock()
				authByPath[r.URL.Path] = r.Header.Get("Authorization")
				authMu.Unlock()
				switch r.URL.Path {
				case "/control/stats":
					w.Header().Set("Content-Type", "application/json")
					_, _ = w.Write([]byte(`{"num_dns_queries": 1240, "num_blocked_filtering": 310, "blocked_processing_ratio": 0.25}`))
				case "/metrics":
					w.Header().Set("Content-Type", "text/plain")
					_, _ = w.Write([]byte("# HELP node_load1 1m load\nnode_load1{host=\"rpi\"} 0.42\nprocess_resident_memory_bytes 104857600\n"))
				default:
					http.NotFound(w, r)
				}
			}),
		},
	}

	_ = st.SaveWidget(ctx, store.WidgetSpec{
		ID:      "adguard-summary",
		Title:   "AdGuard Home",
		Type:    "stat_card",
		Span:    "2x1",
		Order:   10,
		Enabled: true,
		Source: store.WidgetSourceSpec{
			Kind:          "http_json",
			AppID:         "adguard",
			URL:           "http://{{app.host}}:{{app.port}}/control/stats",
			AuthSecretRef: "adguard_creds",
		},
		Fields: []store.WidgetFieldSpec{
			{Label: "Queries", JSONPath: "$.num_dns_queries", Format: "number"},
			{Label: "Block Rate", JSONPath: "$.blocked_processing_ratio", Format: "percent"},
		},
	})
	_ = st.SaveWidget(ctx, store.WidgetSpec{
		ID:      "prom-node",
		Title:   "Node Exporter",
		Type:    "stat_card",
		Span:    "1x1",
		Order:   11,
		Enabled: true,
		Source: store.WidgetSourceSpec{
			Kind: "prometheus",
			URL:  baseURL + "/metrics",
		},
		Fields: []store.WidgetFieldSpec{
			{Label: "Load 1m", Metric: "node_load1", Format: "number"},
			{Label: "RSS", Metric: "process_resident_memory_bytes", Format: "bytes"},
		},
	})
	_ = st.SaveWidget(ctx, store.WidgetSpec{
		ID:      "broken-widget",
		Title:   "Broken",
		Type:    "stat_card",
		Order:   12,
		Enabled: true,
		Source: store.WidgetSourceSpec{
			Kind: "http_json",
			URL:  baseURL + "/missing",
		},
	})

	engine := NewEngine(Deps{
		Platform:     platform.New(),
		Store:        st,
		Secrets:      vault,
		RemoteAccess: func() spi.RemoteAccessProvider { return fakeRemote{} },
		StartedAt:    time.Now().Add(-5 * time.Minute),
		HTTPClient:   httpClient,
	})

	payloads, err := engine.EvaluateAll(ctx, false)
	if err != nil {
		t.Fatalf("EvaluateAll() error: %v", err)
	}
	if len(payloads) != 8 {
		t.Fatalf("expected 5 built-in + 3 custom widgets, got %d", len(payloads))
	}
	byID := map[string]WidgetPayload{}
	for _, p := range payloads {
		byID[p.ID] = p
	}
	if ag := byID["adguard-summary"]; ag.Status != "ok" {
		t.Fatalf("adguard-summary failed: %+v", ag)
	}

	authMu.Lock()
	gotAuth := authByPath["/control/stats"]
	authMu.Unlock()
	if gotAuth != "Bearer secret-token" {
		t.Fatalf("expected Bearer auth header on http_json fetch, got %q", gotAuth)
	}

	if ag := byID["adguard-summary"]; ag.Status != "ok" || ag.Fields[0].Value != "1240" || ag.Fields[1].Value != "25.0%" {
		t.Fatalf("unexpected adguard-summary payload: %+v", ag)
	}
	if pm := byID["prom-node"]; pm.Status != "ok" || pm.Fields[0].Value != "0.42" || !strings.Contains(pm.Fields[1].Value, "100.0 MB") {
		t.Fatalf("unexpected prom-node payload: %+v", pm)
	}
	if br := byID["broken-widget"]; br.Status != "error" || br.Error == "" {
		t.Fatalf("expected isolated error on broken widget, got %+v", br)
	}
	if peers := byID["tailnet-peers"]; peers.Status != "ok" || len(peers.Items) != 1 {
		t.Fatalf("expected tailnet-peers item, got %+v", peers)
	}
	if hist := byID["daemon-history"]; hist.Status != "ok" || len(hist.Series) == 0 {
		t.Fatalf("expected sparkline series points, got %+v", hist)
	}
}
