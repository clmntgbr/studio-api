package render

import (
	"encoding/json"
	"strings"
	"time"

	"go-api/internal/domain/port"

	"github.com/google/uuid"
)

type Kind string

const (
	KindMaster Kind = "master"
	KindClip   Kind = "clip"
	KindAudio  Kind = "audio"
	KindCustom Kind = "custom"
)

type Strategy string

const (
	StrategyFullRender Strategy = "full_render"
	StrategyStreamCopy Strategy = "stream_copy"
)

type Status string

const (
	StatusPending   Status = "pending"
	StatusQueued    Status = "queued"
	StatusRunning   Status = "running"
	StatusCompleted Status = "completed"
	StatusFailed    Status = "failed"
	StatusSkipped   Status = "skipped"
	StatusCancelled Status = "cancelled"
)

// MaxBatchClips is the maximum number of clip encodes per batch create request.
const MaxBatchClips = 50

// Batch groups encodes from one Render click: 0–1 master (+ optional split parts) + N clips.
type Batch struct {
	ID           uuid.UUID
	MediaFileID  uuid.UUID
	Status       Status
	Progress     float64
	ErrorMessage *string
	CreatedAt    time.Time
	StartedAt    *time.Time
	CompletedAt  *time.Time
	Outputs      []Render // encodes belonging to this batch (filled by list queries)
	// FailedClipIDs lists clip IDs that could not be enqueued (partial batch success).
	FailedClipIDs []uuid.UUID
}

func NewBatch(clk port.Clock, mediaFileID uuid.UUID) *Batch {
	return &Batch{
		ID:          uuid.New(),
		MediaFileID: mediaFileID,
		Status:      StatusPending,
		CreatedAt:   clk.Now().UTC(),
	}
}

// AggregateStatus derives batch status from member encodes.
// Download stays available whenever any encode completed (partial success → completed
// with failures reflected only via error_message on the batch, set by syncBatch).
func AggregateStatus(outputs []Render) (Status, float64) {
	if len(outputs) == 0 {
		return StatusPending, 0
	}
	var sum float64
	completed, failed, running, queued := 0, 0, 0, 0
	for _, o := range outputs {
		switch o.Status {
		case StatusCompleted:
			completed++
			sum += 100 // terminal success always counts full weight
		case StatusFailed, StatusCancelled, StatusSkipped:
			failed++
			// Failed encodes contribute 0 to global progress.
		case StatusRunning:
			running++
			p := o.Progress
			if p < 0 {
				p = 0
			}
			if p > 100 {
				p = 100
			}
			sum += p
		case StatusQueued, StatusPending:
			queued++
		default:
			queued++
		}
	}
	progress := sum / float64(len(outputs))
	if running > 0 || (queued > 0 && completed+failed > 0) {
		return StatusRunning, progress
	}
	if queued > 0 {
		return StatusQueued, progress
	}
	if completed > 0 {
		// Partial success still "completed" so Download stays enabled; missing
		// members are simply omitted from the zip (resolveKeys skips non-completed).
		return StatusCompleted, 100
	}
	if failed > 0 {
		return StatusFailed, progress
	}
	return StatusPending, progress
}

type Render struct {
	ID              uuid.UUID
	BatchID         uuid.UUID
	MediaFileID     uuid.UUID
	TimelineID      uuid.UUID
	Kind            Kind
	Strategy        Strategy
	ClipID          *uuid.UUID
	OutputPresetID  uuid.UUID
	SubtitleStyleID *uuid.UUID
	Plan            json.RawMessage
	Fingerprint     string
	Status          Status
	Progress        float64
	StorageKey      *string
	OutputParts     []string // extra keys after masterSplit (part-01…)
	DurationMs      *int64
	SizeBytes       *int64
	ErrorMessage    *string
	CreatedAt       time.Time
	StartedAt       *time.Time
	CompletedAt     *time.Time
}

func New(clk port.Clock, mediaFileID, timelineID, presetID uuid.UUID, kind Kind, fingerprint string, plan json.RawMessage) *Render {
	return &Render{
		ID:             uuid.New(),
		MediaFileID:    mediaFileID,
		TimelineID:     timelineID,
		Kind:           kind,
		Strategy:       StrategyFullRender,
		OutputPresetID: presetID,
		Plan:           plan,
		Fingerprint:    fingerprint,
		Status:         StatusPending,
		CreatedAt:      clk.Now().UTC(),
	}
}

// CollectOutputKeys returns MinIO keys for download (master file + split parts).
func CollectOutputKeys(r *Render) []string {
	if r == nil {
		return nil
	}
	keys := make([]string, 0, 1+len(r.OutputParts))
	if r.StorageKey != nil {
		if k := strings.TrimSpace(*r.StorageKey); k != "" {
			keys = append(keys, k)
		}
	}
	for _, p := range r.OutputParts {
		if k := strings.TrimSpace(p); k != "" {
			keys = append(keys, k)
		}
	}
	return keys
}
