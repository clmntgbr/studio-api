package media

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	domainmedia "go-api/internal/domain/media"
	"go-api/internal/domain/port"

	"github.com/google/uuid"
)

type ApplyReframeResultCommand struct {
	MediaID     uuid.UUID
	CropPathKey string
	SampleCount int
	Detector    string
}

type deferredRenderKickoff interface {
	Handle(ctx context.Context, mediaID uuid.UUID) error
}

type ApplyReframeResultHandler struct {
	tx      port.TxManager
	media   domainmedia.WriteRepository
	kickoff deferredRenderKickoff
	clock   port.Clock
}

func NewApplyReframeResultHandler(tx port.TxManager, media domainmedia.WriteRepository, kickoff deferredRenderKickoff, clock port.Clock) *ApplyReframeResultHandler {
	return &ApplyReframeResultHandler{tx: tx, media: media, kickoff: kickoff, clock: clock}
}

func (h *ApplyReframeResultHandler) Handle(ctx context.Context, cmd ApplyReframeResultCommand) error {
	if cmd.CropPathKey == "" {
		return errors.New("cropPathKey is required")
	}
	now := time.Now().UTC()
	meta, _ := json.Marshal(map[string]any{
		"sampleCount": cmd.SampleCount,
		"detector":    cmd.Detector,
	})

	err := h.tx.WithinTx(ctx, func(txCtx context.Context) error {
		m, err := h.media.GetByIDForUpdate(txCtx, cmd.MediaID)
		if err != nil {
			return err
		}
		if m == nil {
			return domainmedia.ErrNotFound
		}

		step, err := h.media.GetStep(txCtx, m.ID, domainmedia.StepReframe)
		if err != nil {
			return err
		}
		if step != nil && step.Status == domainmedia.StepStatusCompleted {
			return nil
		}
		if err := h.media.SaveAsset(txCtx, domainmedia.NewAsset(h.clock, m.ID, domainmedia.AssetKindCropPath, cmd.CropPathKey, nil, meta)); err != nil {
			return err
		}
		return CompleteStep(txCtx, h.clock, h.media, m.ID, domainmedia.StepReframe, now)
	})
	if err != nil {
		return err
	}
	// Always kick off after crop is available — including RabbitMQ retries when the
	// reframe step is already completed (kickoff is idempotent for non-pending rows).
	if h.kickoff != nil {
		return h.kickoff.Handle(ctx, cmd.MediaID)
	}
	return nil
}
