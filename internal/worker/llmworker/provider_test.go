package llmworker

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestResolveCompatibleDefaults_Grok(t *testing.T) {
	base, model, provider := resolveCompatibleDefaults(Config{Provider: "grok"})
	if base != "https://api.x.ai/v1" {
		t.Fatalf("base=%s", base)
	}
	if model != "grok-3-mini" {
		t.Fatalf("model=%s", model)
	}
	if provider != "grok" {
		t.Fatalf("provider=%s", provider)
	}
}

func TestResolveCompatibleDefaults_GrokKeepsExplicitModel(t *testing.T) {
	_, model, _ := resolveCompatibleDefaults(Config{
		Provider: "xai",
		Model:    "grok-3",
		BaseURL:  "https://api.x.ai/v1",
	})
	if model != "grok-3" {
		t.Fatalf("model=%s", model)
	}
}

func TestNewAnalyzer_GrokRequiresKeyAtRuntime(t *testing.T) {
	a := NewAnalyzer(Config{Provider: "grok", APIKey: "xai-test"})
	if _, ok := a.(*OpenAICompatibleAnalyzer); !ok {
		t.Fatalf("got %T", a)
	}
}

func TestFileMockAnalyzer_LoadsRecordedLLM(t *testing.T) {
	path := filepath.Join("..", "..", "testdata", "mocks", "external", "llm", "llm.json")
	if _, err := os.Stat(path); err != nil {
		t.Skip("mock llm.json not present")
	}
	a := NewFileMockAnalyzer(path)
	out, err := a.Analyze(context.Background(), nil, []string{"chapters", "viral"}, "fr")
	if err != nil {
		t.Fatal(err)
	}
	if out.Provider != "mock" {
		t.Fatalf("provider=%s", out.Provider)
	}
	if len(out.Chapters) == 0 || len(out.Clips) == 0 {
		t.Fatalf("chapters=%d clips=%d", len(out.Chapters), len(out.Clips))
	}
}

func TestNewAnalyzer_MockUsesFileMock(t *testing.T) {
	a := NewAnalyzer(Config{Provider: "mock"})
	if _, ok := a.(*FileMockAnalyzer); !ok {
		t.Fatalf("got %T", a)
	}
}

func TestWriteSentenceTranscript_EndsLinesOnSentences(t *testing.T) {
	texts := strings.Fields("So here is the thing. I tried this for a whole year and it changed everything. Short one. Then we moved on to the next part of the story and kept going.")
	words := make([]Word, 0, len(texts))
	for i, tx := range texts {
		words = append(words, Word{Text: tx, SourceStartMs: int64(i * 300), SourceEndMs: int64(i*300 + 250)})
	}
	var b strings.Builder
	writeSentenceTranscript(&b, words, 10_000)
	lines := strings.Split(strings.TrimSpace(b.String()), "\n")
	for _, l := range lines[:len(lines)-1] {
		if !strings.HasSuffix(l, ".") {
			t.Fatalf("line does not end on a sentence: %q", l)
		}
	}
	// "Short one." is under the minimum, so it joins the previous sentence.
	if len(lines) != 2 {
		t.Fatalf("lines=%d %q", len(lines), b.String())
	}
}

func TestWriteSentenceTranscript_UnpunctuatedCapsAndTruncates(t *testing.T) {
	words := make([]Word, 0, 100)
	for i := 0; i < 100; i++ {
		words = append(words, Word{Text: "w", SourceStartMs: int64(i * 100), SourceEndMs: int64(i*100 + 90)})
	}
	var b strings.Builder
	writeSentenceTranscript(&b, words, 10_000)
	if got := strings.Count(b.String(), "\n"); got != 4 {
		t.Fatalf("want 4 lines of <=30 words, got %d: %q", got, b.String())
	}
	b.Reset()
	writeSentenceTranscript(&b, words, 80)
	if !strings.Contains(b.String(), "…(truncated)") {
		t.Fatalf("expected truncation: %q", b.String())
	}
}
