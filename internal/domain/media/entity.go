package media

import (
	"encoding/json"
	"fmt"
	"time"

	"go-api/internal/domain/event"
	"go-api/internal/domain/port"

	"github.com/google/uuid"
)

type Status string

const (
	StatusUploading  Status = "uploading"
	StatusFetching   Status = "fetching"
	StatusProcessing Status = "processing"
	StatusReady      Status = "ready"
	StatusRendering  Status = "rendering"
	StatusFailed     Status = "failed"
)

// StatusPending is the legacy enum value; prefer StatusUploading for new writes.
const StatusPending Status = "pending"

// IsUploading reports multipart ingress (new uploading or legacy pending).
func (m *MediaFile) IsUploading() bool {
	return m.Status == StatusUploading || m.Status == StatusPending
}

type SourceKind string

const (
	SourceKindUpload SourceKind = "upload"
	SourceKindURL    SourceKind = "url"
)

// Asset kinds for derived objects (three audio tracks + preview/analysis artifacts).
const (
	AssetKindAnalysis      = "analysis"
	AssetKindTranscription = "transcription"
	AssetKindMaster        = "master"
	AssetKindProxy         = "proxy"
	AssetKindPeaks         = "peaks"
	AssetKindWords         = "words"
	AssetKindSRT           = "srt"
	AssetKindScenes        = "scenes"
	AssetKindAdCandidates  = "ad_candidates"
	AssetKindCropPath      = "crop_path"
)

// ProxyMaxShortSide is the preview encode target (720p-class). Sources already at or below
// this short side skip the proxy job and reuse the original as the proxy asset.
const ProxyMaxShortSide = 720

// NeedsProxyEncode reports whether a source should be re-encoded for preview.
func NeedsProxyEncode(width, height int) bool {
	if width <= 0 || height <= 0 {
		return true
	}
	short := width
	if height < short {
		short = height
	}
	return short > ProxyMaxShortSide
}

type StepKind string

const (
	StepFetch      StepKind = "fetch"
	StepProbe      StepKind = "probe"
	StepAudio      StepKind = "audio"
	StepProxy      StepKind = "proxy"
	StepWaveform   StepKind = "waveform"
	StepSilence    StepKind = "silence"
	StepTranscribe StepKind = "transcribe"
	StepText       StepKind = "text"
	StepLLM        StepKind = "llm"
	StepScenes     StepKind = "scenes"
	StepReframe    StepKind = "reframe"
	StepRender     StepKind = "render"
)

type StepStatus string

const (
	StepStatusPending   StepStatus = "pending"
	StepStatusQueued    StepStatus = "queued"
	StepStatusRunning   StepStatus = "running"
	StepStatusCompleted StepStatus = "completed"
	StepStatusFailed    StepStatus = "failed"
	StepStatusSkipped   StepStatus = "skipped"
	StepStatusCancelled StepStatus = "cancelled"
)

type DecisionAction string

const (
	DecisionRemove  DecisionAction = "remove"
	DecisionSuggest DecisionAction = "suggest"
	DecisionKeep    DecisionAction = "keep"
)

type MediaFile struct {
	ID               uuid.UUID
	OwnerUserID      uuid.UUID
	Position         int
	SourceKind       SourceKind
	SourceURL        *string
	Title            *string
	OriginalFilename *string
	StorageKey       *string
	MimeType         *string
	DurationMs       *int64
	Width            *int
	Height           *int
	FPS              *float64
	VideoCodec       *string
	AudioCodec       *string
	HasAudio         *bool
	SizeBytes        *int64
	Status           Status
	CreatedAt        time.Time
	UpdatedAt        time.Time

	events []event.DomainEvent
}

func NewUpload(clk port.Clock, ownerUserID uuid.UUID, filename string, position int) *MediaFile {
	now := clk.Now().UTC()
	fn := filename
	m := &MediaFile{
		ID:               uuid.New(),
		OwnerUserID:      ownerUserID,
		Position:         position,
		SourceKind:       SourceKindUpload,
		OriginalFilename: &fn,
		Status:           StatusUploading,
		CreatedAt:        now,
		UpdatedAt:        now,
	}
	m.recordEvent(MediaUploaded{
		ID:        uuid.New().String(),
		MediaID:   m.ID.String(),
		Timestamp: now,
	})
	return m
}

