package dedup

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"go-api/internal/application/messaging"
	"go-api/internal/application/registry"
	"go-api/internal/domain/port"

	"github.com/google/uuid"
)

type memProcessedRepo struct {
	seen   map[string]struct{}
	unmark int
}

func (m *memProcessedRepo) MarkProcessed(_ context.Context, eventID, handlerName string) (bool, error) {
	key := eventID + "\x00" + handlerName
	if m.seen == nil {
		m.seen = map[string]struct{}{}
	}
	if _, ok := m.seen[key]; ok {
		return false, nil
	}
	m.seen[key] = struct{}{}
	return true, nil
}

func (m *memProcessedRepo) UnmarkProcessed(_ context.Context, eventID, handlerName string) error {
	key := eventID + "\x00" + handlerName
	delete(m.seen, key)
	m.unmark++
	return nil
}

var _ port.ProcessedEventRepository = (*memProcessedRepo)(nil)
var _ processedEventReleaser = (*memProcessedRepo)(nil)

func TestWith_PlainError_UnmarksAndRerunsHandler(t *testing.T) {
	repo := &memProcessedRepo{}
	eventID := uuid.New().String()
	payload, err := json.Marshal(eventIDPayload{EventID: eventID})
	if err != nil {
		t.Fatal(err)
	}

	calls := 0
	next := registry.EventHandler(func(context.Context, []byte) error {
		calls++
		if calls == 1 {
			return errors.New("transient failure")
		}
		return nil
	})

	wrapped := With(repo, "test-handler", next)
	ctx := context.Background()

	if err := wrapped(ctx, payload); err == nil {
		t.Fatal("expected first call error")
	}
	if repo.unmark != 1 {
		t.Fatalf("unmark calls=%d want 1", repo.unmark)
	}
	if err := wrapped(ctx, payload); err != nil {
		t.Fatalf("second call: %v", err)
	}
	if calls != 2 {
		t.Fatalf("handler calls=%d want 2", calls)
	}
}

func TestWith_NonRetryableError_DoesNotUnmark(t *testing.T) {
	repo := &memProcessedRepo{}
	eventID := uuid.New().String()
	payload, err := json.Marshal(eventIDPayload{EventID: eventID})
	if err != nil {
		t.Fatal(err)
	}

	calls := 0
	next := registry.EventHandler(func(context.Context, []byte) error {
		calls++
		return messaging.NonRetryable(errors.New("poison"))
	})

	wrapped := With(repo, "test-handler", next)
	ctx := context.Background()

	if err := wrapped(ctx, payload); err == nil {
		t.Fatal("expected error")
	}
	if repo.unmark != 0 {
		t.Fatalf("unmark calls=%d want 0", repo.unmark)
	}
	if err := wrapped(ctx, payload); err != nil {
		t.Fatalf("redelivery: %v", err)
	}
	if calls != 1 {
		t.Fatalf("handler calls=%d want 1 (deduped)", calls)
	}
}
