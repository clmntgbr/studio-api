package handler

import (
	"context"

	llmartifactquery "go-api/internal/application/query/llmartifact"
	domainllmartifact "go-api/internal/domain/llmartifact"
)

type llmArtifactListHandler interface {
	Handle(ctx context.Context, q llmartifactquery.ListQuery) ([]domainllmartifact.Artifact, error)
}
