package handler

import (
	"context"

	subtitlestylecmd "go-api/internal/application/command/subtitlestyle"
	subtitlestylequery "go-api/internal/application/query/subtitlestyle"
	domainsubtitlestyle "go-api/internal/domain/subtitlestyle"
)

type subtitleStyleCreateHandler interface {
	Handle(ctx context.Context, cmd subtitlestylecmd.CreateCommand) (*domainsubtitlestyle.Style, error)
}

type subtitleStyleUpdateHandler interface {
	Handle(ctx context.Context, cmd subtitlestylecmd.UpdateCommand) (*domainsubtitlestyle.Style, error)
}

type subtitleStyleDeleteHandler interface {
	Handle(ctx context.Context, cmd subtitlestylecmd.DeleteCommand) error
}

type subtitleStyleGetHandler interface {
	Handle(ctx context.Context, q subtitlestylequery.GetQuery) (*domainsubtitlestyle.Style, error)
}

type subtitleStyleListHandler interface {
	Handle(ctx context.Context, q subtitlestylequery.ListQuery) ([]domainsubtitlestyle.Style, error)
}
