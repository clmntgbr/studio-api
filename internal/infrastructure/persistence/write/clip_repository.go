package write

import (
	"context"

	domainclip "go-api/internal/domain/clip"
	"go-api/internal/infrastructure/persistence/dbtype"
	"go-api/internal/infrastructure/persistence/model"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

type clipWriteRepository struct {
	db *gorm.DB
}

func NewClipWriteRepository(db *gorm.DB) domainclip.WriteRepository {
	return &clipWriteRepository{db: db}
}

func (r *clipWriteRepository) Save(ctx context.Context, c *domainclip.Clip) error {
	return DBWithContext(ctx, r.db).Create(clipModelFromDomain(c)).Error
}

func (r *clipWriteRepository) Update(ctx context.Context, c *domainclip.Clip) error {
	return DBWithContext(ctx, r.db).Save(clipModelFromDomain(c)).Error
}

func (r *clipWriteRepository) DeleteByMediaAndOrigin(ctx context.Context, mediaFileID uuid.UUID, origin string) error {
	return DBWithContext(ctx, r.db).
		Where("media_file_id = ? AND origin = ?", mediaFileID, origin).
		Delete(&model.ClipModel{}).Error
}

func (r *clipWriteRepository) ListSelectedByMediaAndOrigin(ctx context.Context, mediaFileID uuid.UUID, origin string) ([]domainclip.Clip, error) {
	var rows []model.ClipModel
	err := DBWithContext(ctx, r.db).
		Where("media_file_id = ? AND origin = ? AND selected", mediaFileID, origin).
		Order("source_start_ms ASC").
		Find(&rows).Error
	if err != nil {
		return nil, err
	}
	out := make([]domainclip.Clip, 0, len(rows))
	for _, m := range rows {
		out = append(out, domainclip.Clip{
			ID:            m.ID,
			MediaFileID:   m.MediaFileID,
			SourceStartMs: m.SourceStartMs,
			SourceEndMs:   m.SourceEndMs,
			Origin:        m.Origin,
			Score:         m.Score,
			Hook:          m.Hook,
			Reason:        m.Reason,
			Title:         m.Title,
			Description:   m.Description,
			Hashtags:      []string(m.Hashtags),
			Selected:      m.Selected,
			CreatedAt:     m.CreatedAt,
		})
	}
	return out, nil
}

func (r *clipWriteRepository) DeleteUnselectedByMediaAndOrigin(ctx context.Context, mediaFileID uuid.UUID, origin string) error {
	return DBWithContext(ctx, r.db).
		Where("media_file_id = ? AND origin = ? AND NOT selected", mediaFileID, origin).
		Delete(&model.ClipModel{}).Error
}

func clipModelFromDomain(c *domainclip.Clip) *model.ClipModel {
	tags := c.Hashtags
	if tags == nil {
		tags = []string{}
	}
	return &model.ClipModel{
		ID:            c.ID,
		MediaFileID:   c.MediaFileID,
		SourceStartMs: c.SourceStartMs,
		SourceEndMs:   c.SourceEndMs,
		Origin:        c.Origin,
		Score:         c.Score,
		Hook:          c.Hook,
		Reason:        c.Reason,
		Title:         c.Title,
		Description:   c.Description,
		Hashtags:      dbtype.StringArray(tags),
		Selected:      c.Selected,
		CreatedAt:     c.CreatedAt,
	}
}
