package render

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"go-api/internal/application/apperr"
	mediacmd "go-api/internal/application/command/media"
	domainmedia "go-api/internal/domain/media"
	domainrender "go-api/internal/domain/render"

	"github.com/google/uuid"
)

// CreateBatchCommand creates one render batch: optional master + N clips.
type CreateBatchCommand struct {
	OwnerUserID     uuid.UUID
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
		return nil, apperr.Invalid("includeMaster and/or clipIds required")
	}
	if cmd.MediaID == uuid.Nil {
		return nil, apperr.Invalid("mediaId is required")
	}
	if cmd.PresetID == uuid.Nil {
		return nil, apperr.Invalid("presetId is required")
	}
	if len(cmd.ClipIDs) > domainrender.MaxBatchClips {
		return nil, errors.New("at most 50 clipIds allowed per batch")
	}

	mediaFile, err := mediacmd.RequireOwned(ctx, h.create.media, cmd.MediaID, cmd.OwnerUserID)
	if err != nil {
		return nil, err
	}
	if !mediaFile.CanEnqueueRender() {
		return nil, mediacmd.ErrMediaNotReady
	}

	batch := domainrender.NewBatch(h.create.clock, cmd.MediaID)
	batch.Status = domainrender.StatusQueued
	now := time.Now().UTC()
	batch.StartedAt = &now
	if err := h.create.renders.SaveBatch(ctx, batch); err != nil {
		return nil, fmt.Errorf("create render batch: %w", err)
	}

	if err := mediacmd.ActivateStep(ctx, h.create.clock, h.create.media, cmd.MediaID, domainmedia.StepRender, now); err != nil {
		return nil, err
	}
	_ = mediacmd.MarkStepRunning(ctx, h.create.clock, h.create.media, cmd.MediaID, domainmedia.StepRender, now)

	clipPreset := cmd.PresetID
	if cmd.ClipPresetID != nil && *cmd.ClipPresetID != uuid.Nil {
		clipPreset = *cmd.ClipPresetID
	}

	enqueue := func(kind string, presetID uuid.UUID, clipID *uuid.UUID) error {
		_, err := h.create.Handle(ctx, CreateCommand{
			OwnerUserID:        cmd.OwnerUserID,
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
			_ = mediacmd.FailStep(ctx, h.create.clock, h.create.media, cmd.MediaID, domainmedia.StepRender, done, msg)
			_ = mediacmd.ReturnMediaToReadyIfIdle(ctx, h.create.clock, h.create.media, h.create.renders.HasInFlightByMedia, cmd.MediaID)
			return nil, err
		}
	}
	failedClipIDs := make([]uuid.UUID, 0)
	for i := range cmd.ClipIDs {
		id := cmd.ClipIDs[i]
		if err := enqueue(string(domainrender.KindClip), clipPreset, &id); err != nil {
			slog.Warn("render batch clip enqueue failed",
				"clip_id", id.String(),
				"media_id", cmd.MediaID.String(),
				"error", err,
			)
			failedClipIDs = append(failedClipIDs, id)
			continue
		}
	}
	batch.FailedClipIDs = failedClipIDs

	allOutputs, err := h.create.renders.ListOutputsByBatch(ctx, batch.ID)
	if err != nil {
		return nil, err
	}
	// Exclude rows left as failed after a PublishRenderJob error (Save happens first).
	outputs := make([]domainrender.Render, 0, len(allOutputs))
	for i := range allOutputs {
		if allOutputs[i].Status == domainrender.StatusFailed {
			continue
		}
		outputs = append(outputs, allOutputs[i])
	}
	if len(outputs) == 0 {
		msg := "failed to enqueue any encode"
		batch.Status = domainrender.StatusFailed
		batch.ErrorMessage = &msg
		done := time.Now().UTC()
		batch.CompletedAt = &done
		_ = h.create.renders.UpdateBatch(ctx, batch)
		_ = mediacmd.FailStep(ctx, h.create.clock, h.create.media, cmd.MediaID, domainmedia.StepRender, done, msg)
		_ = mediacmd.ReturnMediaToReadyIfIdle(ctx, h.create.clock, h.create.media, h.create.renders.HasInFlightByMedia, cmd.MediaID)
		return nil, errors.New(msg)
	}

	status, progress := domainrender.AggregateStatus(outputs)
	batch.Status = status
	batch.Progress = progress
	batch.Outputs = outputs
	_ = h.create.renders.UpdateBatch(ctx, batch)
	return batch, nil
}
