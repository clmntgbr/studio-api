package render

import (
	"testing"

	domainclip "go-api/internal/domain/clip"
	domaintimeline "go-api/internal/domain/timeline"

	"github.com/google/uuid"
)

func TestClipWorkSegments_AppliesKeepCuts(t *testing.T) {
	mediaID := uuid.New()
	timeline := []domaintimeline.Segment{
		{MediaFileID: mediaID, SourceStartMs: 0, SourceEndMs: 2000, OutputStartMs: 0, OutputEndMs: 2000},
		// silence gap 2000–5000 removed from KEEP timeline
		{MediaFileID: mediaID, SourceStartMs: 5000, SourceEndMs: 10000, OutputStartMs: 2000, OutputEndMs: 7000},
	}
	clip := &domainclip.Clip{
		MediaFileID:   mediaID,
		SourceStartMs: 1000,
		SourceEndMs:   8000,
	}

	got, err := clipWorkSegments(timeline, clip)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("len=%d want 2 (silence gap skipped)", len(got))
	}
	if got[0].SourceStartMs != 1000 || got[0].SourceEndMs != 2000 {
		t.Fatalf("first=%#v", got[0])
	}
	if got[1].SourceStartMs != 5000 || got[1].SourceEndMs != 8000 {
		t.Fatalf("second=%#v", got[1])
	}
	if got[0].OutputStartMs != 0 || got[1].OutputStartMs != 1000 {
		t.Fatalf("output rebase: %#v %#v", got[0], got[1])
	}
}

func TestClipWorkSegments_NilClipPassthrough(t *testing.T) {
	mediaID := uuid.New()
	timeline := []domaintimeline.Segment{
		{MediaFileID: mediaID, SourceStartMs: 0, SourceEndMs: 1000, OutputStartMs: 0, OutputEndMs: 1000},
	}
	got, err := clipWorkSegments(timeline, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].SourceEndMs != 1000 {
		t.Fatalf("%#v", got)
	}
}
