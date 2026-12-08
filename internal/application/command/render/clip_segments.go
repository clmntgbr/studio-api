package render

import (
	"go-api/internal/application/apperr"
	domainclip "go-api/internal/domain/clip"
	domaintimeline "go-api/internal/domain/timeline"
	"go-api/internal/domain/timeline/engine"
)

// clipWorkSegments intersects the media KEEP timeline with the clip source window
// so clip encodes skip the same silences / fillers / … as the master.
func clipWorkSegments(
	timelineSegs []domaintimeline.Segment,
	clip *domainclip.Clip,
) ([]domaintimeline.Segment, error) {
	if clip == nil {
		return timelineSegs, nil
	}
	eng := make([]engine.Segment, 0, len(timelineSegs))
	for _, s := range timelineSegs {
		eng = append(eng, engine.Segment{
			MediaFileID:   s.MediaFileID,
			SourceStartMs: s.SourceStartMs,
			SourceEndMs:   s.SourceEndMs,
			OutputStartMs: s.OutputStartMs,
			OutputEndMs:   s.OutputEndMs,
		})
	}
	window := engine.ClipWindow(eng, clip.MediaFileID, clip.SourceStartMs, clip.SourceEndMs)
	if len(window) == 0 {
		return nil, apperr.NotFound("clip has no overlapping timeline segments")
	}
	out := make([]domaintimeline.Segment, 0, len(window))
	for _, s := range window {
		out = append(out, domaintimeline.Segment{
			MediaFileID:   s.MediaFileID,
			SourceStartMs: s.SourceStartMs,
			SourceEndMs:   s.SourceEndMs,
			OutputStartMs: s.OutputStartMs,
			OutputEndMs:   s.OutputEndMs,
		})
	}
	return out, nil
}
