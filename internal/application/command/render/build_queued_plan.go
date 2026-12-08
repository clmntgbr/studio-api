package render

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"

	"go-api/internal/application/apperr"
	timelinequery "go-api/internal/application/query/timeline"
	domainclip "go-api/internal/domain/clip"
	domainmedia "go-api/internal/domain/media"
	domainoutputpreset "go-api/internal/domain/outputpreset"
	"go-api/internal/domain/port"
	domainrender "go-api/internal/domain/render"
	"go-api/internal/domain/render/renderplan"
	domaintimeline "go-api/internal/domain/timeline"
	"go-api/internal/domain/timeline/engine"

	"github.com/google/uuid"
)

type queuedPlanDeps struct {
	timelines    domaintimeline.ReadRepository
	presets      domainoutputpreset.ReadRepository
	media        domainmedia.WriteRepository
	clips        domainclip.ReadRepository
	ass          assBuilder
	storage      port.ObjectStorage
	renderBucket string
}

// QueuedPlanDeps wires dependencies for building a queued render plan (create + kickoff).
func QueuedPlanDeps(
	timelines domaintimeline.ReadRepository,
	presets domainoutputpreset.ReadRepository,
	media domainmedia.WriteRepository,
	clips domainclip.ReadRepository,
	ass assBuilder,
	storage port.ObjectStorage,
	renderBucket string,
) queuedPlanDeps {
	return queuedPlanDeps{
		timelines:    timelines,
		presets:      presets,
		media:        media,
		clips:        clips,
		ass:          ass,
		storage:      storage,
		renderBucket: renderBucket,
	}
}

type queuedPlanRequest struct {
	MediaID         uuid.UUID
	RenderID        uuid.UUID
	TimelineID      uuid.UUID
	PresetID        uuid.UUID
	Kind            domainrender.Kind
	SubtitleStyleID *uuid.UUID
	BurnSubtitles   bool
	ClipID          *uuid.UUID
	MasterSplit     string // parts:N | durationMs:N (master only)
	BlurFill        bool   // landscape letterbox → fit_blur
}

