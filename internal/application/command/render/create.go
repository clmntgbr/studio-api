package render

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"go-api/internal/application/apperr"
	mediacmd "go-api/internal/application/command/media"
	timelinequery "go-api/internal/application/query/timeline"
	domainclip "go-api/internal/domain/clip"
	domainmedia "go-api/internal/domain/media"
	domainoutputpreset "go-api/internal/domain/outputpreset"
	"go-api/internal/domain/port"
	domainrender "go-api/internal/domain/render"
	"go-api/internal/domain/render/mastersplit"
	"go-api/internal/domain/render/renderplan"
	domaintimeline "go-api/internal/domain/timeline"
	"go-api/internal/domain/timeline/engine"

	"github.com/google/uuid"
)

type CreateCommand struct {
	OwnerUserID     uuid.UUID
	MediaID         uuid.UUID
	PresetID        uuid.UUID
	Kind            string
	SubtitleStyleID *uuid.UUID
	BurnSubtitles   bool // burn transcript captions (default style if SubtitleStyleID nil)
	ClipID          *uuid.UUID
	Force           bool // supersede any prior fingerprint (render again = full re-encode)
	// BatchID groups encodes from one Render click. Empty → create a 1-encode batch.
	BatchID uuid.UUID
	// SkipStepActivation avoids re-activating the render step for every encode in a batch.
	SkipStepActivation bool
}

type assBuilder interface {
	Handle(ctx context.Context, q timelinequery.GetSubtitlesQuery) (string, string, error)
}

type CreateHandler struct {
	renders      domainrender.WriteRepository
	timelines    domaintimeline.ReadRepository
	presets      domainoutputpreset.ReadRepository
	media        domainmedia.WriteRepository
	clips        domainclip.ReadRepository
	jobs         port.JobPublisher
	storage      port.ObjectStorage
	ass          assBuilder
	renderBucket string
	clock        port.Clock
}

func NewCreateHandler(
	renders domainrender.WriteRepository,
	timelines domaintimeline.ReadRepository,
	presets domainoutputpreset.ReadRepository,
	media domainmedia.WriteRepository,
	clips domainclip.ReadRepository,
	jobs port.JobPublisher,
	storage port.ObjectStorage,
	ass assBuilder,
	renderBucket string,
	clock port.Clock,
) *CreateHandler {
	return &CreateHandler{
		renders:      renders,
		timelines:    timelines,
		presets:      presets,
		media:        media,
		clips:        clips,
		jobs:         jobs,
		storage:      storage,
		ass:          ass,
		renderBucket: renderBucket,
		clock:        clock,
	}
}

