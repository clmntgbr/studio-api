package handler

import (
	"context"

	transcriptquery "go-api/internal/application/query/transcript"
)

type transcriptGetHandler interface {
	Handle(ctx context.Context, q transcriptquery.GetTranscriptQuery) (*transcriptquery.TranscriptView, error)
}

type transcriptGetSRTHandler interface {
	Handle(ctx context.Context, q transcriptquery.GetSRTQuery) (string, error)
}
