package llmartifact

import (
	"encoding/json"
	"time"

	"go-api/internal/domain/port"

	"github.com/google/uuid"
)

type Artifact struct {
	ID          uuid.UUID
	MediaFileID uuid.UUID
	Kind        string
	Payload     json.RawMessage
	Provider    *string
	CreatedAt   time.Time
}

func New(clk port.Clock, mediaFileID uuid.UUID, kind string, payload json.RawMessage, provider *string) *Artifact {
	return &Artifact{
		ID:          uuid.New(),
		MediaFileID: mediaFileID,
		Kind:        kind,
		Payload:     payload,
		Provider:    provider,
		CreatedAt:   clk.Now().UTC(),
	}
}
