package studiojobs

import (
	"context"
	"fmt"
	"time"

	detectioncmd "go-api/internal/application/command/detection"
	mediacmd "go-api/internal/application/command/media"
	"go-api/internal/studio/envelope"

	"github.com/google/uuid"
)

// Results of the detection jobs: text, llm, scenes, reframe.

type textIntervalOut struct {
	Kind          string   `json:"kind"`
	SourceStartMs int64    `json:"sourceStartMs"`
	SourceEndMs   int64    `json:"sourceEndMs"`
	FirstWord     *int     `json:"firstWord"`
	LastWord      *int     `json:"lastWord"`
	Confidence    *float64 `json:"confidence"`
}

type textOutput struct {
	DetectionsKey string            `json:"detectionsKey"`
	Detector      string            `json:"detector"`
	Intervals     []textIntervalOut `json:"intervals"`
}

func (c *ResultsConsumer) onTextSucceeded(ctx context.Context, msg *envelope.Message) error {
	mediaID, err := uuid.Parse(msg.CorrelationID)
	if err != nil {
		return fmt.Errorf("invalid correlationId: %w", err)
	}
	out, err := decodeResult[textOutput](msg)
	if err != nil {
		return err
	}
	intervals := make([]detectioncmd.TextInterval, 0, len(out.Intervals))
	for _, iv := range out.Intervals {
		intervals = append(intervals, detectioncmd.TextInterval{
			Kind:          iv.Kind,
			SourceStartMs: iv.SourceStartMs,
			SourceEndMs:   iv.SourceEndMs,
			FirstWord:     iv.FirstWord,
			LastWord:      iv.LastWord,
			Confidence:    iv.Confidence,
		})
	}
	hCtx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	return c.applyText.Handle(hCtx, detectioncmd.ApplyTextResultCommand{
		MediaID:       mediaID,
		Attempt:       msg.Attempt,
		DetectionsKey: out.DetectionsKey,
		Detector:      out.Detector,
		Intervals:     intervals,
	})
}

type llmSponsorOut struct {
	SourceStartMs int64   `json:"sourceStartMs"`
	SourceEndMs   int64   `json:"sourceEndMs"`
	FirstWord     *int    `json:"firstWord"`
	LastWord      *int    `json:"lastWord"`
	Confidence    float64 `json:"confidence"`
	Reason        string  `json:"reason"`
}

type llmChapterOut struct {
	Title         string `json:"title"`
	SourceStartMs int64  `json:"sourceStartMs"`
	SourceEndMs   int64  `json:"sourceEndMs"`
}

type llmClipOut struct {
	SourceStartMs int64    `json:"sourceStartMs"`
	SourceEndMs   int64    `json:"sourceEndMs"`
	Score         float64  `json:"score"`
	Hook          string   `json:"hook"`
	Reason        string   `json:"reason"`
	Title         string   `json:"title"`
	Description   string   `json:"description"`
	Hashtags      []string `json:"hashtags"`
}

type llmOutput struct {
	ArtifactsKey string          `json:"artifactsKey"`
	Provider     string          `json:"provider"`
	Sponsors     []llmSponsorOut `json:"sponsors"`
	Chapters     []llmChapterOut `json:"chapters"`
	Clips        []llmClipOut    `json:"clips"`
}

