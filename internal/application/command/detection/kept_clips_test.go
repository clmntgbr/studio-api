package detection

import (
	"testing"

	domainclip "go-api/internal/domain/clip"
)

func TestOverlapsKeptClip(t *testing.T) {
	kept := []domainclip.Clip{{SourceStartMs: 60_000, SourceEndMs: 100_000}}
	cases := []struct {
		name       string
		start, end int64
		want       bool
	}{
		{"same range", 60_000, 100_000, true},
		{"shifted by 10s", 70_000, 110_000, true},
		{"mostly outside", 90_000, 150_000, false},
		{"disjoint", 120_000, 160_000, false},
		{"contained short clip", 70_000, 80_000, true},
	}
	for _, c := range cases {
		if got := overlapsKeptClip(kept, c.start, c.end); got != c.want {
			t.Fatalf("%s: got %v want %v", c.name, got, c.want)
		}
	}
}
