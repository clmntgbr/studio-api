package engine

import (
	"testing"

	"github.com/google/uuid"
)

func TestBuild_SilencePaddingAndKeep(t *testing.T) {
	mediaID := uuid.New()
	detID := uuid.New()
	out := Build(Input{
		MediaID:    mediaID,
		DurationMs: 10_000,
		Detections: []Detection{{
			ID: detID, Kind: KindSilence, SourceStartMs: 2000, SourceEndMs: 5000,
		}},
		Config: Config{
			SilenceEnabled:       true,
			SilenceMinDurationMs: 500,
			PaddingBeforeMs:      100,
			PaddingAfterMs:       200,
			SpeechMinDurationMs:  100,
			CutContextMs:         0,
		},
	})
	if len(out.Decisions) != 1 || out.Decisions[0].Action != ActionRemove {
		t.Fatalf("decision=%+v", out.Decisions)
	}
	// silence shrinks to 2200..4900 → keeps 0..2200 and 4900..10000
	if len(out.Segments) != 2 {
		t.Fatalf("segments=%d %#v", len(out.Segments), out.Segments)
	}
	if out.Segments[0].SourceStartMs != 0 || out.Segments[0].SourceEndMs != 2200 {
		t.Fatalf("seg0=%+v", out.Segments[0])
	}
	if out.Segments[1].SourceStartMs != 4900 || out.Segments[1].SourceEndMs != 10_000 {
		t.Fatalf("seg1=%+v", out.Segments[1])
	}
	if out.DurationMs != 2200+(10_000-4900) {
		t.Fatalf("duration=%d", out.DurationMs)
	}
	if out.Fingerprint == "" {
		t.Fatal("empty fingerprint")
	}
}

func TestBuild_CutContextPullsNextStartEarlier(t *testing.T) {
	mediaID := uuid.New()
	out := Build(Input{
		MediaID:    mediaID,
		DurationMs: 20_000,
		Detections: []Detection{{
			ID: uuid.New(), Kind: KindSilence, SourceStartMs: 5000, SourceEndMs: 12_000,
		}},
		Config: Config{
			SilenceEnabled:       true,
			SilenceMinDurationMs: 500,
			PaddingBeforeMs:      0,
			PaddingAfterMs:       0,
			SpeechMinDurationMs:  100,
			CutContextMs:         2000,
		},
	})
	// remove 5000..12000 → keeps 0..5000 and 12000..20000; context pulls seg1 to 10000
	if len(out.Segments) != 2 {
		t.Fatalf("segments=%d %#v", len(out.Segments), out.Segments)
	}
	if out.Segments[1].SourceStartMs != 10_000 || out.Segments[1].SourceEndMs != 20_000 {
		t.Fatalf("seg1=%+v", out.Segments[1])
	}
}

func TestBuild_KeepOverridePreservesSilence(t *testing.T) {
	mediaID := uuid.New()
	detID := uuid.New()
	kind := KindSilence
	out := Build(Input{
		MediaID:    mediaID,
		DurationMs: 5000,
		Detections: []Detection{{
			ID: detID, Kind: KindSilence, SourceStartMs: 1000, SourceEndMs: 3000,
		}},
		Overrides: []Override{{
			ID: uuid.New(), Kind: &kind, Action: ActionKeep, SourceStartMs: 1000, SourceEndMs: 3000,
		}},
		Config: Config{SilenceEnabled: true, SilenceMinDurationMs: 100, SpeechMinDurationMs: 50},
	})
	if out.Decisions[0].Action != ActionKeep || out.Decisions[0].Origin != "user" {
		t.Fatalf("decision=%+v", out.Decisions[0])
	}
	if len(out.Segments) != 1 || out.Segments[0].SourceStartMs != 0 || out.Segments[0].SourceEndMs != 5000 {
		t.Fatalf("segments=%#v", out.Segments)
	}
}

