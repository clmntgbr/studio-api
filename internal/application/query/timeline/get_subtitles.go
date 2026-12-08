package timeline

import (
	"context"

	"go-api/internal/application/apperr"
	mediacmd "go-api/internal/application/command/media"
	domainmedia "go-api/internal/domain/media"
	domainsubtitlestyle "go-api/internal/domain/subtitlestyle"
	domaintimeline "go-api/internal/domain/timeline"
	"go-api/internal/domain/timeline/engine"
	"go-api/internal/domain/timeline/subtitles"
	domaintranscript "go-api/internal/domain/transcript"

	"github.com/google/uuid"
)

type GetSubtitlesQuery struct {
	OwnerUserID uuid.UUID // zero skips ownership (internal render burn-in)
	MediaID     uuid.UUID
	StyleID     *uuid.UUID
	Format      string // ass | srt
	// Optional PlayRes override (render burn-in uses the output preset size).
	PlayResX int
	PlayResY int
	// Optional SourceTime window for clip renders (rebased to output 0).
	ClipMediaID *uuid.UUID
	ClipStartMs *int64
	ClipEndMs   *int64
}

type GetSubtitlesHandler struct {
	timelines   domaintimeline.ReadRepository
	styles      domainsubtitlestyle.WriteRepository
	transcripts domaintranscript.ReadRepository
	media       domainmedia.WriteRepository
}

func NewGetSubtitlesHandler(
	timelines domaintimeline.ReadRepository,
	styles domainsubtitlestyle.WriteRepository,
	transcripts domaintranscript.ReadRepository,
	media domainmedia.WriteRepository,
) *GetSubtitlesHandler {
	return &GetSubtitlesHandler{
		timelines:   timelines,
		styles:      styles,
		transcripts: transcripts,
		media:       media,
	}
}

func (h *GetSubtitlesHandler) Handle(ctx context.Context, q GetSubtitlesQuery) (string, string, error) {
	format := q.Format
	if format == "" {
		format = "ass"
	}
	if format != "ass" && format != "srt" {
		return "", "", apperr.Invalid("format must be ass or srt")
	}
	if q.OwnerUserID != uuid.Nil && h.media != nil {
		if _, err := mediacmd.RequireOwned(ctx, h.media, q.MediaID, q.OwnerUserID); err != nil {
			return "", "", err
		}
	}

	t, err := h.timelines.FindHeadByMedia(ctx, q.MediaID)
	if err != nil {
		return "", "", err
	}
	if t == nil {
		return "", "", domaintimeline.ErrNotFound
	}
	segments, err := h.timelines.ListSegments(ctx, t.ID)
	if err != nil {
		return "", "", err
	}
	if len(segments) == 0 {
		return "", "", apperr.NotFound("timeline has no segments")
	}

	var style *domainsubtitlestyle.Style
	if q.StyleID != nil {
		style, err = h.styles.GetByID(ctx, *q.StyleID)
		if err != nil {
			return "", "", err
		}
		if style == nil {
			return "", "", domainsubtitlestyle.ErrNotFound
		}
	}

	engSegs := make([]engine.Segment, 0, len(segments))
	for _, s := range segments {
		engSegs = append(engSegs, engine.Segment{
			MediaFileID:   s.MediaFileID,
			SourceStartMs: s.SourceStartMs,
			SourceEndMs:   s.SourceEndMs,
			OutputStartMs: s.OutputStartMs,
			OutputEndMs:   s.OutputEndMs,
		})
	}
	if q.ClipMediaID != nil && q.ClipStartMs != nil && q.ClipEndMs != nil {
		// Match clip encode: KEEP timeline cuts (silences / fillers / …) inside the clip window.
		engSegs = engine.ClipWindow(engSegs, *q.ClipMediaID, *q.ClipStartMs, *q.ClipEndMs)
		if len(engSegs) == 0 {
			return "", "", apperr.NotFound("clip has no overlapping timeline segments")
		}
	}
	mediaSeen := make(map[uuid.UUID]struct{})
	mediaIDs := make([]uuid.UUID, 0)
	for _, s := range engSegs {
		if _, ok := mediaSeen[s.MediaFileID]; !ok {
			mediaSeen[s.MediaFileID] = struct{}{}
			mediaIDs = append(mediaIDs, s.MediaFileID)
		}
	}

	words := make([]subtitles.Word, 0)
	foundTranscript := false
	for _, mediaID := range mediaIDs {
		tr, err := h.transcripts.FindByMediaID(ctx, mediaID)
		if err != nil {
			return "", "", err
		}
		if tr == nil {
			continue
		}
		foundTranscript = true
		list, err := h.transcripts.ListWords(ctx, tr.ID)
		if err != nil {
			return "", "", err
		}
		for _, w := range list {
			words = append(words, subtitles.Word{
				MediaFileID:   mediaID,
				Text:          w.Text,
				SourceStartMs: w.SourceStartMs,
				SourceEndMs:   w.SourceEndMs,
			})
		}
	}
	if !foundTranscript {
		return "", "", apperr.NotFound("Transcript not found")
	}

	timed := subtitles.RemapWords(words, engSegs)
	genStyle := subtitles.FromDomain(style)
	if q.PlayResX > 0 {
		genStyle.PlayResX = q.PlayResX
	}
	if q.PlayResY > 0 {
		genStyle.PlayResY = q.PlayResY
	}
	var body string
	var contentType string
	switch format {
	case "srt":
		body = subtitles.GenerateSRT(timed, genStyle)
		contentType = "application/x-subrip"
	default:
		body = subtitles.GenerateASS(timed, genStyle)
		contentType = "text/x-ssa"
	}
	return body, contentType, nil
}
