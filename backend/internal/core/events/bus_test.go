package events

import (
	"testing"
	"time"
)

func TestBusPublishSubscribeAndUnsubscribe(t *testing.T) {
	bus := NewBus()
	ch1, unsub1 := bus.Subscribe(4)
	ch2, unsub2 := bus.Subscribe(1)
	defer unsub2()

	bus.Publish(Event{
		Type:    "deploy.progress",
		AppID:   "vaultwarden",
		Step:    "pulling",
		Status:  "in_progress",
		Message: "Pulling image",
	})

	select {
	case ev := <-ch1:
		if ev.AppID != "vaultwarden" || ev.Timestamp.IsZero() {
			t.Fatalf("unexpected event on ch1: %+v", ev)
		}
	case <-time.After(time.Second):
		t.Fatalf("timed out waiting for event on ch1")
	}

	// Overflow ch2 (buffer 1) without blocking publisher.
	bus.Publish(Event{Type: "a"})
	bus.Publish(Event{Type: "b"})

	select {
	case <-ch2:
	default:
		t.Fatalf("expected buffered event on ch2")
	}

	// Unsubscribe closes channel cleanly once buffered items are drained.
	unsub1()
	for range ch1 {
	}
}
