package llmworker

import (
	"math"
	"sort"
)

// Clip shaping shared by every analyzer (OpenAI-compatible, mocks).
//
// The LLM only proposes rough ranges. Here we:
//   - snap both edges onto sentence boundaries,
//   - grow / shrink by whole sentences toward the viral duration band,
//     measured in *estimated spoken time* (long pauses collapsed, since the
//     silence step will cut them out of the rendered clip),
//   - add a little breath before / after the edge words,
//   - drop overlapping duplicates (strongest wins) and cap the count.
const (
	// Long pauses are cut by the silence step; count them as this much.
	spokenGapThresholdMs int64 = 500
	spokenGapKeptMs      int64 = 300
	// Hard source-time ceiling, whatever the spoken estimate says.
	clipSourceHardMaxMs int64 = 180_000
	// How far the LLM edge may be moved to reach a sentence boundary.
	sentenceSnapMs int64 = 8_000
	// Breath around the edge words (never into the neighbour word).
	clipLeadInMs  int64 = 100
	clipTailPadMs int64 = 350
	// A candidate overlapping a stronger one by more than this share of the
	// shorter clip is a duplicate.
	clipMaxOverlapShare = 1.0 / 3.0
	// Clip count: one per this much media, clamped to [min, max].
	clipsPerMediaMs int64 = 5 * 60_000
	minClipCount          = 5
	maxClipCount          = 20
	// Unpunctuated transcripts: a pause this long ends a "sentence".
	pauseSentenceGapMs int64 = 1_000
)

// MaxClipsFor returns the clip cap for a media of this duration:
// one per 5 minutes, at least 5, at most 20. It is a cap, never a target.
func MaxClipsFor(durationMs int64) int {
	n := int(math.Round(float64(durationMs) / float64(clipsPerMediaMs)))
	if n < minClipCount {
		n = minClipCount
	}
	if n > maxClipCount {
		n = maxClipCount
	}
	return n
}

type sentence struct{ first, last int }

// splitSentences groups word indices into sentences. Punctuation drives it;
// a transcript with (almost) none falls back to long pauses.
func splitSentences(words []Word) []sentence {
	if len(words) == 0 {
		return nil
	}
	ends := 0
	for _, w := range words {
		if isSentenceEnd(w.Text) {
			ends++
		}
	}
	punctuated := ends*40 >= len(words)
	out := make([]sentence, 0, ends+1)
	start := 0
	for i := range words {
		boundary := i == len(words)-1
		if !boundary {
			if punctuated {
				boundary = isSentenceEnd(words[i].Text)
			} else {
				boundary = words[i+1].SourceStartMs-words[i].SourceEndMs >= pauseSentenceGapMs
			}
		}
		if boundary {
			out = append(out, sentence{first: start, last: i})
			start = i + 1
		}
	}
	return out
}

// spokenMs estimates the clip length once the silence step has cut long pauses.
func spokenMs(words []Word, first, last int) int64 {
	if first < 0 || last < first || last >= len(words) {
		return 0
	}
	var total int64
	for i := first; i <= last; i++ {
		if d := words[i].SourceEndMs - words[i].SourceStartMs; d > 0 {
			total += d
		}
		if i < last {
			gap := words[i+1].SourceStartMs - words[i].SourceEndMs
			switch {
			case gap <= 0:
			case gap > spokenGapThresholdMs:
				total += spokenGapKeptMs
			default:
				total += gap
			}
		}
	}
	return total
}

// sentenceAt returns the index of the sentence holding word i.
func sentenceAt(sents []sentence, i int) int {
	return sort.Search(len(sents), func(k int) bool { return sents[k].last >= i })
}

// snapToSentences maps an LLM range onto [firstSentence, lastSentence].
func snapToSentences(words []Word, sents []sentence, startMs, endMs int64) (int, int, bool) {
	first, last, ok := ResolveBounds(words, startMs, endMs)
	if !ok {
		return 0, 0, false
	}
	s := sentenceAt(sents, first)
	// The LLM edge often sits just before the next sentence: take whichever
	// sentence start is closest (within the snap distance).
	if s+1 < len(sents) {
		cur := words[sents[s].first].SourceStartMs
		next := words[sents[s+1].first].SourceStartMs
		if abs64(next-startMs) < abs64(cur-startMs) && next-startMs <= sentenceSnapMs && sents[s+1].first <= last {
			s++
		}
	}
	if startMs-words[sents[s].first].SourceStartMs > sentenceSnapMs && s+1 < len(sents) && sents[s+1].first <= last {
		s++
	}
	e := sentenceAt(sents, last)
	// Don't drag the end far past the LLM edge for a runaway sentence.
	if e > s && words[sents[e].last].SourceEndMs-endMs > sentenceSnapMs {
		e--
	}
	if e < s {
		e = s
	}
	return s, e, true
}

