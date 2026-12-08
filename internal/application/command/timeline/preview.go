package timeline

import (
	"context"

	"go-api/internal/application/apperr"
	mediacmd "go-api/internal/application/command/media"
	domaindetection "go-api/internal/domain/detection"
	domainmedia "go-api/internal/domain/media"
	"go-api/internal/domain/port"
	"go-api/internal/domain/timeline/engine"
	domaintranscript "go-api/internal/domain/transcript"

	"github.com/google/uuid"
)

type PreviewCommand struct {
	OwnerUserID uuid.UUID
	MediaID     uuid.UUID
}

type PreviewResult struct {
	Output engine.Output
}

type PreviewHandler struct {
	media       domainmedia.WriteRepository
	mediaRead   domainmedia.ReadRepository
	detections  domaindetection.ReadRepository
	transcripts domaintranscript.ReadRepository
	clock       port.Clock
}

func NewPreviewHandler(
	media domainmedia.WriteRepository,
	mediaRead domainmedia.ReadRepository,
	detections domaindetection.ReadRepository,
	transcripts domaintranscript.ReadRepository,
	clock port.Clock,
) *PreviewHandler {
	return &PreviewHandler{
		media:       media,
		mediaRead:   mediaRead,
		detections:  detections,
		transcripts: transcripts,
		clock:       clock,
	}
}

func (h *PreviewHandler) Handle(ctx context.Context, cmd PreviewCommand) (*PreviewResult, error) {
	if cmd.MediaID == uuid.Nil {
		return nil, apperr.Invalid("mediaId is required")
	}
	m, err := mediacmd.RequireOwned(ctx, h.media, cmd.MediaID, cmd.OwnerUserID)
	if err != nil {
		return nil, err
	}
	if !m.Editable() {
		return nil, mediacmd.ErrMediaNotEditable
	}
	out, err := buildForMedia(ctx, h.clock, h.media, h.detections, h.transcripts, m)
	if err != nil {
		return nil, err
	}
	return &PreviewResult{Output: out}, nil
}
