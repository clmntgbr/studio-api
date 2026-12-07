package handler

import (
	"context"

	domainoutputpreset "go-api/internal/domain/outputpreset"
)

type outputPresetListHandler interface {
	Handle(ctx context.Context) ([]domainoutputpreset.Preset, error)
}
