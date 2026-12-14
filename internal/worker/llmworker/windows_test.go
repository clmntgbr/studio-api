package llmworker

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"testing"
)

var firstLineRe = regexp.MustCompile(`\[(\d+)-\d+\]`)

// fakeLLM answers window prompts with one clip / chapter per window and a
// sponsor inside the overlap of windows 1 and 2; rerank prompts with 0–100
// scores (to exercise normalisation) unless failRerank is set.
func fakeLLM(t *testing.T, failRerank bool) (*httptest.Server, *int, *int) {
	var mu sync.Mutex
	windows, reranks := 0, 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req chatRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Errorf("decode: %v", err)
		}
		prompt := req.Messages[1].Content
		var content any
		if strings.HasPrefix(prompt, "Candidate short-form clips") {
			mu.Lock()
			reranks++
			mu.Unlock()
			if failRerank {
				http.Error(w, "boom", http.StatusInternalServerError)
				return
			}
			n := strings.Count(prompt, "\ntext: ")
			ranking := make([]map[string]any, 0, n)
			for i := 0; i < n; i++ {
				ranking = append(ranking, map[string]any{"id": i, "score": 90 - i})
			}
			content = map[string]any{"ranking": ranking}
		} else {
			mu.Lock()
			windows++
			mu.Unlock()
			m := firstLineRe.FindStringSubmatch(prompt)
			ws, _ := strconv.ParseInt(m[1], 10, 64)
			payload := map[string]any{
				"clips":    []map[string]any{{"startMs": ws + 60_000, "endMs": ws + 110_000, "score": 0.5, "title": fmt.Sprintf("clip@%d", ws)}},
				"chapters": []map[string]any{{"title": fmt.Sprintf("ch@%d", ws), "startMs": ws + 90_000, "endMs": ws + 150_000}},
				"sponsors": []map[string]any{},
			}
			// Sponsor at 10:30–11:00: inside the 10–12 min overlap of windows 1 and 2.
			if ws <= 630_000 && strings.Contains(prompt, "Excerpt") && ws+12*60_000 >= 660_000 {
				payload["sponsors"] = []map[string]any{{"startMs": 630_000, "endMs": 660_000, "confidence": 0.9}}
			}
			content = payload
		}
		raw, _ := json.Marshal(content)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{{"message": map[string]any{"content": string(raw)}}},
		})
	}))
	t.Cleanup(srv.Close)
	return srv, &windows, &reranks
}

func TestOpenAIAnalyzer_WindowsMergeAndRerank(t *testing.T) {
	words := speech(560, 10, 300) // ~40 min
	srv, windows, reranks := fakeLLM(t, false)
	a := NewOpenAICompatibleAnalyzer(srv.URL, "k", "m", "openai")
	out, err := a.Analyze(context.Background(), words, nil, "en")
	if err != nil {
		t.Fatal(err)
	}
	if *windows < 3 || *reranks != 1 {
		t.Fatalf("windows=%d reranks=%d", *windows, *reranks)
	}
	if len(out.Sponsors) != 1 {
		t.Fatalf("overlapping sponsors not merged: %d", len(out.Sponsors))
	}
	if len(out.Chapters) != *windows {
		t.Fatalf("chapters=%d windows=%d", len(out.Chapters), *windows)
	}
	if len(out.Clips) != *windows {
		t.Fatalf("clips=%d", len(out.Clips))
	}
	seen := map[float64]bool{}
	for _, c := range out.Clips {
		if c.Score > 1 || c.Score < 0.8 {
			t.Fatalf("rerank score not applied/normalised: %v", c.Score)
		}
		seen[c.Score] = true
	}
	if len(seen) != len(out.Clips) {
		t.Fatal("expected distinct rerank scores")
	}
}

func TestOpenAIAnalyzer_RerankFailureKeepsWindowScores(t *testing.T) {
	words := speech(560, 10, 300)
	srv, _, reranks := fakeLLM(t, true)
	a := NewOpenAICompatibleAnalyzer(srv.URL, "k", "m", "openai")
	out, err := a.Analyze(context.Background(), words, nil, "en")
	if err != nil {
		t.Fatal(err)
	}
	if *reranks == 0 {
		t.Fatal("rerank not attempted")
	}
	for _, c := range out.Clips {
		if c.Score != 0.5 {
			t.Fatalf("score=%v", c.Score)
		}
	}
}

func TestOpenAIAnalyzer_ShortMediaSingleCallNoRerank(t *testing.T) {
	words := speech(150, 10, 300) // ~10.75 min
	srv, windows, reranks := fakeLLM(t, false)
	a := NewOpenAICompatibleAnalyzer(srv.URL, "k", "m", "openai")
	if _, err := a.Analyze(context.Background(), words, nil, "en"); err != nil {
		t.Fatal(err)
	}
	if *windows != 1 || *reranks != 0 {
		t.Fatalf("windows=%d reranks=%d", *windows, *reranks)
	}
}

func TestOpenAIAnalyzer_OverlapChapterReportedOnce(t *testing.T) {
	words := speech(560, 10, 300)
	ws := splitWindows(words)
	if len(ws) < 2 {
		t.Fatal("expected windows")
	}
	// A chapter starting inside the overlap belongs to exactly one window.
	start := ws[1].words[0].SourceStartMs + 10_000
	owners := 0
	for _, w := range ws {
		if start >= w.coreStartMs && start < w.coreEndMs {
			owners++
		}
	}
	if owners != 1 {
		t.Fatalf("owners=%d", owners)
	}
}
