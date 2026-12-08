package media

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	domaindetection "go-api/internal/domain/detection"
	domainmedia "go-api/internal/domain/media"
	"go-api/internal/domain/port"

	"github.com/google/uuid"
)

type ApplySilenceResultCommand struct {
	MediaID               uuid.UUID
	Attempt               int
	DetectionsKey         string
	NoiseFloorDb          float64
	CalculatedThresholdDb float64
	Intervals             []domainmedia.SilenceInterval
}

type ApplySilenceResultHandler struct {
	tx         port.TxManager
	media      domainmedia.WriteRepository
	detections domaindetection.WriteRepository
	outbox     port.OutboxRepository
	clock      port.Clock
}

func NewApplySilenceResultHandler(
	tx port.TxManager,
	media domainmedia.WriteRepository,
	detections domaindetection.WriteRepository,
	outbox port.OutboxRepository,
	clock port.Clock,
) *ApplySilenceResultHandler {
	return &ApplySilenceResultHandler{tx: tx, media: media, detections: detections, outbox: outbox, clock: clock}
}

func (h *ApplySilenceResultHandler) Handle(ctx context.Context, cmd ApplySilenceResultCommand) error {
	now := time.Now().UTC()

	err := h.tx.WithinTx(ctx, func(txCtx context.Context) error {
		m, err := h.media.GetByIDForUpdate(txCtx, cmd.MediaID)
		if err != nil {
			return err
		}
		if m == nil {
			return domainmedia.ErrNotFound
		}

		step, err := h.media.GetStep(txCtx, m.ID, domainmedia.StepSilence)
		if err != nil {
			return err
		}
		if step != nil && cmd.Attempt > 0 && cmd.Attempt != EffectiveStepAttempt(step.Attempt) {
			return nil // stale job for an older attempt
		}
		if step != nil && step.Status == domainmedia.StepStatusCompleted &&
			(cmd.Attempt == 0 || cmd.Attempt == EffectiveStepAttempt(step.Attempt)) {
			return nil
		}
		if step != nil && (step.Status == domainmedia.StepStatusCancelled ||
			step.Status == domainmedia.StepStatusSkipped) {
			return nil
		}

		items := make([]*domaindetection.Detection, 0, len(cmd.Intervals))
		meta, _ := json.Marshal(map[string]any{
			"noiseFloorDb":          cmd.NoiseFloorDb,
			"calculatedThresholdDb": cmd.CalculatedThresholdDb,
			"detectionsKey":         cmd.DetectionsKey,
		})
		for _, iv := range cmd.Intervals {
			if iv.EndMs <= iv.StartMs {
				continue
			}
			d := domaindetection.New(h.clock, m.ID, domaindetection.KindSilence, iv.StartMs, iv.EndMs, "ffmpeg.silencedetect", meta)
			items = append(items, d)
		}

		m.RecordDetectionsUpdated(h.clock, string(domaindetection.KindSilence))
		if err := h.detections.DeleteByMediaAndKind(txCtx, m.ID, domaindetection.KindSilence); err != nil {
			return err
		}
		if err := h.detections.SaveMany(txCtx, items); err != nil {
			return err
		}
		if err := h.media.Update(txCtx, m); err != nil {
			return err
		}
		if err := completeStep(txCtx, h.clock, h.media, m.ID, domainmedia.StepSilence, now); err != nil {
			return err
		}
		return h.outbox.StoreEvents(txCtx, m.PullEvents())
	})
	if err != nil {
		return fmt.Errorf("apply silence result: %w", err)
	}
	return tryMarkMediaReady(ctx, h.tx, h.clock, h.media, h.outbox, cmd.MediaID)
}