func NewFromURL(clk port.Clock, ownerUserID uuid.UUID, rawURL string, position int) *MediaFile {
	now := clk.Now().UTC()
	u := rawURL
	m := &MediaFile{
		ID:          uuid.New(),
		OwnerUserID: ownerUserID,
		Position:    position,
		SourceKind:  SourceKindURL,
		SourceURL:   &u,
		Status:      StatusFetching,
		CreatedAt:   now,
		UpdatedAt:   now,
	}
	m.recordEvent(MediaFetchRequested{
		ID:        uuid.New().String(),
		MediaID:   m.ID.String(),
		URL:       rawURL,
		Timestamp: now,
	})
	return m
}

func (m *MediaFile) PullEvents() []event.DomainEvent {
	ev := m.events
	m.events = nil
	return ev
}

func (m *MediaFile) recordEvent(e event.DomainEvent) {
	m.events = append(m.events, e)
}

// allowedFrom lists, for each target status, the statuses it can be reached from.
// It mirrors the guards the use cases apply before each transition.
var allowedFrom = map[Status][]Status{
	StatusReady:      {StatusProcessing, StatusRendering},
	StatusProcessing: {StatusUploading, StatusPending, StatusFetching, StatusReady, StatusRendering},
	StatusRendering:  {StatusReady},
	StatusFailed:     {StatusUploading, StatusPending, StatusFetching, StatusRendering},
}

// CanTransitionTo reports whether the media can move to status to.
func (m *MediaFile) CanTransitionTo(to Status) bool {
	for _, from := range allowedFrom[to] {
		if m.Status == from {
			return true
		}
	}
	return false
}

func (m *MediaFile) checkTransition(to Status) error {
	if !m.CanTransitionTo(to) {
		return fmt.Errorf("%w: %s -> %s", ErrInvalidTransition, m.Status, to)
	}
	return nil
}

// MarkReady moves processing media to ready once its analysis steps are done.
func (m *MediaFile) MarkReady(clk port.Clock) error {
	if m.Status != StatusProcessing {
		return fmt.Errorf("%w: %s -> %s", ErrInvalidTransition, m.Status, StatusReady)
	}
	now := clk.Now().UTC()
	m.Status = StatusReady
	m.UpdatedAt = now
	m.recordEvent(MediaReady{
		ID:        uuid.New().String(),
		MediaID:   m.ID.String(),
		Timestamp: now,
	})
	return nil
}

// ReturnToReady restores ready after rendering without re-emitting MediaReady.
func (m *MediaFile) ReturnToReady(clk port.Clock) error {
	if m.Status != StatusRendering {
		return fmt.Errorf("%w: %s -> %s", ErrInvalidTransition, m.Status, StatusReady)
	}
	m.Status = StatusReady
	m.UpdatedAt = clk.Now().UTC()
	return nil
}

// MarkProcessing moves ready or rendering media back to processing (reanalyze).
func (m *MediaFile) MarkProcessing(clk port.Clock) error {
	if m.Status != StatusReady && m.Status != StatusRendering {
		return fmt.Errorf("%w: %s -> %s", ErrInvalidTransition, m.Status, StatusProcessing)
	}
	m.Status = StatusProcessing
	m.UpdatedAt = clk.Now().UTC()
	return nil
}

// MarkRendering moves ready media to rendering when an encode is enqueued.
func (m *MediaFile) MarkRendering(clk port.Clock) error {
	if err := m.checkTransition(StatusRendering); err != nil {
		return err
	}
	m.Status = StatusRendering
	m.UpdatedAt = clk.Now().UTC()
	return nil
}

// Editable reports whether timeline/config edits are allowed.
func (m *MediaFile) Editable() bool {
	return m.Status == StatusReady
}

// CanEnqueueRender reports whether a new encode may be queued.
func (m *MediaFile) CanEnqueueRender() bool {
	return m.Status == StatusReady || m.Status == StatusRendering
}

func (m *MediaFile) RecordDetectionsUpdated(clk port.Clock, kind string) {
	now := clk.Now().UTC()
	m.UpdatedAt = now
	m.recordEvent(DetectionsUpdated{
		ID:        uuid.New().String(),
		MediaID:   m.ID.String(),
		Kind:      kind,
		Timestamp: now,
	})
}

// MarkFailed marks media whose source could not be obtained (or whose render
// pipeline broke) as failed.
func (m *MediaFile) MarkFailed(clk port.Clock) error {
	if err := m.checkTransition(StatusFailed); err != nil {
		return err
	}
	m.Status = StatusFailed
	m.UpdatedAt = clk.Now().UTC()
	return nil
}

