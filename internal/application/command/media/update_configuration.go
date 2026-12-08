package media

import (
	"context"
	"fmt"
	"strings"
	"time"

	"go-api/internal/application/apperr"
	domainmedia "go-api/internal/domain/media"
	"go-api/internal/domain/port"
	"go-api/internal/domain/render/mastersplit"

	"github.com/google/uuid"
)

type UpdateConfigurationCommand struct {
	OwnerUserID          uuid.UUID
	MediaID              uuid.UUID
	SilenceEnabled       *bool
	ThresholdMode        *string
	SilenceThresholdDB   *float64
	DetectionLevel       *string
	SilenceMinDurationMs *int
	PaddingBeforeMs      *int
	PaddingAfterMs       *int
	SpeechMinDurationMs  *int
	CutContextMs         *int
	FillersEnabled       *bool
	RepetitionsEnabled   *bool
	FalseStartsEnabled   *bool
	MasterSplit          *string // "" | parts:N | durationMs:N
	BurnSubtitles        *bool
	RenderMaster         *bool
	BlurFill             *bool
	OutputPresetID       *uuid.UUID
	ClearOutputPresetID  bool // explicit clear when client sends null preset
	SubtitleStyleID      *uuid.UUID
	ClearSubtitleStyleID bool
}

type UpdateConfigurationHandler struct {
	media domainmedia.WriteRepository
	clock port.Clock
}

func NewUpdateConfigurationHandler(media domainmedia.WriteRepository, clock port.Clock) *UpdateConfigurationHandler {
	return &UpdateConfigurationHandler{media: media, clock: clock}
}

func (h *UpdateConfigurationHandler) Handle(ctx context.Context, cmd UpdateConfigurationCommand) (*domainmedia.Configuration, error) {
	m, err := RequireOwned(ctx, h.media, cmd.MediaID, cmd.OwnerUserID)
	if err != nil {
		return nil, err
	}

	silenceTouch := cmd.SilenceEnabled != nil ||
		cmd.ThresholdMode != nil ||
		cmd.SilenceThresholdDB != nil ||
		cmd.DetectionLevel != nil ||
		cmd.SilenceMinDurationMs != nil ||
		cmd.PaddingBeforeMs != nil ||
		cmd.PaddingAfterMs != nil ||
		cmd.SpeechMinDurationMs != nil ||
		cmd.CutContextMs != nil ||
		cmd.FillersEnabled != nil ||
		cmd.RepetitionsEnabled != nil ||
		cmd.FalseStartsEnabled != nil
	outputTouch := cmd.MasterSplit != nil ||
		cmd.BurnSubtitles != nil ||
		cmd.RenderMaster != nil ||
		cmd.BlurFill != nil ||
		cmd.OutputPresetID != nil ||
		cmd.ClearOutputPresetID ||
		cmd.SubtitleStyleID != nil ||
		cmd.ClearSubtitleStyleID
	if silenceTouch && !m.Editable() {
		return nil, ErrMediaNotEditable
	}
	if outputTouch && !m.CanEnqueueRender() {
		return nil, ErrMediaNotReady
	}

	cfg, err := h.media.GetConfiguration(ctx, cmd.MediaID)
	if err != nil {
		return nil, err
	}
	if cfg == nil {
		cfg = domainmedia.DefaultConfiguration(h.clock, cmd.MediaID)
		if err := h.media.SaveConfiguration(ctx, cfg); err != nil {
			return nil, fmt.Errorf("create configuration: %w", err)
		}
	}

	if cmd.SilenceEnabled != nil {
		cfg.SilenceEnabled = *cmd.SilenceEnabled
	}
	if cmd.ThresholdMode != nil {
		mode := *cmd.ThresholdMode
		if mode != "auto" && mode != "manual" {
			return nil, apperr.Invalid("thresholdMode must be auto or manual")
		}
		cfg.ThresholdMode = mode
		if mode == "auto" {
			cfg.SilenceThresholdDB = nil
		}
	}
	if cmd.SilenceThresholdDB != nil {
		cfg.SilenceThresholdDB = cmd.SilenceThresholdDB
	}
	if cmd.DetectionLevel != nil {
		level := *cmd.DetectionLevel
		switch level {
		case "gentle", "standard", "aggressive", "very_aggressive":
			cfg.DetectionLevel = level
		default:
			return nil, apperr.Invalid("detectionLevel must be gentle, standard, aggressive or very_aggressive")
		}
	}
	if cmd.SilenceMinDurationMs != nil {
		cfg.SilenceMinDurationMs = *cmd.SilenceMinDurationMs
	}
	if cmd.PaddingBeforeMs != nil {
		cfg.PaddingBeforeMs = *cmd.PaddingBeforeMs
	}
	if cmd.PaddingAfterMs != nil {
		cfg.PaddingAfterMs = *cmd.PaddingAfterMs
	}
	if cmd.SpeechMinDurationMs != nil {
		cfg.SpeechMinDurationMs = *cmd.SpeechMinDurationMs
	}
	if cmd.CutContextMs != nil {
		if *cmd.CutContextMs < 0 {
			return nil, apperr.Invalid("cutContextMs must be >= 0")
		}
		cfg.CutContextMs = *cmd.CutContextMs
	}
	if cmd.FillersEnabled != nil {
		cfg.FillersEnabled = *cmd.FillersEnabled
	}
	if cmd.RepetitionsEnabled != nil {
		cfg.RepetitionsEnabled = *cmd.RepetitionsEnabled
	}
	if cmd.FalseStartsEnabled != nil {
		cfg.FalseStartsEnabled = *cmd.FalseStartsEnabled
	}
	// Product rule: sponsors/ads always removed; language always auto.
	cfg.SponsorsAction = domainmedia.DecisionRemove
	cfg.AdsAction = domainmedia.DecisionRemove
	cfg.Language = nil
	if cmd.MasterSplit != nil {
		raw := strings.TrimSpace(*cmd.MasterSplit)
		if _, err := mastersplit.Parse(raw); err != nil {
			return nil, apperr.Wrap(apperr.KindInvalid, err.Error(), err)
		}
		cfg.MasterSplit = raw
	}
	if cmd.BurnSubtitles != nil {
		cfg.BurnSubtitles = *cmd.BurnSubtitles
	}
	if cmd.RenderMaster != nil {
		cfg.RenderMaster = *cmd.RenderMaster
	}
	if cmd.BlurFill != nil {
		cfg.BlurFill = *cmd.BlurFill
	}
	if cmd.ClearOutputPresetID {
		cfg.OutputPresetID = nil
	} else if cmd.OutputPresetID != nil {
		id := *cmd.OutputPresetID
		cfg.OutputPresetID = &id
	}
	if cmd.ClearSubtitleStyleID {
		cfg.SubtitleStyleID = nil
	} else if cmd.SubtitleStyleID != nil {
		id := *cmd.SubtitleStyleID
		cfg.SubtitleStyleID = &id
	}
	cfg.UpdatedAt = time.Now().UTC()

	if err := h.media.UpdateConfiguration(ctx, cfg); err != nil {
		return nil, fmt.Errorf("update configuration: %w", err)
	}
	return cfg, nil
}
