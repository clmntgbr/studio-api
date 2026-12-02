package clip

import (
	"time"

	"go-api/internal/domain/port"

	"github.com/google/uuid"
)

type Clip struct {
	ID            uuid.UUID
	MediaFileID   uuid.UUID
	SourceStartMs int64
	SourceEndMs   int64
	Origin        string
	Score         *float64
	Hook          *string
	Reason        *string
	Title         *string
	Description   *string
	Hashtags      []string
	Selected      bool
	CreatedAt     time.Time
}

func New(clk port.Clock, mediaFileID uuid.UUID, startMs, endMs int64, origin string) *Clip {
	if origin == "" {
		origin = "llm"
	}
	return &Clip{
		ID:            uuid.New(),
		MediaFileID:   mediaFileID,
		SourceStartMs: startMs,
		SourceEndMs:   endMs,
		Origin:        origin,
		CreatedAt:     clk.Now().UTC(),
	}
}
