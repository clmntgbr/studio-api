package timeline

import (
	"time"

	"go-api/internal/domain/port"

	"github.com/google/uuid"
)

type Status string

const (
	StatusDraft      Status = "draft"
	StatusValidated  Status = "validated"
	StatusSuperseded Status = "superseded"
)

type DecisionAction string

const (
	ActionRemove  DecisionAction = "remove"
	ActionSuggest DecisionAction = "suggest"
	ActionKeep    DecisionAction = "keep"
)

type DecisionOrigin string

const (
	OriginAuto DecisionOrigin = "auto"
	OriginUser DecisionOrigin = "user"
)

type CutReason string

const (
	CutSilence    CutReason = "silence"
	CutFiller     CutReason = "filler"
	CutRepetition CutReason = "repetition"
	CutFalseStart CutReason = "false_start"
	CutSponsor    CutReason = "sponsor"
	CutAd         CutReason = "ad"
	CutManual     CutReason = "manual"
	CutMicro      CutReason = "micro"
)

type Timeline struct {
	ID          uuid.UUID
	MediaFileID uuid.UUID
	Version     int
	Status      Status
	Fingerprint string
	DurationMs  int64
	ValidatedAt *time.Time
	CreatedAt   time.Time
}

func New(clk port.Clock, mediaFileID uuid.UUID, version int, fingerprint string, durationMs int64) *Timeline {
	return &Timeline{
		ID:          uuid.New(),
		MediaFileID: mediaFileID,
		Version:     version,
		Status:      StatusDraft,
		Fingerprint: fingerprint,
		DurationMs:  durationMs,
		CreatedAt:   clk.Now().UTC(),
	}
}

func (t *Timeline) Validate(clk port.Clock) {
	now := clk.Now().UTC()
	t.Status = StatusValidated
	t.ValidatedAt = &now
}

type Segment struct {
	ID                  uuid.UUID
	TimelineID          uuid.UUID
	SegmentIndex        int
	MediaFileID         uuid.UUID
	SourceStartMs       int64
	SourceEndMs         int64
	OutputStartMs       int64
	OutputEndMs         int64
	RemovedBeforeReason *CutReason
}

type Decision struct {
	TimelineID  uuid.UUID
	DetectionID uuid.UUID
	Action      DecisionAction
	Origin      DecisionOrigin
	Reason      *string
}
