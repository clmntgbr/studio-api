package port

import (
	"context"
	"encoding/json"
)

// MediaJobPublisher publishes the ingest and media-analysis jobs.
type MediaJobPublisher interface {
	PublishFetchJob(ctx context.Context, mediaID, rawURL string) error
	PublishProbeJob(ctx context.Context, mediaID, sourceKey string) error
	PublishAudioJob(ctx context.Context, mediaID, sourceKey string) error
	PublishProxyJob(ctx context.Context, mediaID, sourceKey string) error
	PublishWaveformJob(ctx context.Context, mediaID, audioKey string) error
}

// DetectionJobPublisher publishes the jobs that produce detections and transcripts.
type DetectionJobPublisher interface {
	PublishSilenceJob(ctx context.Context, mediaID, audioKey string, opts SilenceJobOptions) error
	PublishTranscribeJob(ctx context.Context, mediaID, audioKey string, opts TranscribeJobOptions) error
	PublishTextJob(ctx context.Context, mediaID, wordsKey string, opts TextJobOptions) error
	PublishLLMJob(ctx context.Context, mediaID, wordsKey string, opts LLMJobOptions) error
	PublishScenesJob(ctx context.Context, mediaID, proxyKey string, attempt int) error
}

// RenderJobPublisher publishes the render and reframe jobs.
type RenderJobPublisher interface {
	PublishReframeJob(ctx context.Context, mediaID, proxyKey string, targetWidth, targetHeight int) error
	PublishRenderJob(ctx context.Context, renderID string, plan json.RawMessage) error
}

// JobPublisher publishes pipeline jobs onto studio.jobs. Prefer the smaller
// interfaces above in new use cases.
type JobPublisher interface {
	MediaJobPublisher
	DetectionJobPublisher
	RenderJobPublisher
}

// LLMJobOptions configures worker-llm tasks (sponsors, chapters, viral clips).
type LLMJobOptions struct {
	Language       string
	Tasks          []string // sponsors | chapters | viral
	SponsorsAction string
}

// TextJobOptions configures the text-detection worker (fillers, repetitions, false starts).
type TextJobOptions struct {
	Language           string
	DetectionLevel     string
	FillersEnabled     bool
	RepetitionsEnabled bool
	FalseStartsEnabled bool
	Attempt            int // processing_step.attempt; defaults to 1
}

// SilenceJobOptions configures the silence detection worker.
type SilenceJobOptions struct {
	ThresholdMode      string
	SilenceThresholdDb *float64
	NoiseFloorOffsetDb float64
	Attempt            int // processing_step.attempt; defaults to 1
}

// TranscribeJobOptions configures the transcription worker.
type TranscribeJobOptions struct {
	Language *string
}
