package detection

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	mediacmd "go-api/internal/application/command/media"
	domainclip "go-api/internal/domain/clip"
	domaindetection "go-api/internal/domain/detection"
	domainllmartifact "go-api/internal/domain/llmartifact"
	domainmedia "go-api/internal/domain/media"
	"go-api/internal/domain/port"

	"github.com/google/uuid"
)

type LLMSponsorInterval struct {
	SourceStartMs int64
	SourceEndMs   int64
	FirstWord     *int
	LastWord      *int
	Confidence    *float64
	Reason        string
}

type LLMChapter struct {
	Title         string `json:"title"`
	SourceStartMs int64  `json:"sourceStartMs"`
	SourceEndMs   int64  `json:"sourceEndMs"`
}

type LLMClipCandidate struct {
	SourceStartMs int64
	SourceEndMs   int64
	Score         *float64
	Hook          string
	Reason        string
	Title         string
	Description   string
	Hashtags      []string
}

type ApplyLLMResultCommand struct {
	MediaID      uuid.UUID
	ArtifactsKey string
	Provider     string
	Sponsors     []LLMSponsorInterval
	Chapters     []LLMChapter
	Clips        []LLMClipCandidate
}

type ApplyLLMResultHandler struct {
	tx         port.TxManager
	media      domainmedia.WriteRepository
	detections domaindetection.WriteRepository
	artifacts  domainllmartifact.WriteRepository
	clips      domainclip.WriteRepository
	outbox     port.OutboxRepository
	clock      port.Clock
}

func NewApplyLLMResultHandler(
	tx port.TxManager,
	media domainmedia.WriteRepository,
	detections domaindetection.WriteRepository,
	artifacts domainllmartifact.WriteRepository,
	clips domainclip.WriteRepository,
	outbox port.OutboxRepository,
	clock port.Clock,
) *ApplyLLMResultHandler {
	return &ApplyLLMResultHandler{
		tx:         tx,
		media:      media,
		detections: detections,
		artifacts:  artifacts,
		clips:      clips,
		outbox:     outbox,
		clock:      clock,
	}
}

func (h *ApplyLLMResultHandler) Handle(ctx context.Context, cmd ApplyLLMResultCommand) error {
	detector := "llm.sponsor@1"
	if cmd.Provider != "" {
		detector = "llm.sponsor@" + cmd.Provider
	}
	now := time.Now().UTC()
	provider := cmd.Provider
	if provider == "" {
		provider = "unknown"
	}

	err := h.tx.WithinTx(ctx, func(txCtx context.Context) error {
		m, err := h.media.GetByIDForUpdate(txCtx, cmd.MediaID)
		if err != nil {
			return err
		}
		if m == nil {
			return domainmedia.ErrNotFound
		}
		step, err := h.media.GetStep(txCtx, m.ID, domainmedia.StepLLM)
		if err != nil {
			return err
		}
		if step != nil && step.Status == domainmedia.StepStatusCompleted {
			return nil
		}

		sponsorItems := make([]*domaindetection.Detection, 0, len(cmd.Sponsors))
		for _, iv := range cmd.Sponsors {
			if iv.SourceEndMs <= iv.SourceStartMs {
				continue
			}
			payload, _ := json.Marshal(map[string]any{
				"reason":       iv.Reason,
				"artifactsKey": cmd.ArtifactsKey,
			})
			d := domaindetection.New(h.clock, m.ID, domaindetection.KindSponsor, iv.SourceStartMs, iv.SourceEndMs, detector, payload)
			d.FirstWordIndex = iv.FirstWord
			d.LastWordIndex = iv.LastWord
			d.Confidence = iv.Confidence
			sponsorItems = append(sponsorItems, d)
		}

		chaptersPayload, _ := json.Marshal(map[string]any{
			"chapters":     cmd.Chapters,
			"artifactsKey": cmd.ArtifactsKey,
		})
		chapterArtifact := domainllmartifact.New(h.clock, m.ID, "chapters", chaptersPayload, &provider)

		// Clips the user checked survive a re-analysis; new candidates that
		// mostly repeat one of them are dropped instead of duplicating it.
		keptClips, err := h.clips.ListSelectedByMediaAndOrigin(txCtx, m.ID, "llm")
		if err != nil {
			return err
		}
		clipItems := make([]*domainclip.Clip, 0, len(cmd.Clips))
		for _, c := range cmd.Clips {
			if c.SourceEndMs <= c.SourceStartMs {
				continue
			}
			if overlapsKeptClip(keptClips, c.SourceStartMs, c.SourceEndMs) {
				continue
			}
			clip := domainclip.New(h.clock, m.ID, c.SourceStartMs, c.SourceEndMs, "llm")
			clip.Score = c.Score
			if c.Hook != "" {
				h := c.Hook
				clip.Hook = &h
			}
			if c.Reason != "" {
				r := c.Reason
				clip.Reason = &r
			}
			if c.Title != "" {
				t := c.Title
				clip.Title = &t
			}
			if c.Description != "" {
				d := c.Description
				clip.Description = &d
			}
			if len(c.Hashtags) > 0 {
				clip.Hashtags = append([]string(nil), c.Hashtags...)
			}
			clipItems = append(clipItems, clip)
		}

		m.RecordDetectionsUpdated(h.clock, "sponsor")
		if err := h.detections.DeleteByMediaAndKind(txCtx, m.ID, domaindetection.KindSponsor); err != nil {
			return err
		}
		if err := h.detections.SaveMany(txCtx, sponsorItems); err != nil {
			return err
		}
		if err := h.artifacts.DeleteByMediaAndKind(txCtx, m.ID, "chapters"); err != nil {
			return err
		}
		if err := h.artifacts.Save(txCtx, chapterArtifact); err != nil {
			return err
		}
		if err := h.clips.DeleteUnselectedByMediaAndOrigin(txCtx, m.ID, "llm"); err != nil {
			return err
		}
		for _, c := range clipItems {
			if err := h.clips.Save(txCtx, c); err != nil {
				return err
			}
		}
		if err := h.media.Update(txCtx, m); err != nil {
			return err
		}
		if err := mediacmd.CompleteStep(txCtx, h.clock, h.media, m.ID, domainmedia.StepLLM, now); err != nil {
			return err
		}
		return h.outbox.StoreEvents(txCtx, m.PullEvents())
	})
	if err != nil {
		return fmt.Errorf("apply llm result: %w", err)
	}
	return mediacmd.TryMarkMediaReady(ctx, h.tx, h.clock, h.media, h.outbox, cmd.MediaID)
}

// keptClipOverlapShare: a candidate covering at least this share of the
// shorter range repeats a kept clip.
const keptClipOverlapShare = 0.5

func overlapsKeptClip(kept []domainclip.Clip, startMs, endMs int64) bool {
	for _, k := range kept {
		overlap := min(endMs, k.SourceEndMs) - max(startMs, k.SourceStartMs)
		shorter := min(endMs-startMs, k.SourceEndMs-k.SourceStartMs)
		if overlap > 0 && shorter > 0 && float64(overlap) >= keptClipOverlapShare*float64(shorter) {
			return true
		}
	}
	return false
}
