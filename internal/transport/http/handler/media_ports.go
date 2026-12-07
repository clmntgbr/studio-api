package handler

import (
	"context"

	mediacmd "go-api/internal/application/command/media"
	mediaquery "go-api/internal/application/query/media"
	domainmedia "go-api/internal/domain/media"
	"go-api/internal/domain/port"
)

type mediaInitiateUploadHandler interface {
	Handle(ctx context.Context, cmd mediacmd.InitiateUploadCommand) (*mediacmd.InitiateUploadResult, error)
}

type mediaPresignPartsHandler interface {
	Handle(ctx context.Context, cmd mediacmd.PresignPartsCommand) ([]port.UploadPartURL, error)
}

type mediaCompleteUploadHandler interface {
	Handle(ctx context.Context, cmd mediacmd.CompleteUploadCommand) (*domainmedia.MediaFile, error)
}

type mediaFromURLHandler interface {
	Handle(ctx context.Context, cmd mediacmd.FromURLCommand) (*domainmedia.MediaFile, error)
}

type mediaDeleteHandler interface {
	Handle(ctx context.Context, cmd mediacmd.DeleteMediaCommand) error
}

type mediaGetHandler interface {
	Handle(ctx context.Context, q mediaquery.GetMediaQuery) (*domainmedia.FileView, error)
}

type mediaListHandler interface {
	Handle(ctx context.Context, q mediaquery.ListMediaQuery) ([]domainmedia.FileView, int64, error)
}

type mediaUpdateConfigurationHandler interface {
	Handle(ctx context.Context, cmd mediacmd.UpdateConfigurationCommand) (*domainmedia.Configuration, error)
}

type mediaGetConfigurationHandler interface {
	Handle(ctx context.Context, q mediaquery.GetConfigurationQuery) (*domainmedia.Configuration, error)
}

type mediaReanalyzeHandler interface {
	Handle(ctx context.Context, cmd mediacmd.ReanalyzeCommand) error
}

type mediaListStepRunsHandler interface {
	Handle(ctx context.Context, q mediaquery.ListStepRunsQuery) (*mediaquery.ListStepRunsResult, error)
}
