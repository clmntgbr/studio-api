package handler

import (
	"context"

	rendercmd "go-api/internal/application/command/render"
	renderquery "go-api/internal/application/query/render"
	domainrender "go-api/internal/domain/render"
)

type renderCreateHandler interface {
	Handle(ctx context.Context, cmd rendercmd.CreateCommand) (*domainrender.Render, error)
}

type renderCreateBatchHandler interface {
	Handle(ctx context.Context, cmd rendercmd.CreateBatchCommand) (*domainrender.Batch, error)
}

type renderCancelHandler interface {
	Handle(ctx context.Context, cmd rendercmd.CancelCommand) (*domainrender.Render, error)
}

type renderGetHandler interface {
	Handle(ctx context.Context, q renderquery.GetQuery) (*domainrender.Render, error)
}

type renderListHandler interface {
	Handle(ctx context.Context, q renderquery.ListQuery) ([]domainrender.Batch, error)
}

type renderDownloadHandler interface {
	Handle(ctx context.Context, q renderquery.DownloadQuery) (*renderquery.DownloadResult, error)
}