// MarkSourceReady records that the original object is in object storage.
// Upload (webhook) and fetch (result) both use this before probe.
func (m *MediaFile) MarkSourceReady(clk port.Clock, sourceKey string) error {
	if !m.IsUploading() && m.Status != StatusFetching {
		return fmt.Errorf("%w: %s -> %s", ErrInvalidTransition, m.Status, StatusProcessing)
	}
	key := sourceKey
	m.StorageKey = &key
	m.Status = StatusProcessing
	now := clk.Now().UTC()
	m.UpdatedAt = now
	m.recordEvent(MediaSourceReady{
		ID:        uuid.New().String(),
		MediaID:   m.ID.String(),
		SourceKey: sourceKey,
		Timestamp: now,
	})
	return nil
}

func (m *MediaFile) ApplyProbe(clk port.Clock, durationMs int64, width, height int, fps float64, videoCodec, audioCodec string, hasAudio bool) {
	m.DurationMs = &durationMs
	m.Width = &width
	m.Height = &height
	m.FPS = &fps
	m.VideoCodec = &videoCodec
	m.AudioCodec = &audioCodec
	m.HasAudio = &hasAudio
	m.Status = StatusProcessing
	now := clk.Now().UTC()
	m.UpdatedAt = now
	sourceKey := ""
	if m.StorageKey != nil {
		sourceKey = *m.StorageKey
	}
	m.recordEvent(MediaProbed{
		ID:         uuid.New().String(),
		MediaID:    m.ID.String(),
		SourceKey:  sourceKey,
		HasAudio:   hasAudio,
		DurationMs: durationMs,
		Width:      width,
		Height:     height,
		SkipProxy:  !NeedsProxyEncode(width, height),
		Timestamp:  now,
	})
}

func (m *MediaFile) RecordAudioReady(clk port.Clock, analysisKey, transcriptionKey, masterKey string) {
	now := clk.Now().UTC()
	m.UpdatedAt = now
	m.recordEvent(MediaAudioReady{
		ID:               uuid.New().String(),
		MediaID:          m.ID.String(),
		AnalysisKey:      analysisKey,
		TranscriptionKey: transcriptionKey,
		MasterKey:        masterKey,
		Timestamp:        now,
	})
}

func (m *MediaFile) RecordProxyReady(clk port.Clock, proxyKey string) {
	now := clk.Now().UTC()
	m.UpdatedAt = now
	m.recordEvent(MediaProxyReady{
		ID:        uuid.New().String(),
		MediaID:   m.ID.String(),
		ProxyKey:  proxyKey,
		Timestamp: now,
	})
}

func (m *MediaFile) RecordWaveformReady(clk port.Clock, peaksKey string) {
	now := clk.Now().UTC()
	m.UpdatedAt = now
	m.recordEvent(MediaWaveformReady{
		ID:        uuid.New().String(),
		MediaID:   m.ID.String(),
		PeaksKey:  peaksKey,
		Timestamp: now,
	})
}

func (m *MediaFile) RecordTranscribed(clk port.Clock, wordsKey, language string) {
	now := clk.Now().UTC()
	m.UpdatedAt = now
	m.recordEvent(MediaTranscribed{
		ID:        uuid.New().String(),
		MediaID:   m.ID.String(),
		WordsKey:  wordsKey,
		Language:  language,
		Timestamp: now,
	})
}

type Asset struct {
	ID          uuid.UUID
	MediaFileID uuid.UUID
	Kind        string
	StorageKey  string
	SizeBytes   *int64
	Meta        json.RawMessage
	CreatedAt   time.Time
}

func NewAsset(clk port.Clock, mediaFileID uuid.UUID, kind, storageKey string, sizeBytes *int64, meta json.RawMessage) *Asset {
	if len(meta) == 0 {
		meta = json.RawMessage(`{}`)
	}
	return &Asset{
		ID:          uuid.New(),
		MediaFileID: mediaFileID,
		Kind:        kind,
		StorageKey:  storageKey,
		SizeBytes:   sizeBytes,
		Meta:        meta,
		CreatedAt:   clk.Now().UTC(),
	}
}

