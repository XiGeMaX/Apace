package webui

import (
	"encoding/json"
	"sync"
)

type Event struct {
	Name string
	Data []byte
}

type EventHub struct {
	mu          sync.RWMutex
	subscribers map[chan Event]struct{}
	closed      bool
}

func NewEventHub() *EventHub {
	return &EventHub{subscribers: make(map[chan Event]struct{})}
}

func (h *EventHub) Publish(name string, payload any) {
	data, err := json.Marshal(payload)
	if err != nil {
		data = []byte("null")
	}
	event := Event{Name: name, Data: data}

	h.mu.RLock()
	defer h.mu.RUnlock()
	if h.closed {
		return
	}
	for subscriber := range h.subscribers {
		select {
		case subscriber <- event:
		default:
			// A slow browser can recover from the next snapshot refresh.
		}
	}
}

func (h *EventHub) Subscribe() (<-chan Event, func()) {
	subscriber := make(chan Event, 64)
	h.mu.Lock()
	if h.closed {
		close(subscriber)
		h.mu.Unlock()
		return subscriber, func() {}
	}
	h.subscribers[subscriber] = struct{}{}
	h.mu.Unlock()

	var once sync.Once
	cancel := func() {
		once.Do(func() {
			h.mu.Lock()
			if _, exists := h.subscribers[subscriber]; !exists {
				h.mu.Unlock()
				return
			}
			delete(h.subscribers, subscriber)
			close(subscriber)
			h.mu.Unlock()
		})
	}
	return subscriber, cancel
}

func (h *EventHub) Close() {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closed {
		return
	}
	h.closed = true
	for subscriber := range h.subscribers {
		close(subscriber)
	}
	clear(h.subscribers)
}
