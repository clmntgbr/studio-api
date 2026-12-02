package realtime

import (
	"context"
	"errors"
	"testing"

	"go-api/internal/domain/port"

	"github.com/google/uuid"
)

type failingPublisher struct{}

func (failingPublisher) PublishToUser(context.Context, uuid.UUID, string, any) error {
	return errors.New("centrifugo down")
}

func (failingPublisher) PublishToMedia(context.Context, uuid.UUID, string, any) error {
	return errors.New("centrifugo down")
}

var _ port.RealtimePublisher = failingPublisher{}

func TestPublisher_PublishFailureDoesNotFailHandler(t *testing.T) {
	p := NewPublisher(failingPublisher{})
	userID := uuid.New().String()
	if err := p.ToUser(context.Background(), "media", "updated", userID, map[string]string{"id": "x"}); err != nil {
		t.Fatalf("ToUser err=%v", err)
	}
	if err := p.ToMedia(context.Background(), "render", "progress", uuid.New().String(), nil); err != nil {
		t.Fatalf("ToMedia err=%v", err)
	}
}