func (c *ResultsConsumer) onLLMSucceeded(ctx context.Context, msg *envelope.Message) error {
	if c.applyLLM == nil {
		return nil
	}
	mediaID, err := uuid.Parse(msg.CorrelationID)
	if err != nil {
		return fmt.Errorf("invalid correlationId: %w", err)
	}
	out, err := decodeResult[llmOutput](msg)
	if err != nil {
		return err
	}
	sponsors := make([]detectioncmd.LLMSponsorInterval, 0, len(out.Sponsors))
	for _, s := range out.Sponsors {
		conf := s.Confidence
		sponsors = append(sponsors, detectioncmd.LLMSponsorInterval{
			SourceStartMs: s.SourceStartMs,
			SourceEndMs:   s.SourceEndMs,
			FirstWord:     s.FirstWord,
			LastWord:      s.LastWord,
			Confidence:    &conf,
			Reason:        s.Reason,
		})
	}
	chapters := make([]detectioncmd.LLMChapter, 0, len(out.Chapters))
	for _, ch := range out.Chapters {
		chapters = append(chapters, detectioncmd.LLMChapter{
			Title:         ch.Title,
			SourceStartMs: ch.SourceStartMs,
			SourceEndMs:   ch.SourceEndMs,
		})
	}
	clips := make([]detectioncmd.LLMClipCandidate, 0, len(out.Clips))
	for _, cl := range out.Clips {
		score := cl.Score
		clips = append(clips, detectioncmd.LLMClipCandidate{
			SourceStartMs: cl.SourceStartMs,
			SourceEndMs:   cl.SourceEndMs,
			Score:         &score,
			Hook:          cl.Hook,
			Reason:        cl.Reason,
			Title:         cl.Title,
			Description:   cl.Description,
			Hashtags:      cl.Hashtags,
		})
	}
	hCtx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	return c.applyLLM.Handle(hCtx, detectioncmd.ApplyLLMResultCommand{
		MediaID:      mediaID,
		ArtifactsKey: out.ArtifactsKey,
		Provider:     out.Provider,
		Sponsors:     sponsors,
		Chapters:     chapters,
		Clips:        clips,
	})
}

type scenesAdCandidate struct {
	SourceStartMs int64    `json:"sourceStartMs"`
	SourceEndMs   int64    `json:"sourceEndMs"`
	Confidence    *float64 `json:"confidence"`
	Reason        string   `json:"reason"`
	CutCount      int      `json:"cutCount"`
}

type scenesOutput struct {
	ScenesKey       string              `json:"scenesKey"`
	AdCandidatesKey string              `json:"adCandidatesKey"`
	Detector        string              `json:"detector"`
	SceneCount      int                 `json:"sceneCount"`
	AdCandidates    []scenesAdCandidate `json:"adCandidates"`
}

func (c *ResultsConsumer) onScenesSucceeded(ctx context.Context, msg *envelope.Message) error {
	if c.applyScenes == nil {
		return nil
	}
	mediaID, err := uuid.Parse(msg.CorrelationID)
	if err != nil {
		return fmt.Errorf("invalid correlationId: %w", err)
	}
	out, err := decodeResult[scenesOutput](msg)
	if err != nil {
		return err
	}
	ads := make([]detectioncmd.ScenesAdCandidate, 0, len(out.AdCandidates))
	for _, a := range out.AdCandidates {
		ads = append(ads, detectioncmd.ScenesAdCandidate{
			SourceStartMs: a.SourceStartMs,
			SourceEndMs:   a.SourceEndMs,
			Confidence:    a.Confidence,
			Reason:        a.Reason,
			CutCount:      a.CutCount,
		})
	}
	hCtx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	return c.applyScenes.Handle(hCtx, detectioncmd.ApplyScenesResultCommand{
		MediaID:         mediaID,
		ScenesKey:       out.ScenesKey,
		AdCandidatesKey: out.AdCandidatesKey,
		Detector:        out.Detector,
		SceneCount:      out.SceneCount,
		Attempt:         msg.Attempt,
		AdCandidates:    ads,
	})
}

type reframeOutput struct {
	CropPathKey string `json:"cropPathKey"`
	SampleCount int    `json:"sampleCount"`
	Detector    string `json:"detector"`
}

func (c *ResultsConsumer) onReframeSucceeded(ctx context.Context, msg *envelope.Message) error {
	if c.applyReframe == nil {
		return nil
	}
	mediaID, err := uuid.Parse(msg.CorrelationID)
	if err != nil {
		return fmt.Errorf("invalid correlationId: %w", err)
	}
	out, err := decodeResult[reframeOutput](msg)
	if err != nil {
		return err
	}
	hCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	return c.applyReframe.Handle(hCtx, mediacmd.ApplyReframeResultCommand{
		MediaID:     mediaID,
		CropPathKey: out.CropPathKey,
		SampleCount: out.SampleCount,
		Detector:    out.Detector,
	})
}
