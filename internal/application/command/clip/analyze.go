package clip

import (
	"context"
	"time"

	"go-api/internal/application/apperr"
	mediacmd "go-api/internal/application/command/media"
	domainmedia "go-api/internal/domain/media"
	"go-api/internal/domain/port"

	"github.com/google/uuid"
)

type AnalyzeCommand struct {
	OwnerUserID uuid.UUID
	MediaID     uuid.UUID
}

type AnalyzeHandler struct {
	media domainmedia.WriteRepository
	jobs  port.JobPublisher
	clock port.Clock
}

func NewAnalyzeHandler(media domainmedia.WriteRepository, jobs port.JobPublisher, clock port.Clock) *AnalyzeHandler {
	return &AnalyzeHandler{media: media, jobs: jobs, clock: clock}
}

func (h *AnalyzeHandler) Handle(ctx context.Context, cmd AnalyzeCommand) error {
	m, err := mediacmd.RequireOwned(ctx, h.media, cmd.MediaID, cmd.OwnerUserID)
	if err != nil {
		return err
	}
	asset, err := h.media.GetAssetByKind(ctx, m.ID, domainmedia.AssetKindWords)
	if err != nil {
		return err
	}
	if asset == nil || asset.StorageKey == "" {
		return apperr.Conflict("words not ready")
	}
	now := time.Now().UTC()
	step, err := h.media.GetStep(ctx, m.ID, domainmedia.StepLLM)
	if err != nil {
		return err
	}
	if step == nil {
		step = domainmedia.NewProcessingStep(h.clock, m.ID, domainmedia.StepLLM)
		step.Status = domainmedia.StepStatusQueued
		step.QueuedAt = &now
		step.Attempt = 1
		if err := h.media.SaveStep(ctx, step); err != nil {
			return err
		}
	} else {
		step.Status = domainmedia.StepStatusQueued
		step.Progress = 0
		step.ErrorMessage = nil
		step.StartedAt = nil
		step.CompletedAt = nil
		step.QueuedAt = &now
		step.Attempt++
		if step.Attempt < 1 {
			step.Attempt = 1
		}
		if err := h.media.UpdateStep(ctx, step); err != nil {
			return err
		}
	}

	return h.jobs.PublishLLMJob(ctx, m.ID.String(), asset.StorageKey, port.LLMJobOptions{
		Language:       "",
		Tasks:          []string{"sponsors", "chapters", "viral"},
		SponsorsAction: string(domainmedia.DecisionRemove),
	})
}
