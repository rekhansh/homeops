// Package alerts subscribes to control-plane EventBus events and dispatches notifications via NotifierProviders.
package alerts

import (
	"context"
	"fmt"
	"strings"
	"sync"

	"github.com/homeops-dev/homeops/internal/core/events"
	"github.com/homeops-dev/homeops/internal/providers/spi"
)

// Dispatcher routes critical/warning/backup events to configured NotifierProviders.
type Dispatcher struct {
	mu        sync.RWMutex
	notifiers map[string]spi.NotifierProvider
	bus       *events.Bus
}

// NewDispatcher constructs an alert Dispatcher.
func NewDispatcher(bus *events.Bus) *Dispatcher {
	return &Dispatcher{
		notifiers: make(map[string]spi.NotifierProvider),
		bus:       bus,
	}
}

// SetNotifier registers or updates an active NotifierProvider (or removes it when nil/disabled).
func (d *Dispatcher) SetNotifier(id string, prov spi.NotifierProvider, enabled bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if !enabled || prov == nil {
		delete(d.notifiers, id)
		return
	}
	d.notifiers[id] = prov
}

// ActiveCount returns the number of enabled notifier providers.
func (d *Dispatcher) ActiveCount() int {
	d.mu.RLock()
	defer d.mu.RUnlock()
	return len(d.notifiers)
}

// Start subscribes to EventBus and dispatches notifications asynchronously until ctx cancels.
func (d *Dispatcher) Start(ctx context.Context) {
	if d.bus == nil {
		return
	}
	ch, unsub := d.bus.Subscribe(64)
	go func() {
		defer unsub()
		for {
			select {
			case <-ctx.Done():
				return
			case ev, ok := <-ch:
				if !ok {
					return
				}
				if msg, shouldSend := eventToNotification(ev); shouldSend {
					_ = d.Dispatch(ctx, msg)
				}
			}
		}
	}()
}

// Dispatch sends a notification across all enabled NotifierProviders and records an alert.triggered event.
func (d *Dispatcher) Dispatch(ctx context.Context, msg spi.Notification) error {
	d.mu.RLock()
	targets := make([]spi.NotifierProvider, 0, len(d.notifiers))
	for _, n := range d.notifiers {
		targets = append(targets, n)
	}
	d.mu.RUnlock()

	if len(targets) == 0 {
		return fmt.Errorf("no enabled notifier providers configured")
	}

	var firstErr error
	sent := 0
	for _, n := range targets {
		if err := n.Send(ctx, msg); err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		sent++
	}
	if d.bus != nil && sent > 0 {
		d.bus.Publish(events.Event{
			Type:    "alert.triggered",
			Step:    msg.Severity,
			Status:  "sent",
			Message: msg.Title,
		})
	}
	if sent == 0 && firstErr != nil {
		return firstErr
	}
	return nil
}

func eventToNotification(ev events.Event) (spi.Notification, bool) {
	switch ev.Type {
	case "alert.triggered":
		return spi.Notification{}, false
	case "deploy.progress":
		st := strings.ToLower(ev.Status)
		if st == "failed" || st == "error" {
			return spi.Notification{
				Severity: "critical",
				Title:    fmt.Sprintf("Deployment failed: %s", ev.AppID),
				Body:     ev.Message,
			}, true
		}
	case "backup.failed":
		return spi.Notification{
			Severity: "critical",
			Title:    fmt.Sprintf("Backup failed: %s", ev.AppID),
			Body:     ev.Message,
		}, true
	case "backup.completed":
		return spi.Notification{
			Severity: "info",
			Title:    fmt.Sprintf("Backup completed: %s", ev.AppID),
			Body:     ev.Message,
		}, true
	case "app.health_changed":
		st := strings.ToLower(ev.Status)
		if st == "unhealthy" || st == "failed" || st == "error" {
			return spi.Notification{
				Severity: "warning",
				Title:    fmt.Sprintf("Service unhealthy: %s", ev.AppID),
				Body:     ev.Message,
			}, true
		}
	}
	return spi.Notification{}, false
}