// fitSentenceBand grows / shrinks whole sentences toward the spoken band.
func fitSentenceBand(words []Word, sents []sentence, s, e int) (int, int) {
	spoken := func() int64 { return spokenMs(words, sents[s].first, sents[e].last) }
	source := func() int64 {
		return words[sents[e].last].SourceEndMs - words[sents[s].first].SourceStartMs
	}
	for spoken() < ViralClipMinMs {
		switch {
		case e+1 < len(sents) && (spoken() < ViralClipTargetMs || s == 0):
			e++
		case s > 0:
			s--
		default:
			return s, e
		}
		if spoken() > ViralClipMaxMs || source() > clipSourceHardMaxMs {
			break
		}
	}
	for e > s && (spoken() > ViralClipMaxMs || source() > clipSourceHardMaxMs) {
		e--
	}
	return s, e
}

// paddedBounds adds breath around the edge words without touching neighbours.
func paddedBounds(words []Word, first, last int) (int64, int64) {
	start := words[first].SourceStartMs - clipLeadInMs
	if first > 0 && words[first-1].SourceEndMs > start {
		start = words[first-1].SourceEndMs
	}
	if start > words[first].SourceStartMs {
		start = words[first].SourceStartMs
	}
	if start < 0 {
		start = 0
	}
	end := words[last].SourceEndMs + clipTailPadMs
	if last+1 < len(words) && words[last+1].SourceStartMs < end {
		end = words[last+1].SourceStartMs
	}
	if end < words[last].SourceEndMs {
		end = words[last].SourceEndMs
	}
	return start, end
}

// PostProcessClips snaps, sizes, de-duplicates and caps LLM clip candidates.
// Output is sorted by source start.
func PostProcessClips(words []Word, hits []ClipHit) []ClipHit {
	shaped := make([]ClipHit, 0, len(hits))
	var mediaMs int64
	if len(words) > 0 {
		mediaMs = words[len(words)-1].SourceEndMs
		sents := splitSentences(words)
		for _, h := range hits {
			s, e, ok := snapToSentences(words, sents, h.SourceStartMs, h.SourceEndMs)
			if !ok {
				continue
			}
			s, e = fitSentenceBand(words, sents, s, e)
			first, last := sents[s].first, sents[e].last
			// Outside the band even after fitting (e.g. one run-on sentence
			// longer than the max): no clean sentence-aligned clip here.
			spoken := spokenMs(words, first, last)
			if spoken < ViralClipMinMs || spoken > ViralClipMaxMs ||
				words[last].SourceEndMs-words[first].SourceStartMs > clipSourceHardMaxMs {
				continue
			}
			h.SourceStartMs, h.SourceEndMs = paddedBounds(words, first, last)
			shaped = append(shaped, h)
		}
	} else {
		for _, h := range hits {
			if h.SourceEndMs > h.SourceStartMs {
				shaped = append(shaped, h)
			}
			if h.SourceEndMs > mediaMs {
				mediaMs = h.SourceEndMs
			}
		}
	}
	for i := range shaped {
		shaped[i].Score = clamp01(shaped[i].Score)
	}

	// Strongest first; drop near-duplicates of an already kept clip.
	sort.SliceStable(shaped, func(i, j int) bool { return shaped[i].Score > shaped[j].Score })
	limit := MaxClipsFor(mediaMs)
	kept := make([]ClipHit, 0, limit)
	for _, h := range shaped {
		if len(kept) >= limit {
			break
		}
		dup := false
		for _, k := range kept {
			if overlapShare(h.SourceStartMs, h.SourceEndMs, k.SourceStartMs, k.SourceEndMs) > clipMaxOverlapShare {
				dup = true
				break
			}
		}
		if !dup {
			kept = append(kept, h)
		}
	}
	sort.SliceStable(kept, func(i, j int) bool { return kept[i].SourceStartMs < kept[j].SourceStartMs })
	return kept
}

// overlapShare is the overlap divided by the shorter range.
func overlapShare(aStart, aEnd, bStart, bEnd int64) float64 {
	overlap := min64(aEnd, bEnd) - max64(aStart, bStart)
	shorter := min64(aEnd-aStart, bEnd-bStart)
	if overlap <= 0 || shorter <= 0 {
		return 0
	}
	return float64(overlap) / float64(shorter)
}

func clamp01(v float64) float64 {
	if math.IsNaN(v) || v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func abs64(v int64) int64 {
	if v < 0 {
		return -v
	}
	return v
}

func min64(a, b int64) int64 {
	if a < b {
		return a
	}
	return b
}

func max64(a, b int64) int64 {
	if a > b {
		return a
	}
	return b
}
