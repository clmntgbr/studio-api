package media

import (
	"errors"
	"testing"
	"time"
)

type fixedClock struct{}

func (fixedClock) Now() time.Time { return time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC) }

var allStatuses = []Status{StatusPending, StatusUploading, StatusFetching, StatusProcessing, StatusReady, StatusRendering, StatusFailed}

func TestTransitions(t *testing.T) {
	clk := fixedClock{}
	tests := []struct {
		name    string
		to      Status
		allowed []Status
		apply   func(m *MediaFile) error
	}{
		{"MarkSourceReady", StatusProcessing, []Status{StatusPending, StatusUploading, StatusFetching}, func(m *MediaFile) error { return m.MarkSourceReady(clk, "media/x/source/a.mp4") }},
		{"MarkReady", StatusReady, []Status{StatusProcessing}, func(m *MediaFile) error { return m.MarkReady(clk) }},
		{"MarkProcessing", StatusProcessing, []Status{StatusReady, StatusRendering}, func(m *MediaFile) error { return m.MarkProcessing(clk) }},
		{"MarkRendering", StatusRendering, []Status{StatusReady}, func(m *MediaFile) error { return m.MarkRendering(clk) }},
		{"ReturnToReady", StatusReady, []Status{StatusRendering}, func(m *MediaFile) error { return m.ReturnToReady(clk) }},
		{"MarkFailed", StatusFailed, []Status{StatusPending, StatusUploading, StatusFetching, StatusRendering}, func(m *MediaFile) error { return m.MarkFailed(clk) }},
	}
	for _, tt := range tests {
		for _, from := range allStatuses {
			allowed := false
			for _, a := range tt.allowed {
				allowed = allowed || a == from
			}
			t.Run(tt.name+"/from_"+string(from), func(t *testing.T) {
				m := &MediaFile{Status: from}
				err := tt.apply(m)
				switch {
				case allowed && err != nil:
					t.Fatalf("unexpected error: %v", err)
				case allowed && m.Status != tt.to:
					t.Fatalf("status = %s, want %s", m.Status, tt.to)
				case !allowed && !errors.Is(err, ErrInvalidTransition):
					t.Fatalf("err = %v, want ErrInvalidTransition", err)
				case !allowed && m.Status != from:
					t.Fatalf("status changed to %s on a refused transition", m.Status)
				}
			})
		}
	}
}
