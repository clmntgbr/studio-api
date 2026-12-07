package handler

import (
	"context"

	detectionquery "go-api/internal/application/query/detection"
	domaindetection "go-api/internal/domain/detection"
)

type detectionListHandler interface {
	Handle(ctx context.Context, q detectionquery.ListDetectionsQuery) ([]domaindetection.Detection, error)
}
