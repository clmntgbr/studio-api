package llmworker

import (
	"fmt"
	"testing"
)

// speech builds `sentences` sentences of `perSentence` words, 400ms per word
// (300ms spoken + 100ms gap) and a `pauseMs` pause after each sentence.
func speech(sentences, perSentence int, pauseMs int64) []Word {
	words := make([]Word, 0, sentences*perSentence)
	var t int64
	for s := 0; s < sentences; s++ {
		for w := 0; w < perSentence; w++ {
			text := fmt.Sprintf("w%d_%d", s, w)
			if w == perSentence-1 {
				text += "."
			}
			words = append(words, Word{Text: text, SourceStartMs: t, SourceEndMs: t + 300})
			t += 400
		}
		t += pauseMs
	}
	return words
}

func TestMaxClipsFor(t *testing.T) {
	cases := map[int64]int{
		6 * 60_000:   5,
		40 * 60_000:  8,
		60 * 60_000:  12,
		200 * 60_000: 20,
	}
	for ms, want := range cases {
		if got := MaxClipsFor(ms); got != want {
			t.Fatalf("MaxClipsFor(%d)=%d want %d", ms, got, want)
		}
	}
}

func TestPostProcessClips_SnapsToSentencesWithPadding(t *testing.T) {
	words := speech(40, 10, 200) // 10-word sentences, ~4.2s each
	// LLM range starts mid-sentence 3 (word 33) and ends mid-sentence 12.
	hits := []ClipHit{{SourceStartMs: words[33].SourceStartMs, SourceEndMs: words[125].SourceEndMs, Score: 0.8}}
	out := PostProcessClips(words, hits)
	if len(out) != 1 {
		t.Fatalf("clips=%d", len(out))
	}
	c := out[0]
	startWord, endWord := -1, -1
	for i, w := range words {
		if w.SourceStartMs >= c.SourceStartMs && startWord < 0 {
			startWord = i
		}
		if w.SourceEndMs <= c.SourceEndMs {
			endWord = i
		}
	}
	if startWord%10 != 0 {
		t.Fatalf("clip starts mid-sentence at word %d", startWord)
	}
	if !isSentenceEnd(words[endWord].Text) {
		t.Fatalf("clip ends mid-sentence at word %d (%s)", endWord, words[endWord].Text)
	}
	if c.SourceStartMs >= words[startWord].SourceStartMs && startWord > 0 {
		t.Fatalf("no lead-in: start=%d word=%d", c.SourceStartMs, words[startWord].SourceStartMs)
	}
	if c.SourceEndMs <= words[endWord].SourceEndMs {
		t.Fatalf("no tail padding")
	}
	if c.SourceStartMs < words[startWord-1].SourceEndMs {
		t.Fatalf("lead-in runs into previous word")
	}
}

func TestPostProcessClips_GrowsShortClipBySpokenTime(t *testing.T) {
	// 2s pauses between sentences: source time over-counts what survives cuts.
	words := speech(60, 10, 2_000)
	hits := []ClipHit{{SourceStartMs: words[100].SourceStartMs, SourceEndMs: words[159].SourceEndMs, Score: 0.7}}
	out := PostProcessClips(words, hits)
	if len(out) != 1 {
		t.Fatalf("clips=%d", len(out))
	}
	first, last := -1, -1
	for i, w := range words {
		if w.SourceStartMs >= out[0].SourceStartMs && first < 0 {
			first = i
		}
		if w.SourceEndMs <= out[0].SourceEndMs {
			last = i
		}
	}
	spoken := spokenMs(words, first, last)
	source := words[last].SourceEndMs - words[first].SourceStartMs
	if spoken < ViralClipMinMs {
		t.Fatalf("spoken=%d below min", spoken)
	}
	if source <= spoken {
		t.Fatalf("expected pauses to be discounted (source=%d spoken=%d)", source, spoken)
	}
}

func TestPostProcessClips_DropsDuplicatesAndCaps(t *testing.T) {
	words := speech(200, 10, 200) // ~14 min → cap 5
	var hits []ClipHit
	for i := 0; i < 9; i++ {
		start := words[i*200].SourceStartMs
		hits = append(hits, ClipHit{SourceStartMs: start, SourceEndMs: start + 40_000, Score: float64(i) / 10})
	}
	// Near-duplicate of the strongest clip, weaker score.
	hits = append(hits, ClipHit{SourceStartMs: hits[8].SourceStartMs + 2_000, SourceEndMs: hits[8].SourceEndMs + 2_000, Score: 0.75})
	out := PostProcessClips(words, hits)
	if len(out) != MaxClipsFor(words[len(words)-1].SourceEndMs) {
		t.Fatalf("clips=%d", len(out))
	}
	for _, c := range out {
		if c.Score == 0.75 {
			t.Fatal("duplicate kept")
		}
		if c.Score < 0.4 {
			t.Fatalf("weak clip %.2f kept over stronger ones", c.Score)
		}
	}
	for i := 1; i < len(out); i++ {
		if out[i].SourceStartMs < out[i-1].SourceStartMs {
			t.Fatal("not sorted by start")
		}
	}
}

func TestPostProcessClips_UnpunctuatedUsesPauses(t *testing.T) {
	words := make([]Word, 0, 300)
	var ms int64
	for i := 0; i < 300; i++ {
		words = append(words, Word{Text: "w", SourceStartMs: ms, SourceEndMs: ms + 300})
		ms += 400
		if i%12 == 11 {
			ms += 1_500 // pause = sentence boundary
		}
	}
	out := PostProcessClips(words, []ClipHit{{SourceStartMs: words[30].SourceStartMs, SourceEndMs: words[130].SourceEndMs, Score: 0.6}})
	if len(out) != 1 {
		t.Fatalf("clips=%d", len(out))
	}
	for i, w := range words {
		if w.SourceStartMs >= out[0].SourceStartMs {
			if i%12 != 0 {
				t.Fatalf("start word %d is not after a pause", i)
			}
			break
		}
	}
}

func TestPostProcessClips_DropsRunOnSentenceOverMax(t *testing.T) {
	// One ~120s sentence (300 words, no punctuation inside), then normal ones.
	words := speech(1, 300, 200)
	words = append(words, speech(20, 10, 200)...)
	for i := 300; i < len(words); i++ {
		words[i].SourceStartMs += 121_000
		words[i].SourceEndMs += 121_000
	}
	out := PostProcessClips(words, []ClipHit{{SourceStartMs: 0, SourceEndMs: 60_000, Score: 0.9}})
	for _, c := range out {
		if c.SourceStartMs < 120_000 {
			t.Fatalf("run-on sentence kept: %+v", c)
		}
	}
}
