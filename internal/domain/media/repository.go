package media

import (
	"context"
	"time"

	"go-api/internal/domain/paginate"

	"github.com/google/uuid"
)

// Store persists the media aggregate itself.
type Store interface {
	Save(ctx context.Context, media *MediaFile) error
	Update(ctx context.Context, media *MediaFile) error
	// UpdateFromStatuses persists media only when the current DB status is in from.
	// Returns false when no row matched (already transitioned or missing).
	UpdateFromStatuses(ctx context.Context, media *MediaFile, from []Status) (bool, error)
	GetByID(ctx context.Context, id uuid.UUID) (*MediaFile, error)
	GetByIDForOwner(ctx context.Context, id, ownerUserID uuid.UUID) (*MediaFile, error)
	// GetByIDForUpdate loads the row with FOR UPDATE; must run inside the caller's transaction.
	GetByIDForUpdate(ctx context.Context, id uuid.UUID) (*MediaFile, error)
	Delete(ctx context.Context, id uuid.UUID) error
}

// AssetStore persists the files derived from a media (proxy, audio, peaks, ...).
type AssetStore interface {
	SaveAsset(ctx context.Context, asset *Asset) error
	GetAssetByKind(ctx context.Context, mediaFileID uuid.UUID, kind string) (*Asset, error)
}

// ConfigStore persists the per-media processing configuration.
type ConfigStore interface {
	SaveConfiguration(ctx context.Context, cfg *Configuration) error
	GetConfiguration(ctx context.Context, mediaFileID uuid.UUID) (*Configuration, error)
	UpdateConfiguration(ctx context.Context, cfg *Configuration) error
}

// StepStore persists the processing steps and their runs.
type StepStore interface {
	SaveStep(ctx context.Context, step *ProcessingStep) error
	UpdateStep(ctx context.Context, step *ProcessingStep) error
	GetStep(ctx context.Context, mediaFileID uuid.UUID, kind StepKind) (*ProcessingStep, error)
	SaveStepRun(ctx context.Context, run *ProcessingStepRun) error
}

// WriteRepository is the full write side. New use cases should depend on the
// smaller interfaces above (and port.TxManager for transactions) instead.
type WriteRepository interface {
	WithTransaction(ctx context.Context, fn func(ctx context.Context) error) error
	Store
	AssetStore
	ConfigStore
	StepStore
}

type ReadRepository interface {
	FindByID(ctx context.Context, id, ownerUserID uuid.UUID) (*FileView, error)
	ListAll(ctx context.Context, ownerUserID uuid.UUID, query paginate.Query) ([]FileView, int64, error)
	ListSteps(ctx context.Context, mediaFileID uuid.UUID) ([]StepView, error)
	ListStepRuns(ctx context.Context, mediaFileID uuid.UUID) ([]StepRunView, error)
	GetConfiguration(ctx context.Context, mediaFileID uuid.UUID) (*Configuration, error)
}

type FileView struct {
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
	Steps            []StepView
}

type StepView struct {
	Kind         StepKind
	Status       StepStatus
	Progress     float64
	ErrorMessage *string
	QueuedAt     *time.Time
	StartedAt    *time.Time
	CompletedAt  *time.Time
	DurationMs   *int64
}

type StepRunView struct {
	ID           uuid.UUID
	Kind         StepKind
	Attempt      int
	Status       StepStatus
	StartedAt    time.Time
	CompletedAt  *time.Time
	DurationMs   *int64
	ErrorMessage *string
	CreatedAt    time.Time
}