type Configuration struct {
	MediaFileID          uuid.UUID
	SilenceEnabled       bool
	ThresholdMode        string
	SilenceThresholdDB   *float64
	DetectionLevel       string
	SilenceMinDurationMs int
	PaddingBeforeMs      int
	PaddingAfterMs       int
	SpeechMinDurationMs  int
	CutContextMs         int // after a cut, next keep starts this many ms earlier (0 = off)
	FillersEnabled       bool
	RepetitionsEnabled   bool
	FalseStartsEnabled   bool
	SponsorsAction       DecisionAction
	AdsAction            DecisionAction
	Language             *string
	MasterSplit          string // "" | parts:N | durationMs:N — one value for master TikTok splits
	BurnSubtitles        bool
	RenderMaster         bool       // include full master when Render is clicked
	BlurFill             bool       // landscape letterbox filled with blurred video
	OutputPresetID       *uuid.UUID // last selected render format
	SubtitleStyleID      *uuid.UUID // karaoke look for burn-in + Watch overlay
	Settings             json.RawMessage
	UpdatedAt            time.Time
}

func DefaultConfiguration(clk port.Clock, mediaFileID uuid.UUID) *Configuration {
	return &Configuration{
		MediaFileID:          mediaFileID,
		SilenceEnabled:       true,
		ThresholdMode:        "auto",
		DetectionLevel:       "aggressive",
		SilenceMinDurationMs: 300,
		PaddingBeforeMs:      50,
		PaddingAfterMs:       200,
		SpeechMinDurationMs:  300,
		CutContextMs:         250,
		FillersEnabled:       false,
		RepetitionsEnabled:   false,
		FalseStartsEnabled:   false,
		SponsorsAction:       DecisionRemove,
		AdsAction:            DecisionRemove,
		Language:             nil, // always auto (transcribe language detection)
		MasterSplit:          "",
		BurnSubtitles:        false,
		RenderMaster:         true,
		BlurFill:             false,
		OutputPresetID:       nil,
		SubtitleStyleID:      nil,
		Settings:             json.RawMessage(`{}`),
		UpdatedAt:            clk.Now().UTC(),
	}
}

// NoiseFloorOffsetDb returns the auto-mode offset above measured noise floor.
// Higher offset → higher silence threshold → more intervals detected.
func (c *Configuration) NoiseFloorOffsetDb() float64 {
	switch c.DetectionLevel {
	case "gentle":
		return 6
	case "standard":
		return 10
	case "very_aggressive":
		return 16
	default:
		return 12 // aggressive
	}
}

type ProcessingStep struct {
	ID           uuid.UUID
	MediaFileID  uuid.UUID
	Kind         StepKind
	Status       StepStatus
	Attempt      int
	InputHash    *string
	Progress     float64
	ErrorMessage *string
	QueuedAt     *time.Time
	StartedAt    *time.Time
	CompletedAt  *time.Time
	CreatedAt    time.Time
}

func NewProcessingStep(clk port.Clock, mediaFileID uuid.UUID, kind StepKind) *ProcessingStep {
	return &ProcessingStep{
		ID:          uuid.New(),
		MediaFileID: mediaFileID,
		Kind:        kind,
		Status:      StepStatusPending,
		CreatedAt:   clk.Now().UTC(),
	}
}

// ProcessingStepRun is one execution attempt of a pipeline step for a media file.
// processing_step holds current state; runs keep history and measured durations.
type ProcessingStepRun struct {
	ID           uuid.UUID
	MediaFileID  uuid.UUID
	Kind         StepKind
	Attempt      int
	Status       StepStatus
	StartedAt    time.Time
	CompletedAt  *time.Time
	DurationMs   *int64
	ErrorMessage *string
	CreatedAt    time.Time
}

func NewProcessingStepRun(clk port.Clock, mediaFileID uuid.UUID, kind StepKind, attempt int, startedAt, completedAt time.Time, status StepStatus, errMsg *string) *ProcessingStepRun {
	var dur *int64
	if !completedAt.IsZero() && !startedAt.IsZero() && !completedAt.Before(startedAt) {
		ms := completedAt.Sub(startedAt).Milliseconds()
		dur = &ms
	}
	var completed *time.Time
	if !completedAt.IsZero() {
		c := completedAt
		completed = &c
	}
	return &ProcessingStepRun{
		ID:           uuid.New(),
		MediaFileID:  mediaFileID,
		Kind:         kind,
		Attempt:      attempt,
		Status:       status,
		StartedAt:    startedAt,
		CompletedAt:  completed,
		DurationMs:   dur,
		ErrorMessage: errMsg,
		CreatedAt:    clk.Now().UTC(),
	}
}
