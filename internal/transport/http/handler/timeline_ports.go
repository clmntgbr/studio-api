package handler

import (
	"context"

	timelinecmd "go-api/internal/application/command/timeline"
	timelinequery "go-api/internal/application/query/timeline"
	domaintimeline "go-api/internal/domain/timeline"
)

type timelinePreviewHandler interface {
	Handle(ctx context.Context, cmd timelinecmd.PreviewCommand) (*timelinecmd.PreviewResult, error)
}

type timelineValidateHandler interface {
	Handle(ctx context.Context, cmd timelinecmd.ValidateCommand) (*domaintimeline.Timeline, error)
}

type timelineGetHandler interface {
	Handle(ctx context.Context, q timelinequery.GetTimelineQuery) (*timelinequery.TimelineView, error)
}

type timelineListVersionsHandler interface {
	Handle(ctx context.Context, q timelinequery.ListVersionsQuery) ([]domaintimeline.Timeline, error)
}

type timelineGetSubtitlesHandler interface {
	Handle(ctx context.Context, q timelinequery.GetSubtitlesQuery) (string, string, error)
}

type timelineGetExportHandler interface {
	Handle(ctx context.Context, q timelinequery.GetExportQuery) (body string, contentType string, filename string, err error)
}
