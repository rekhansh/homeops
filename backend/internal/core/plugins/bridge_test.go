package plugins

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/homeops-dev/homeops/internal/core/events"
	secretstore "github.com/homeops-dev/homeops/internal/providers/secret_store"
	"github.com/homeops-dev/homeops/internal/store"
)

type roundTripFn func(*http.Request) (*http.Response, error)

func (f roundTripFn) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

type fakeProcRunner struct {
	calls int
	last  string
}

func (f *fakeProcRunner) Call(_ context.Context, _ string, _ []string, stdinJSON []byte) ([]byte, error) {
	f.calls++
	f.last = string(stdinJSON)
	return []byte(`{"jsonrpc":"2.0","id":1,"result":{"ok":true}}`), nil
}

func TestPluginBridgeWebhooksAndProcessRPC(t *testing.T) {
	ctx := context.Background()
	tmp := t.TempDir()
	st, _ := store.OpenJSON(filepath.Join(tmp, "state.json"))
	vault := secretstore.NewEncryptedFileStore(filepath.Join(tmp, "secrets.enc"))
	_ = vault.Unlock(ctx, "pass")
	bus := events.NewBus()

	var gotSig, gotEventHdr, gotBody string
	bridge := NewBridge(st, vault, bus)
	bridge.httpClient = &http.Client{
		Transport: roundTripFn(func(r *http.Request) (*http.Response, error) {
			b, _ := io.ReadAll(r.Body)
			gotSig = r.Header.Get("X-HomeOps-Signature")
			gotEventHdr = r.Header.Get("X-HomeOps-Event")
			gotBody = string(b)
			rec := httptest.NewRecorder()
			rec.WriteHeader(http.StatusOK)
			return rec.Result(), nil
		}),
	}
	proc := &fakeProcRunner{}
	bridge.procRunner = proc

	wh, err := bridge.Register(ctx, RegisterRequest{
		Name:    "Audit Webhook",
		Kind:    "webhook",
		URL:     "https://hooks.lab.internal/events",
		Events:  []string{"deploy.progress"},
		Secret:  "hmac-secret",
		Enabled: true,
	})
	if err != nil || wh.ID != "audit-webhook" {
		t.Fatalf("Register(webhook) = (%+v, %v)", wh, err)
	}

	pl, err := bridge.Register(ctx, RegisterRequest{
		Name:    "Custom RPC",
		Kind:    "process",
		Command: "/usr/local/bin/homeops-plugin-demo",
		Enabled: true,
	})
	if err != nil {
		t.Fatalf("Register(process) error: %v", err)
	}

	pinged, err := bridge.Ping(ctx, pl.ID)
	if err != nil || pinged.LastStatus != "healthy" || proc.calls != 1 {
		t.Fatalf("Ping(process) = (%+v, %v), calls=%d", pinged, err, proc.calls)
	}

	if err := bridge.DispatchEvent(ctx, events.Event{
		Type:    "deploy.progress",
		AppID:   "immich",
		Step:    "running",
		Status:  "completed",
		Message: "ready",
	}); err != nil {
		t.Fatalf("DispatchEvent() error: %v", err)
	}

	if !strings.HasPrefix(gotSig, "sha256=") || gotEventHdr != "deploy.progress" || !strings.Contains(gotBody, "immich") {
		t.Fatalf("unexpected webhook delivery: sig=%q hdr=%q body=%q", gotSig, gotEventHdr, gotBody)
	}
	if proc.calls != 2 {
		t.Fatalf("expected process plugin to receive event RPC too, got calls=%d", proc.calls)
	}
}
