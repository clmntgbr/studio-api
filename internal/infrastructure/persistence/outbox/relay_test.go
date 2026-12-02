package outbox

import (
	"context"
	"sync"
	"testing"

	"go-api/internal/domain/event"
	"go-api/internal/domain/port"

	"github.com/google/uuid"
)

type stubOutbox struct {
	mu     sync.Mutex
	calls  int
	fn     func(port.OutboxMessage) error
}

func (s *stubOutbox) StoreEvents(context.Context, []event.DomainEvent) error { return nil }

func (s *stubOutbox) RelayBatch(ctx context.Context, limit int, fn func(port.OutboxMessage) error) error {
	s.mu.Lock()
	s.calls++
	s.fn = fn
	s.mu.Unlock()
	return fn(port.OutboxMessage{ID: uuid.New(), EventType: "test.created.v1"})
}

type stubPublisher struct {
	published int
}

func (s *stubPublisher) Publish(context.Context, port.EventEnvelope) error {
	s.published++
	return nil
}

func TestRelay_publishBatch_UsesRelayBatch(t *testing.T) {
	out := &stubOutbox{}
	pub := &stubPublisher{}
	r := NewRelay(out, pub, 0, 10)

	if err := r.publishBatch(context.Background()); err != nil {
		t.Fatalf("publishBatch: %v", err)
	}
	if out.calls != 1 {
		t.Fatalf("RelayBatch calls: got %d want 1", out.calls)
	}
	if pub.published != 1 {
		t.Fatalf("published: got %d want 1", pub.published)
	}
}