func TestBuild_KeepOverrideSurvivesShiftedDetection(t *testing.T) {
	// After a threshold re-run, detection bounds move slightly; keep still matches via ≥50% overlap.
	kind := KindFiller
	out := Build(Input{
		MediaID:    uuid.New(),
		DurationMs: 5000,
		Detections: []Detection{{
			ID: uuid.New(), Kind: KindFiller, SourceStartMs: 1100, SourceEndMs: 2900,
		}},
		Overrides: []Override{{
			ID: uuid.New(), Kind: &kind, Action: ActionKeep, SourceStartMs: 1000, SourceEndMs: 3000,
		}},
		Config: Config{SilenceEnabled: false, SpeechMinDurationMs: 50},
	})
	if len(out.Decisions) != 1 || out.Decisions[0].Action != ActionKeep || out.Decisions[0].Origin != "user" {
		t.Fatalf("decision=%+v", out.Decisions)
	}
}

func TestBuild_ShortSilenceIgnored(t *testing.T) {
	out := Build(Input{
		MediaID:    uuid.New(),
		DurationMs: 3000,
		Detections: []Detection{{
			ID: uuid.New(), Kind: KindSilence, SourceStartMs: 1000, SourceEndMs: 1200,
		}},
		Config: Config{SilenceEnabled: true, SilenceMinDurationMs: 500, SpeechMinDurationMs: 50},
	})
	if len(out.Segments) != 1 || out.DurationMs != 3000 {
		t.Fatalf("segments=%#v dur=%d", out.Segments, out.DurationMs)
	}
}

func TestBuild_SpeechSpansProtectQuietWordsFromSilence(t *testing.T) {
	// Aggressive silence covers 2s..8s, but transcript has words at 4s..6s.
	out := Build(Input{
		MediaID:    uuid.New(),
		DurationMs: 10_000,
		Detections: []Detection{{
			ID: uuid.New(), Kind: KindSilence, SourceStartMs: 2000, SourceEndMs: 8000,
		}},
		SpeechSpans: []SpeechSpan{
			{StartMs: 4000, EndMs: 4500},
			{StartMs: 5000, EndMs: 6000},
		},
		Config: Config{
			SilenceEnabled:       true,
			SilenceMinDurationMs: 500,
			PaddingBeforeMs:      0,
			PaddingAfterMs:       0,
			SpeechMinDurationMs:  100,
			CutContextMs:         0,
		},
	})
	// Protected speech (~3920..6080 with pad) splits the silence cut.
	if len(out.Segments) < 3 {
		t.Fatalf("expected speech island kept, segments=%#v", out.Segments)
	}
	var hasSpeechIsland bool
	for _, s := range out.Segments {
		if s.SourceStartMs <= 4000 && s.SourceEndMs >= 6000 {
			hasSpeechIsland = true
			break
		}
	}
	if !hasSpeechIsland {
		t.Fatalf("speech island missing: %#v", out.Segments)
	}
}

func TestBuild_SpeechSpansDoNotBlockFillerCuts(t *testing.T) {
	fillerID := uuid.New()
	// Short filler (300ms) abutting the next word — must survive speech-min merge + cut context.
	out := Build(Input{
		MediaID:    uuid.New(),
		DurationMs: 10_000,
		Detections: []Detection{
			{ID: uuid.New(), Kind: KindSilence, SourceStartMs: 2000, SourceEndMs: 8000},
			{ID: fillerID, Kind: KindFiller, SourceStartMs: 4500, SourceEndMs: 4800},
		},
		SpeechSpans: []SpeechSpan{
			{StartMs: 4000, EndMs: 4500},
			{StartMs: 4500, EndMs: 4800}, // filler word itself
			{StartMs: 4800, EndMs: 6000},
		},
		Config: Config{
			SilenceEnabled:       true,
			SilenceMinDurationMs: 500,
			PaddingBeforeMs:      0,
			PaddingAfterMs:       0,
			SpeechMinDurationMs:  300,
			CutContextMs:         250,
		},
	})
	for _, s := range out.Segments {
		if overlapMs(s.SourceStartMs, s.SourceEndMs, 4500, 4800) > 0 {
			t.Fatalf("filler span still kept in segment %#v", s)
		}
	}
	var fillerRemoved bool
	for _, d := range out.Decisions {
		if d.DetectionID == fillerID && d.Action == ActionRemove {
			fillerRemoved = true
		}
	}
	if !fillerRemoved {
		t.Fatalf("expected filler remove decision, got %#v", out.Decisions)
	}
}
