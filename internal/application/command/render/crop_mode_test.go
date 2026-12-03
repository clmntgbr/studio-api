package render

import "testing"

func TestEffectiveCropMode_LandscapeBlurFill(t *testing.T) {
	got := EffectiveCropMode("none", 1920, 1080, "16:9", true)
	if got != "fit_blur" {
		t.Fatalf("got %q", got)
	}
}

func TestEffectiveCropMode_OffKeepsNone(t *testing.T) {
	got := EffectiveCropMode("none", 1920, 1080, "16:9", false)
	if got != "none" {
		t.Fatalf("got %q", got)
	}
}

func TestEffectiveCropMode_PortraitIgnoresBlurFill(t *testing.T) {
	got := EffectiveCropMode("none", 1080, 1920, "9:16", true)
	if got != "none" {
		t.Fatalf("got %q", got)
	}
}

func TestEffectiveCropMode_FaceTrackUntouched(t *testing.T) {
	got := EffectiveCropMode("face_track", 1920, 1080, "16:9", true)
	if got != "face_track" {
		t.Fatalf("got %q", got)
	}
}
