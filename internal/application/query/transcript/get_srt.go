package transcript

import (
	"context"

	"go-api/internal/application/apperr"
	domaintranscript "go-api/internal/domain/transcript"
	"go-api/internal/domain/transcript/srt"

	"github.com/google/uuid"
)

type GetSRTQuery struct {
	MediaID uuid.UUID
}

type GetSRTHandler struct {
	repo domaintranscript.ReadRepository
}

func NewGetSRTHandler(repo domaintranscript.ReadRepository) *GetSRTHandler {
	return &GetSRTHandler{repo: repo}
}

func (h *GetSRTHandler) Handle(ctx context.Context, q GetSRTQuery) (string, error) {
	tr, err := h.repo.FindByMediaID(ctx, q.MediaID)
	if err != nil {
		return "", err
	}
	if tr == nil {
		return "", apperr.NotFound("Transcript not found")
	}
	words, err := h.repo.ListWords(ctx, tr.ID)
	if err != nil {
		return "", err
	}
	items := make([]srt.Word, 0, len(words))
	for _, w := range words {
		items = append(items, srt.Word{
			Text:          w.Text,
			SourceStartMs: w.SourceStartMs,
			SourceEndMs:   w.SourceEndMs,
		})
	}
	return srt.ToSRT(items), nil
}