func (h *CreateHandler) Handle(ctx context.Context, cmd CreateCommand) (*domainrender.Render, error) {
	kind := domainrender.Kind(cmd.Kind)
	if kind == "" {
		if cmd.ClipID != nil {
			kind = domainrender.KindClip
		} else {
			kind = domainrender.KindMaster
		}
	}
	switch kind {
	case domainrender.KindMaster, domainrender.KindClip, domainrender.KindCustom:
	case domainrender.KindAudio:
		return nil, apperr.Invalid("kind must be master, clip or custom (audio not supported yet)")
	default:
		return nil, apperr.Invalid("kind must be master, clip, audio or custom")
	}
	if kind == domainrender.KindClip && cmd.ClipID == nil {
		return nil, apperr.Invalid("clipId is required for kind clip")
	}

	batchID := cmd.BatchID
	if batchID == uuid.Nil {
		batch := domainrender.NewBatch(h.clock, cmd.MediaID)
		batch.Status = domainrender.StatusQueued
		now := time.Now().UTC()
		batch.StartedAt = &now
		if err := h.renders.SaveBatch(ctx, batch); err != nil {
			return nil, fmt.Errorf("create render batch: %w", err)
		}
		batchID = batch.ID
	}

	mediaFile, err := mediacmd.RequireOwned(ctx, h.media, cmd.MediaID, cmd.OwnerUserID)
	if err != nil {
		return nil, err
	}
	if !mediaFile.CanEnqueueRender() {
		return nil, mediacmd.ErrMediaNotReady
	}

	t, err := h.timelines.FindHeadByMedia(ctx, cmd.MediaID)
	if err != nil {
		return nil, err
	}
	if t == nil {
		return nil, domaintimeline.ErrNotFound
	}
	segments, err := h.timelines.ListSegments(ctx, t.ID)
	if err != nil {
		return nil, err
	}
	if len(segments) == 0 {
		return nil, apperr.NotFound("timeline has no segments")
	}

	preset, err := h.presets.FindByID(ctx, cmd.PresetID)
	if err != nil {
		return nil, err
	}
	if preset == nil {
		return nil, apperr.NotFound("output preset not found")
	}

	var clip *domainclip.Clip
	if cmd.ClipID != nil {
		if h.clips == nil {
			return nil, errors.New("clip repository is not configured")
		}
		clip, err = h.clips.FindByID(ctx, *cmd.ClipID)
		if err != nil {
			return nil, err
		}
		if clip == nil || clip.MediaFileID != cmd.MediaID {
			return nil, domainclip.ErrNotFound
		}
	}

	burnSubs := cmd.BurnSubtitles || cmd.SubtitleStyleID != nil
	masterSplit := ""
	blurFill := false
	if cfg, err := h.media.GetConfiguration(ctx, cmd.MediaID); err != nil {
		return nil, err
	} else if cfg != nil {
		blurFill = cfg.BlurFill
		if kind == domainrender.KindMaster {
			masterSplit = strings.TrimSpace(cfg.MasterSplit)
			if _, err := mastersplit.Parse(masterSplit); err != nil {
				return nil, apperr.Wrap(apperr.KindInvalid, err.Error(), err)
			}
		}
	}
	cropMode := EffectiveCropMode(preset.CropMode, preset.Width, preset.Height, preset.AspectRatio, blurFill)
	fp := renderplan.Fingerprint(t.ID, preset.ID, cmd.SubtitleStyleID, cmd.ClipID, string(kind), cropMode, burnSubs, masterSplit)
	if existing, err := h.renders.FindByFingerprint(ctx, cmd.MediaID, fp); err != nil {
		return nil, err
	} else if existing != nil {
		reuse := !cmd.Force && (existing.Status == domainrender.StatusQueued ||
			existing.Status == domainrender.StatusRunning ||
			existing.Status == domainrender.StatusCompleted ||
			existing.Status == domainrender.StatusPending)
		if reuse {
			if existing.Status == domainrender.StatusQueued ||
				existing.Status == domainrender.StatusRunning ||
				existing.Status == domainrender.StatusPending {
				if err := mediacmd.MarkMediaRendering(ctx, h.clock, h.media, cmd.MediaID); err != nil {
					return nil, err
				}
			}
			return existing, nil
		}
		// fingerprint is varchar(64); keep superseded marker short and unique.
		existing.Fingerprint = "s-" + existing.ID.String()
		if err := h.renders.Update(ctx, existing); err != nil {
			return nil, fmt.Errorf("supersede previous render: %w", err)
		}
	}

	workSegs := segments
	if clip != nil {
		window := engine.ContinuousClip(clip.MediaFileID, clip.SourceStartMs, clip.SourceEndMs)
		if len(window) == 0 {
			return nil, apperr.NotFound("clip has no overlapping timeline segments")
		}
		workSegs = make([]domaintimeline.Segment, 0, len(window))
		for _, s := range window {
			workSegs = append(workSegs, domaintimeline.Segment{
				MediaFileID:   s.MediaFileID,
				SourceStartMs: s.SourceStartMs,
				SourceEndMs:   s.SourceEndMs,
				OutputStartMs: s.OutputStartMs,
				OutputEndMs:   s.OutputEndMs,
			})
		}
	}

	var cropPathKey *string
	for _, s := range workSegs {
		m, err := h.media.GetByID(ctx, s.MediaFileID)
		if err != nil {
			return nil, err
		}
		if m == nil || m.StorageKey == nil || *m.StorageKey == "" {
			return nil, apperr.NotFound("media source not ready")
		}
		if cropPathKey == nil && (preset.CropMode == "face_track" || preset.CropMode == "speaker_track") {
			if asset, err := h.media.GetAssetByKind(ctx, m.ID, domainmedia.AssetKindCropPath); err == nil && asset != nil && asset.StorageKey != "" {
				key := asset.StorageKey
				cropPathKey = &key
			}
		}
	}

	needsTrack := preset.CropMode == "face_track" || preset.CropMode == "speaker_track"
	if needsTrack && cropPathKey == nil {
		firstMediaID := workSegs[0].MediaFileID
		proxyAsset, err := h.media.GetAssetByKind(ctx, firstMediaID, domainmedia.AssetKindProxy)
		if err != nil {
			return nil, err
		}
		if proxyAsset == nil || proxyAsset.StorageKey == "" {
			return nil, apperr.NotFound("proxy not ready for reframe")
		}

		renderID := uuid.New()
		markerPlan, err := json.Marshal(map[string]any{
			"awaitingReframe": true,
			"mediaId":         firstMediaID.String(),
			"burnSubtitles":   burnSubs,
			"masterSplit":     masterSplit,
		})
		if err != nil {
			return nil, err
		}

		r := domainrender.New(h.clock, cmd.MediaID, t.ID, preset.ID, kind, fp, markerPlan)
		r.ID = renderID
		r.BatchID = batchID
		r.SubtitleStyleID = cmd.SubtitleStyleID
		r.ClipID = cmd.ClipID
		r.Status = domainrender.StatusPending

		if err := h.renders.Save(ctx, r); err != nil {
			return nil, fmt.Errorf("create render: %w", err)
		}
		if err := mediacmd.MarkMediaRendering(ctx, h.clock, h.media, cmd.MediaID); err != nil {
			return nil, err
		}
		now := time.Now().UTC()
		if !cmd.SkipStepActivation {
			if err := mediacmd.ActivateStep(ctx, h.clock, h.media, cmd.MediaID, domainmedia.StepRender, now); err != nil {
				r.Status = domainrender.StatusFailed
				msg := "failed to queue render step"
				r.ErrorMessage = &msg
				_ = h.renders.Update(ctx, r)
				_ = mediacmd.ReturnMediaToReadyIfIdle(ctx, h.clock, h.media, h.renders.HasInFlightByMedia, cmd.MediaID)
				return nil, err
			}
			_ = mediacmd.MarkStepRunning(ctx, h.clock, h.media, cmd.MediaID, domainmedia.StepRender, now)
		}
		if err := mediacmd.QueueStep(ctx, h.clock, h.media, firstMediaID, domainmedia.StepReframe, now); err != nil {
			r.Status = domainrender.StatusFailed
			msg := "failed to queue reframe"
			r.ErrorMessage = &msg
			_ = h.renders.Update(ctx, r)
			_ = mediacmd.ReturnMediaToReadyIfIdle(ctx, h.clock, h.media, h.renders.HasInFlightByMedia, cmd.MediaID)
			return nil, err
		}
		if err := h.jobs.PublishReframeJob(ctx, firstMediaID.String(), proxyAsset.StorageKey, preset.Width, preset.Height); err != nil {
			r.Status = domainrender.StatusFailed
			msg := "failed to enqueue reframe"
			r.ErrorMessage = &msg
			_ = h.renders.Update(ctx, r)
			_ = mediacmd.ReturnMediaToReadyIfIdle(ctx, h.clock, h.media, h.renders.HasInFlightByMedia, cmd.MediaID)
			return nil, fmt.Errorf("enqueue reframe: %w", err)
		}
		return r, nil
	}

	renderID := uuid.New()
	rawPlan, err := buildQueuedPlan(ctx, queuedPlanDeps{
		timelines:    h.timelines,
		presets:      h.presets,
		media:        h.media,
		clips:        h.clips,
		ass:          h.ass,
		storage:      h.storage,
		renderBucket: h.renderBucket,
	}, queuedPlanRequest{
		MediaID:         cmd.MediaID,
		RenderID:        renderID,
		TimelineID:      t.ID,
		PresetID:        cmd.PresetID,
		Kind:            kind,
		SubtitleStyleID: cmd.SubtitleStyleID,
		BurnSubtitles:   burnSubs,
		ClipID:          cmd.ClipID,
		MasterSplit:     masterSplit,
		BlurFill:        blurFill,
	})
	if err != nil {
		return nil, err
	}

	r := domainrender.New(h.clock, cmd.MediaID, t.ID, preset.ID, kind, fp, rawPlan)
	r.ID = renderID
	r.BatchID = batchID
	r.SubtitleStyleID = cmd.SubtitleStyleID
	r.ClipID = cmd.ClipID
	r.Status = domainrender.StatusQueued
	now := time.Now().UTC()
	r.StartedAt = nil
	_ = now

	if err := h.renders.Save(ctx, r); err != nil {
		return nil, fmt.Errorf("create render: %w", err)
	}
	if err := mediacmd.MarkMediaRendering(ctx, h.clock, h.media, cmd.MediaID); err != nil {
		return nil, err
	}
	nowActivate := time.Now().UTC()
	if !cmd.SkipStepActivation {
		if err := mediacmd.ActivateStep(ctx, h.clock, h.media, cmd.MediaID, domainmedia.StepRender, nowActivate); err != nil {
			r.Status = domainrender.StatusFailed
			msg := "failed to queue render step"
			r.ErrorMessage = &msg
			_ = h.renders.Update(ctx, r)
			_ = mediacmd.ReturnMediaToReadyIfIdle(ctx, h.clock, h.media, h.renders.HasInFlightByMedia, cmd.MediaID)
			return nil, err
		}
		_ = mediacmd.MarkStepRunning(ctx, h.clock, h.media, cmd.MediaID, domainmedia.StepRender, nowActivate)
	}
	if err := h.jobs.PublishRenderJob(ctx, r.ID.String(), rawPlan); err != nil {
		r.Status = domainrender.StatusFailed
		msg := "failed to enqueue render"
		r.ErrorMessage = &msg
		_ = h.renders.Update(ctx, r)
		_ = mediacmd.FailStep(ctx, h.clock, h.media, cmd.MediaID, domainmedia.StepRender, time.Now().UTC(), msg)
		_ = mediacmd.ReturnMediaToReadyIfIdle(ctx, h.clock, h.media, h.renders.HasInFlightByMedia, cmd.MediaID)
		return nil, fmt.Errorf("enqueue render: %w", err)
	}
	return r, nil
}
