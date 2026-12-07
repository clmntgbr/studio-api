package handler

import (
	"context"

	clipcmd "go-api/internal/application/command/clip"
	rendercmd "go-api/internal/application/command/render"
	clipquery "go-api/internal/application/query/clip"
	domainclip "go-api/internal/domain/clip"
	domainrender "go-api/internal/domain/render"
)

type clipListHandler interface {
	Handle(ctx context.Context, q clipquery.ListQuery) ([]domainclip.Clip, error)
}

type clipCreateHandler interface {
	Handle(ctx context.Context, cmd clipcmd.CreateCommand) (*domainclip.Clip, error)
}

type clipUpdateHandler interface {
	Handle(ctx context.Context, cmd clipcmd.UpdateCommand) (*domainclip.Clip, error)
}

type clipAnalyzeHandler interface {
	Handle(ctx context.Context, cmd clipcmd.AnalyzeCommand) error
}

type clipGetHandler interface {
	Handle(ctx context.Context, q clipquery.GetQuery) (*domainclip.Clip, error)
}

type clipRenderHandler interface {
	Handle(ctx context.Context, cmd rendercmd.CreateCommand) (*domainrender.Render, error)
}
