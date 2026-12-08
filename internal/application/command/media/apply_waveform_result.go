package media

import (
	"context"
	"errors"
	"time"

	domainmedia "go-api/internal/domain/media"
	"go-api/internal/domain/port"

	"github.com/google/uuid"
)

type ApplyWaveformResultCommand struct {
	MediaID  uuid.UUID
	PeaksKey string
}

type ApplyWaveformResultHandler struct {
	tx     port.TxManager
	media  domainmedia.WriteRepository
	outbox port.OutboxRepository
	clock  port.Clock
}

func NewApplyWaveformResultHandler(tx port.TxManager, media domainmedia.WriteRepository, outbox port.OutboxRepository, clock port.Clock) *ApplyWaveformResultHandler {
	return &ApplyWaveformResultHandler{tx: tx, media: media, outbox: outbox, clock: clock}
}

func (h *ApplyWaveformResultHandler) Handle(ctx context.Context, cmd ApplyWaveformResultCommand) error {
	if cmd.PeaksKey == "" {
		return errors.New("peaksKey is required")
	}
	now := time.Now().UTC()

	err := h.tx.WithinTx(ctx, func(txCtx context.Context) error {
		m, err := h.media.GetByIDForUpdate(txCtx, cmd.MediaID)
		if err != nil {
			return err
		}
		if m == nil {
			return domainmedia.ErrNotFound
		}

		step, err := h.media.GetStep(txCtx, m.ID, domainmedia.StepWaveform)
		if err != nil {
			return err
		}
		if step != nil && step.Status == domainmedia.StepStatusCompleted {
			return nil
		}

		m.RecordWaveformReady(h.clock, cmd.PeaksKey)
		if err := h.media.Update(txCtx, m); err != nil {
			return err
		}
		if err := h.media.SaveAsset(txCtx, domainmedia.NewAsset(h.clock, m.ID, domainmedia.AssetKindPeaks, cmd.PeaksKey, nil, nil)); err != nil {
			return err
		}
		if err := completeStep(txCtx, h.clock, h.media, m.ID, domainmedia.StepWaveform, now); err != nil {
			return err
		}
		return h.outbox.StoreEvents(txCtx, m.PullEvents())
	})
	if err != nil {
		return err
	}
	return tryMarkMediaReady(ctx, h.tx, h.clock, h.media, h.outbox, cmd.MediaID)
}
