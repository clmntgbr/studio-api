package write

import (
	"context"
	"encoding/json"

	domainllmartifact "go-api/internal/domain/llmartifact"
	"go-api/internal/infrastructure/persistence/dbtype"
	"go-api/internal/infrastructure/persistence/model"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

type llmArtifactWriteRepository struct {
	db *gorm.DB
}

func NewLLMArtifactWriteRepository(db *gorm.DB) domainllmartifact.WriteRepository {
	return &llmArtifactWriteRepository{db: db}
}

func (r *llmArtifactWriteRepository) Save(ctx context.Context, a *domainllmartifact.Artifact) error {
	return DBWithContext(ctx, r.db).Create(llmArtifactModelFromDomain(a)).Error
}

func (r *llmArtifactWriteRepository) DeleteByMediaAndKind(ctx context.Context, mediaFileID uuid.UUID, kind string) error {
	return DBWithContext(ctx, r.db).
		Where("media_file_id = ? AND kind = ?", mediaFileID, kind).
		Delete(&model.LLMArtifactModel{}).Error
}

func llmArtifactModelFromDomain(a *domainllmartifact.Artifact) *model.LLMArtifactModel {
	payload := a.Payload
	if len(payload) == 0 {
		payload = json.RawMessage(`{}`)
	}
	return &model.LLMArtifactModel{
		ID:          a.ID,
		MediaFileID: a.MediaFileID,
		Kind:        a.Kind,
		Payload:     dbtype.JSONB(payload),
		Provider:    a.Provider,
		CreatedAt:   a.CreatedAt,
	}
}
