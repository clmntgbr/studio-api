package registry

import (
	"context"
	"fmt"
	"log/slog"
	"sync"
)

type EventHandler func(ctx context.Context, payload []byte) error

type Registry struct {
	mu       sync.RWMutex
	handlers map[string][]EventHandler
}

func New() *Registry {
	return &Registry{handlers: make(map[string][]EventHandler)}
}

func (r *Registry) Register(eventType string, h EventHandler) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.handlers[eventType] = append(r.handlers[eventType], h)
}

func (r *Registry) Dispatch(ctx context.Context, eventType string, payload []byte) error {
	r.mu.RLock()
	handlers := append([]EventHandler(nil), r.handlers[eventType]...)
	r.mu.RUnlock()

	if len(handlers) == 0 {
		slog.Warn("no handler registered", "event_type", eventType)
		return nil
	}

	for _, h := range handlers {
		if err := h(ctx, payload); err != nil {
			return fmt.Errorf("handler failed for %s: %w", eventType, err)
		}
	}
	return nil
}
