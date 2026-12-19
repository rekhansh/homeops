// Package events provides an in-process pub/sub EventBus for streaming deployment
// progress, app health transitions, and system alerts to WebSocket clients.
package events

import (
	"sync"
	"time"
)

// Event represents a control-plane lifecycle event.
type Event struct {
	Type      string    `json:"type"`
	AppID     string    `json:"appId,omitempty"`
	Step      string    `json:"step,omitempty"`
	Status    string    `json:"status,omitempty"`
	Message   string    `json:"message,omitempty"`
	Timestamp time.Time `json:"timestamp"`
}

// Bus fans out published events to active subscribers without blocking publishers.
type Bus struct {
	mu          sync.RWMutex
	nextID      uint64
	subscribers map[uint64]chan Event
}

// NewBus creates a new EventBus.
func NewBus() *Bus {
	return &Bus{
		subscribers: make(map[uint64]chan Event),
	}
}

// Publish emits an event to all active subscribers.
func (b *Bus) Publish(ev Event) {
	if ev.Timestamp.IsZero() {
		ev.Timestamp = time.Now().UTC()
	}
	b.mu.RLock()
	defer b.mu.RUnlock()
	for _, ch := range b.subscribers {
		select {
		case ch <- ev:
		default:
			// Drop oldest-style if subscriber is stalled so orchestration never blocks.
		}
	}
}

// Subscribe returns a buffered event channel and an unsubscribe callback.
func (b *Bus) Subscribe(buffer int) (<-chan Event, func()) {
	if buffer <= 0 {
		buffer = 32
	}
	b.mu.Lock()
	b.nextID++
	id := b.nextID
	ch := make(chan Event, buffer)
	b.subscribers[id] = ch
	b.mu.Unlock()

	return ch, func() {
		b.mu.Lock()
		if existing, ok := b.subscribers[id]; ok {
			delete(b.subscribers, id)
			close(existing)
		}
		b.mu.Unlock()
	}
}
