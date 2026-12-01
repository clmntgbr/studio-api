package render

import (
	"context"
	"errors"
	"time"

	mediacmd "go-api/internal/application/command/media"
	domainmedia "go-api/internal/domain/media"
	domainrender "go-api/internal/domain/render"

	"github.com/google/uuid"
)

// CreateBatchCommand creates one render batch: optional master + N clips.
type CreateBatchCommand struct {
	MediaID         uuid.UUID
	PresetID        uuid.UUID
	ClipPresetID    *uuid.UUID // defaults to PresetID when nil
	SubtitleStyleID *uuid.UUID
	BurnSubtitles   bool
	Force           bool
	IncludeMaster   bool
	ClipIDs         []uuid.UUID
}

type CreateBatchHandler struct {
	create *CreateHandler
}

func NewCreateBatchHandler(create *CreateHandler) *CreateBatchHandler {
	return &CreateBatchHandler{create: create}
}

func (h *CreateBatchHandler) Handle(ctx context.Context, cmd CreateBatchCommand) (*domainrender.Batch, error) {
	if !cmd.IncludeMaster && len(cmd.ClipIDs) == 0 {
		return nil, errors.New("includeMaster and/or clipIds required")
	}
	if cmd.MediaID == uuid.Nil {
		return nil, errors.New("mediaId is required")
	}
	if cmd.PresetID == uuid.Nil {
		return nil, errors.New("presetId is required")
	}

	mediaFile, err := h.create.media.GetByID(ctx, cmd.MediaID)
	if err != nil {
		return nil, err
	}
	if mediaFile == nil {
		return nil, errors.New("media not found")
	}
	if !mediaFile.CanEnqueueRender() {
		return nil, mediacmd.ErrMediaNotReady
	}

	batch := domainrender.NewBatch(cmd.MediaID)
	batch.Status = domainrender.StatusQueued
	now := time.Now().UTC()
	batch.StartedAt = &now
	if err := h.create.renders.SaveBatch(ctx, batch); err != nil {
		return nil, errors.New("failed to create render batch")
	}

	if err := mediacmd.ActivateStep(ctx, h.create.media, cmd.MediaID, domainmedia.StepRender, now); err != nil {
		return nil, err
	}
	_ = mediacmd.MarkStepRunning(ctx, h.create.media, cmd.MediaID, domainmedia.StepRender, now)

	clipPreset := cmd.PresetID
	if cmd.ClipPresetID != nil && *cmd.ClipPresetID != uuid.Nil {
		clipPreset = *cmd.ClipPresetID
	}

	enqueue := func(kind string, presetID uuid.UUID, clipID *uuid.UUID) error {
		_, err := h.create.Handle(ctx, CreateCommand{
			MediaID:            cmd.MediaID,
			PresetID:           presetID,
			Kind:               kind,
			SubtitleStyleID:    cmd.SubtitleStyleID,
			BurnSubtitles:      cmd.BurnSubtitles,
			ClipID:             clipID,
			Force:              cmd.Force,
			BatchID:            batch.ID,
			SkipStepActivation: true,
		})
		return err
	}

	if cmd.IncludeMaster {
		if err := enqueue(string(domainrender.KindMaster), cmd.PresetID, nil); err != nil {
			msg := err.Error()
			batch.Status = domainrender.StatusFailed
			batch.ErrorMessage = &msg
			done := time.Now().UTC()
			batch.CompletedAt = &done
			_ = h.create.renders.UpdateBatch(ctx, batch)
			_ = mediacmd.FailStep(ctx, h.create.media, cmd.MediaID, domainmedia.StepRender, done, msg)
			_ = mediacmd.ReturnMediaToReadyIfIdle(ctx, h.create.media, h.create.renders.HasInFlightByMedia, cmd.MediaID)
			return nil, err
		}
	}
	for i := range cmd.ClipIDs {
		id := cmd.ClipIDs[i]
		if err := enqueue(string(domainrender.KindClip), clipPreset, &id); err != nil {
			// Keep successful encodes; mark batch from aggregate below.
			continue
		}
	}

	outputs, err := h.create.renders.ListOutputsByBatch(ctx, batch.ID)
	if err != nil {
		return nil, err
	}
	if len(outputs) == 0 {
		msg := "failed to enqueue any encode"
		batch.Status = domainrender.StatusFailed
		batch.ErrorMessage = &msg
		done := time.Now().UTC()
		batch.CompletedAt = &done
		_ = h.create.renders.UpdateBatch(ctx, batch)
		_ = mediacmd.FailStep(ctx, h.create.media, cmd.MediaID, domainmedia.StepRender, done, msg)
		_ = mediacmd.ReturnMediaToReadyIfIdle(ctx, h.create.media, h.create.renders.HasInFlightByMedia, cmd.MediaID)
		return nil, errors.New(msg)
	}

	status, progress := domainrender.AggregateStatus(outputs)
	batch.Status = status
	batch.Progress = progress
	batch.Outputs = outputs
	_ = h.create.renders.UpdateBatch(ctx, batch)
	return batch, nil
}
