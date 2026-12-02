package subtitlestyle

import (
	"encoding/json"
	"time"

	"go-api/internal/domain/port"

	"github.com/google/uuid"
)

// Style is a reusable karaoke subtitle look.
type Style struct {
	ID             uuid.UUID
	OwnerUserID    uuid.UUID
	Name           string
	FontFamily     *string
	FontSize       *int
	BaseColor      *string
	HighlightColor *string
	OutlineColor   *string
	OutlineSize    *int
	WordsPerLine   *int
	Position       *string
	Uppercase      bool
	Settings       json.RawMessage
	CreatedAt      time.Time
}

func New(clk port.Clock, ownerUserID uuid.UUID, name string) *Style {
	return &Style{
		ID:          uuid.New(),
		OwnerUserID: ownerUserID,
		Name:        name,
		Uppercase:   true,
		Settings:    json.RawMessage(`{}`),
		CreatedAt:   clk.Now().UTC(),
	}
}
