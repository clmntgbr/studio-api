package media

import (
	"context"
	"errors"
	"time"

	domainmedia "go-api/internal/domain/media"
	"go-api/internal/domain/port"

	"github.com/google/uuid"
)

type ApplyAudioResultCommand struct {
	MediaID          uuid.UUID
	AnalysisKey      string
	TranscriptionKey string
	MasterKey        string
}

type ApplyAudioResultHandler struct {
	tx     port.TxManager
	media  domainmedia.WriteRepository
	outbox port.OutboxRepository
	clock  port.Clock
}

func NewApplyAudioResultHandler(tx port.TxManager, media domainmedia.WriteRepository, outbox port.OutboxRepository, clock port.Clock) *ApplyAudioResultHandler {
	return &ApplyAudioResultHandler{tx: tx, media: media, outbox: outbox, clock: clock}
}

func (h *ApplyAudioResultHandler) Handle(ctx context.Context, cmd ApplyAudioResultCommand) error {
	if cmd.AnalysisKey == "" {
		return errors.New("analysisKey is required")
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

		step, err := h.media.GetStep(txCtx, m.ID, domainmedia.StepAudio)
		if err != nil {
			return err
		}
		if step != nil && step.Status == domainmedia.StepStatusCompleted {
			return nil
		}

		m.RecordAudioReady(h.clock, cmd.AnalysisKey, cmd.TranscriptionKey, cmd.MasterKey)
		if err := h.media.Update(txCtx, m); err != nil {
			return err
		}
		assets := []*domainmedia.Asset{
			domainmedia.NewAsset(h.clock, m.ID, domainmedia.AssetKindAnalysis, cmd.AnalysisKey, nil, nil),
			domainmedia.NewAsset(h.clock, m.ID, domainmedia.AssetKindTranscription, cmd.TranscriptionKey, nil, nil),
			domainmedia.NewAsset(h.clock, m.ID, domainmedia.AssetKindMaster, cmd.MasterKey, nil, nil),
		}
		for _, a := range assets {
			if a.StorageKey == "" {
				continue
			}
			if err := h.media.SaveAsset(txCtx, a); err != nil {
				return err
			}
		}
		if err := completeStep(txCtx, h.clock, h.media, m.ID, domainmedia.StepAudio, now); err != nil {
			return err
		}
		if err := queueStep(txCtx, h.clock, h.media, m.ID, domainmedia.StepWaveform, now); err != nil {
			return err
		}
		if err := queueStep(txCtx, h.clock, h.media, m.ID, domainmedia.StepSilence, now); err != nil {
			return err
		}
		if err := queueStep(txCtx, h.clock, h.media, m.ID, domainmedia.StepTranscribe, now); err != nil {
			return err
		}
		return h.outbox.StoreEvents(txCtx, m.PullEvents())
	})
	if err != nil {
		return err
	}
	return tryMarkMediaReady(ctx, h.tx, h.clock, h.media, h.outbox, cmd.MediaID)
}
