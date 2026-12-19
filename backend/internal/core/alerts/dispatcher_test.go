package alerts

import (
	"context"
	"encoding/json"
	"sync"
	"testing"
	"time"

	"github.com/homeops-dev/homeops/internal/core/events"
	"github.com/homeops-dev/homeops/internal/providers/spi"
)

type stubNotifier struct {
	mu   sync.Mutex
	sent []spi.Notification
}

func (s *stubNotifier) Meta() spi.ProviderMeta {
	return spi.ProviderMeta{ID: "stub", Category: spi.CategoryNotifier, ConfigSchema: json.RawMessage(`{}`)}
}
func (s *stubNotifier) Configure(context.Context, map[string]any, spi.SecretReader) error { return nil }
func (s *stubNotifier) HealthCheck(context.Context) (spi.HealthStatus, error) {
	return spi.HealthStatus{State: spi.HealthHealthy, CheckedAt: time.Now()}, nil
}
func (s *stubNotifier) Send(_ context.Context, msg spi.Notification) error {
	s.mu.Lock()
	s.sent = append(s.sent, msg)
	s.mu.Unlock()
	return nil
}

func TestAlertDispatcherRoutesCriticalAndBackupEvents(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	bus := events.NewBus()
	d := NewDispatcher(bus)
	sn := &stubNotifier{}
	d.SetNotifier("ntfy", sn, true)
	d.Start(ctx)

	bus.Publish(events.Event{Type: "deploy.progress", AppID: "immich", Status: "failed", Message: "pull error"})
	bus.Publish(events.Event{Type: "backup.completed", AppID: "vaultwarden", Status: "completed", Message: "ok"})

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		sn.mu.Lock()
		n := len(sn.sent)
		sn.mu.Unlock()
		if n >= 2 {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}

	sn.mu.Lock()
	defer sn.mu.Unlock()
	if len(sn.sent) != 2 {
		t.Fatalf("expected 2 dispatched notifications, got %d", len(sn.sent))
	}
	if sn.sent[0].Severity != "critical" || sn.sent[1].Severity != "info" {
		t.Fatalf("unexpected notification severities: %+v", sn.sent)
	}
}
