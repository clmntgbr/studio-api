package write

import (
	"context"
	"encoding/json"
	"errors"

	domainsubtitlestyle "go-api/internal/domain/subtitlestyle"
	"go-api/internal/infrastructure/persistence/dbtype"
	"go-api/internal/infrastructure/persistence/model"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

type subtitleStyleWriteRepository struct {
	db *gorm.DB
}

func NewSubtitleStyleWriteRepository(db *gorm.DB) domainsubtitlestyle.WriteRepository {
	return &subtitleStyleWriteRepository{db: db}
}

func (r *subtitleStyleWriteRepository) Save(ctx context.Context, s *domainsubtitlestyle.Style) error {
	return DBWithContext(ctx, r.db).Create(subtitleStyleModelFromDomain(s)).Error
}

func (r *subtitleStyleWriteRepository) Update(ctx context.Context, s *domainsubtitlestyle.Style) error {
	return DBWithContext(ctx, r.db).Save(subtitleStyleModelFromDomain(s)).Error
}

func (r *subtitleStyleWriteRepository) Delete(ctx context.Context, id uuid.UUID) error {
	return DBWithContext(ctx, r.db).Delete(&model.SubtitleStyleModel{}, "id = ?", id).Error
}

func (r *subtitleStyleWriteRepository) GetByID(ctx context.Context, id uuid.UUID) (*domainsubtitlestyle.Style, error) {
	var model model.SubtitleStyleModel
	err := DBWithContext(ctx, r.db).First(&model, "id = ?", id).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return subtitleStyleDomainFromModel(&model), nil
}

func (r *subtitleStyleWriteRepository) GetByIDForOwner(ctx context.Context, id, ownerUserID uuid.UUID) (*domainsubtitlestyle.Style, error) {
	var model model.SubtitleStyleModel
	err := DBWithContext(ctx, r.db).First(&model, "id = ? AND owner_user_id = ?", id, ownerUserID).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return subtitleStyleDomainFromModel(&model), nil
}

func subtitleStyleModelFromDomain(s *domainsubtitlestyle.Style) *model.SubtitleStyleModel {
	settings := s.Settings
	if len(settings) == 0 {
		settings = json.RawMessage(`{}`)
	}
	var wordsPerLine *int16
	if s.WordsPerLine != nil {
		v := int16(*s.WordsPerLine)
		wordsPerLine = &v
	}
	return &model.SubtitleStyleModel{
		ID:             s.ID,
		OwnerUserID:    s.OwnerUserID,
		Name:           s.Name,
		FontFamily:     s.FontFamily,
		FontSize:       s.FontSize,
		BaseColor:      s.BaseColor,
		HighlightColor: s.HighlightColor,
		OutlineColor:   s.OutlineColor,
		OutlineSize:    s.OutlineSize,
		WordsPerLine:   wordsPerLine,
		Position:       s.Position,
		Uppercase:      s.Uppercase,
		Settings:       dbtype.JSONB(settings),
		CreatedAt:      s.CreatedAt,
	}
}

func subtitleStyleDomainFromModel(m *model.SubtitleStyleModel) *domainsubtitlestyle.Style {
	settings := json.RawMessage(m.Settings)
	if len(settings) == 0 {
		settings = json.RawMessage(`{}`)
	}
	var wordsPerLine *int
	if m.WordsPerLine != nil {
		v := int(*m.WordsPerLine)
		wordsPerLine = &v
	}
	return &domainsubtitlestyle.Style{
		ID:             m.ID,
		OwnerUserID:    m.OwnerUserID,
		Name:           m.Name,
		FontFamily:     m.FontFamily,
		FontSize:       m.FontSize,
		BaseColor:      m.BaseColor,
		HighlightColor: m.HighlightColor,
		OutlineColor:   m.OutlineColor,
		OutlineSize:    m.OutlineSize,
		WordsPerLine:   wordsPerLine,
		Position:       m.Position,
		Uppercase:      m.Uppercase,
		Settings:       settings,
		CreatedAt:      m.CreatedAt,
	}
}
