package write

import (
	"context"
	"errors"

	domaintimeline "go-api/internal/domain/timeline"
	"go-api/internal/infrastructure/persistence/model"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

type timelineWriteRepository struct {
	db *gorm.DB
}

func NewTimelineWriteRepository(db *gorm.DB) domaintimeline.WriteRepository {
	return &timelineWriteRepository{db: db}
}

func (r *timelineWriteRepository) WithTransaction(ctx context.Context, fn func(ctx context.Context) error) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		return fn(ContextWithTx(ctx, tx))
	})
}

func (r *timelineWriteRepository) Save(ctx context.Context, t *domaintimeline.Timeline, segments []domaintimeline.Segment, decisions []domaintimeline.Decision) error {
	db := DBWithContext(ctx, r.db)
	if err := db.Create(timelineModelFromDomain(t)).Error; err != nil {
		return err
	}
	for i := range segments {
		seg := segments[i]
		seg.TimelineID = t.ID
		if seg.ID == uuid.Nil {
			seg.ID = uuid.New()
		}
		if err := db.Create(timelineSegmentModelFromDomain(&seg)).Error; err != nil {
			return err
		}
	}
	for i := range decisions {
		dec := decisions[i]
		dec.TimelineID = t.ID
		if err := db.Create(timelineDecisionModelFromDomain(&dec)).Error; err != nil {
			return err
		}
	}
	return nil
}

func (r *timelineWriteRepository) ReplaceContents(ctx context.Context, t *domaintimeline.Timeline, segments []domaintimeline.Segment, decisions []domaintimeline.Decision) error {
	db := DBWithContext(ctx, r.db)
	if err := db.Model(&model.TimelineModel{}).Where("id = ?", t.ID).Updates(map[string]any{
		"fingerprint": t.Fingerprint,
		"duration_ms": t.DurationMs,
		"status":      string(t.Status),
	}).Error; err != nil {
		return err
	}
	if err := db.Where("timeline_id = ?", t.ID).Delete(&model.TimelineSegmentModel{}).Error; err != nil {
		return err
	}
	if err := db.Where("timeline_id = ?", t.ID).Delete(&model.TimelineDecisionModel{}).Error; err != nil {
		return err
	}
	for i := range segments {
		seg := segments[i]
		seg.TimelineID = t.ID
		if seg.ID == uuid.Nil {
			seg.ID = uuid.New()
		}
		if err := db.Create(timelineSegmentModelFromDomain(&seg)).Error; err != nil {
			return err
		}
	}
	for i := range decisions {
		dec := decisions[i]
		dec.TimelineID = t.ID
		if err := db.Create(timelineDecisionModelFromDomain(&dec)).Error; err != nil {
			return err
		}
	}
	return nil
}

func (r *timelineWriteRepository) Update(ctx context.Context, t *domaintimeline.Timeline) error {
	return DBWithContext(ctx, r.db).Save(timelineModelFromDomain(t)).Error
}

func (r *timelineWriteRepository) GetByID(ctx context.Context, id uuid.UUID) (*domaintimeline.Timeline, error) {
	var model model.TimelineModel
	err := DBWithContext(ctx, r.db).First(&model, "id = ?", id).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return timelineDomainFromModel(&model), nil
}

func (r *timelineWriteRepository) SupersedeDrafts(ctx context.Context, mediaFileID uuid.UUID) error {
	return DBWithContext(ctx, r.db).
		Model(&model.TimelineModel{}).
		Where("media_file_id = ? AND status = ?", mediaFileID, string(domaintimeline.StatusDraft)).
		Update("status", string(domaintimeline.StatusSuperseded)).Error
}

func (r *timelineWriteRepository) NextVersion(ctx context.Context, mediaFileID uuid.UUID) (int, error) {
	var max *int
	err := DBWithContext(ctx, r.db).
		Model(&model.TimelineModel{}).
		Select("MAX(version)").
		Where("media_file_id = ?", mediaFileID).
		Scan(&max).Error
	if err != nil {
		return 0, err
	}
	if max == nil {
		return 1, nil
	}
	return *max + 1, nil
}

func timelineModelFromDomain(t *domaintimeline.Timeline) *model.TimelineModel {
	return &model.TimelineModel{
		ID:          t.ID,
		MediaFileID: t.MediaFileID,
		Version:     t.Version,
		Status:      string(t.Status),
		Fingerprint: t.Fingerprint,
		DurationMs:  t.DurationMs,
		ValidatedAt: t.ValidatedAt,
		CreatedAt:   t.CreatedAt,
	}
}

func timelineDomainFromModel(t *model.TimelineModel) *domaintimeline.Timeline {
	return &domaintimeline.Timeline{
		ID:          t.ID,
		MediaFileID: t.MediaFileID,
		Version:     t.Version,
		Status:      domaintimeline.Status(t.Status),
		Fingerprint: t.Fingerprint,
		DurationMs:  t.DurationMs,
		ValidatedAt: t.ValidatedAt,
		CreatedAt:   t.CreatedAt,
	}
}

func timelineSegmentModelFromDomain(s *domaintimeline.Segment) *model.TimelineSegmentModel {
	var reason *string
	if s.RemovedBeforeReason != nil {
		r := string(*s.RemovedBeforeReason)
		reason = &r
	}
	return &model.TimelineSegmentModel{
		ID:                  s.ID,
		TimelineID:          s.TimelineID,
		SegmentIndex:        s.SegmentIndex,
		MediaFileID:         s.MediaFileID,
		SourceStartMs:       s.SourceStartMs,
		SourceEndMs:         s.SourceEndMs,
		OutputStartMs:       s.OutputStartMs,
		OutputEndMs:         s.OutputEndMs,
		RemovedBeforeReason: reason,
	}
}

func timelineDecisionModelFromDomain(d *domaintimeline.Decision) *model.TimelineDecisionModel {
	return &model.TimelineDecisionModel{
		TimelineID:  d.TimelineID,
		DetectionID: d.DetectionID,
		Action:      string(d.Action),
		Origin:      string(d.Origin),
		Reason:      d.Reason,
	}
}