func buildQueuedPlan(ctx context.Context, d queuedPlanDeps, req queuedPlanRequest) (json.RawMessage, error) {
	segments, err := d.timelines.ListSegments(ctx, req.TimelineID)
	if err != nil {
		return nil, err
	}
	if len(segments) == 0 {
		return nil, apperr.NotFound("timeline has no segments")
	}

	preset, err := d.presets.FindByID(ctx, req.PresetID)
	if err != nil {
		return nil, err
	}
	if preset == nil {
		return nil, apperr.NotFound("output preset not found")
	}

	var clip *domainclip.Clip
	if req.ClipID != nil {
		if d.clips == nil {
			return nil, errors.New("clip repository is not configured")
		}
		clip, err = d.clips.FindByID(ctx, *req.ClipID)
		if err != nil {
			return nil, err
		}
		if clip == nil || clip.MediaFileID != req.MediaID {
			return nil, domainclip.ErrNotFound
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

	planSegs := make([]renderplan.Segment, 0, len(workSegs))
	var cropPathKey *string
	for _, s := range workSegs {
		m, err := d.media.GetByID(ctx, s.MediaFileID)
		if err != nil {
			return nil, err
		}
		if m == nil || m.StorageKey == nil || *m.StorageKey == "" {
			return nil, apperr.Conflict("media source not ready")
		}
		planSegs = append(planSegs, renderplan.Segment{
			MediaKey:   *m.StorageKey,
			SrcStartMs: s.SourceStartMs,
			SrcEndMs:   s.SourceEndMs,
		})
		if cropPathKey == nil && (preset.CropMode == "face_track" || preset.CropMode == "speaker_track") {
			if asset, err := d.media.GetAssetByKind(ctx, m.ID, domainmedia.AssetKindCropPath); err == nil && asset != nil && asset.StorageKey != "" {
				key := asset.StorageKey
				cropPathKey = &key
			}
		}
	}

	crf, ffmpegPreset, fadeMs := 20, "veryfast", 15
	hookMs := int64(3000)
	if len(preset.Settings) > 0 {
		var settings map[string]any
		_ = json.Unmarshal(preset.Settings, &settings)
		if v, ok := settings["crf"].(float64); ok {
			crf = int(v)
		}
		if v, ok := settings["preset"].(string); ok && v != "" {
			ffmpegPreset = v
		}
		if v, ok := settings["fadeMs"].(float64); ok {
			fadeMs = int(v)
		}
		if v, ok := settings["hookMs"].(float64); ok && v > 0 {
			hookMs = int64(v)
		}
	}
	fps := 30.0
	if preset.FPS != nil && *preset.FPS > 0 {
		fps = *preset.FPS
	}
	loudness := -14.0
	if preset.LoudnessLUFS != nil {
		loudness = *preset.LoudnessLUFS
	}

	outputKey := fmt.Sprintf("media/%s/renders/%s/out.mp4", req.MediaID.String(), req.RenderID.String())
	cropMode := EffectiveCropMode(preset.CropMode, preset.Width, preset.Height, preset.AspectRatio, req.BlurFill)

	plan := renderplan.Plan{
		RenderID: req.RenderID.String(),
		Kind:     string(req.Kind),
		Segments: planSegs,
		Crop:     renderplan.Crop{Mode: cropMode, PathKey: cropPathKey},
		Output: renderplan.Output{
			Width:  preset.Width,
			Height: preset.Height,
			FPS:    fps,
			Codec:  preset.VideoCodec,
			CRF:    crf,
			Preset: ffmpegPreset,
		},
		Audio: renderplan.Audio{
			Codec:        preset.AudioCodec,
			LoudnessLUFS: loudness,
			FadeMs:       fadeMs,
		},
		OutputKey:   outputKey,
		MasterSplit: req.MasterSplit,
	}

	if clip != nil && clip.Hook != nil && *clip.Hook != "" {
		end := hookMs
		if end <= 0 {
			end = 3000
		}
		plan.Overlays = append(plan.Overlays, renderplan.Overlay{
			Kind:    "headline",
			Text:    *clip.Hook,
			StartMs: 0,
			EndMs:   end,
		})
	}

	burnSubs := req.BurnSubtitles || req.SubtitleStyleID != nil
	if burnSubs && req.Kind != domainrender.KindAudio {
		if d.ass == nil || d.storage == nil {
			return nil, errors.New("subtitle burn-in is not configured")
		}
		q := timelinequery.GetSubtitlesQuery{
			MediaID:  req.MediaID,
			StyleID:  req.SubtitleStyleID, // nil → DefaultStyle
			Format:   "ass",
			PlayResX: preset.Width,
			PlayResY: preset.Height,
		}
		if clip != nil {
			mid := clip.MediaFileID
			start, end := clip.SourceStartMs, clip.SourceEndMs
			q.ClipMediaID = &mid
			q.ClipStartMs = &start
			q.ClipEndMs = &end
		}
		body, contentType, err := d.ass.Handle(ctx, q)
		if err != nil {
			return nil, err
		}
		assKey := fmt.Sprintf("media/%s/renders/%s/subs.ass", req.MediaID.String(), req.RenderID.String())
		if err := d.storage.PutObject(ctx, d.renderBucket, assKey, []byte(body), contentType); err != nil {
			return nil, fmt.Errorf("upload subtitle track: %w", err)
		}
		plan.Subtitles = &renderplan.Subtitles{
			ASSKey:   assKey,
			FontsDir: envOrFontsDir(),
		}
	}

	return plan.Marshal()
}

func envOrFontsDir() string {
	if v := os.Getenv("FONTS_DIR"); v != "" {
		return v
	}
	return "/usr/share/fonts/studio"
}
