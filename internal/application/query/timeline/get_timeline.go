package timeline

import (
	"context"

	mediacmd "go-api/internal/application/command/media"
	domainmedia "go-api/internal/domain/media"
	domaintimeline "go-api/internal/domain/timeline"

	"github.com/google/uuid"
)

type GetTimelineQuery struct {
	OwnerUserID uuid.UUID
	MediaID     uuid.UUID
}

type TimelineView struct {
	Timeline  *domaintimeline.Timeline
	Segments  []domaintimeline.Segment
	Decisions []domaintimeline.Decision
}

type GetTimelineHandler struct {
	repo  domaintimeline.ReadRepository
	media domainmedia.WriteRepository
}

func NewGetTimelineHandler(repo domaintimeline.ReadRepository, media domainmedia.WriteRepository) *GetTimelineHandler {
	return &GetTimelineHandler{repo: repo, media: media}
}

func (h *GetTimelineHandler) Handle(ctx context.Context, q GetTimelineQuery) (*TimelineView, error) {
	if _, err := mediacmd.RequireOwned(ctx, h.media, q.MediaID, q.OwnerUserID); err != nil {
		return nil, err
	}
	t, err := h.repo.FindHeadByMedia(ctx, q.MediaID)
	if err != nil {
		return nil, err
	}
	if t == nil {
		return nil, domaintimeline.ErrNotFound
	}
	segments, err := h.repo.ListSegments(ctx, t.ID)
	if err != nil {
		return nil, err
	}
	decisions, err := h.repo.ListDecisions(ctx, t.ID)
	if err != nil {
		return nil, err
	}
	return &TimelineView{Timeline: t, Segments: segments, Decisions: decisions}, nil
}
