package llmworker

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math"
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"
)

// OpenAICompatibleAnalyzer calls a Chat Completions API (OpenAI, DeepSeek, …).
type OpenAICompatibleAnalyzer struct {
	BaseURL    string
	APIKey     string
	Model      string
	HTTPClient *http.Client
	Provider   string
}

func NewOpenAICompatibleAnalyzer(baseURL, apiKey, model, provider string) *OpenAICompatibleAnalyzer {
	if provider == "" {
		provider = "openai"
	}
	if baseURL == "" {
		switch provider {
		case "grok", "xai":
			baseURL = "https://api.x.ai/v1"
		case "deepseek":
			baseURL = "https://api.deepseek.com/v1"
		default:
			baseURL = "https://api.openai.com/v1"
		}
	}
	if model == "" {
		switch provider {
		case "grok", "xai":
			model = "grok-3-mini"
		case "deepseek":
			model = "deepseek-chat"
		default:
			model = "gpt-4o-mini"
		}
	}
	return &OpenAICompatibleAnalyzer{
		BaseURL:    strings.TrimRight(baseURL, "/"),
		APIKey:     apiKey,
		Model:      model,
		Provider:   provider,
		HTTPClient: &http.Client{Timeout: 120 * time.Second},
	}
}

type chatRequest struct {
	Model          string        `json:"model"`
	Messages       []chatMessage `json:"messages"`
	Temperature    float64       `json:"temperature"`
	ResponseFormat *chatFormat   `json:"response_format,omitempty"`
}

type chatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type chatFormat struct {
	Type string `json:"type"`
}

type chatResponse struct {
	Choices []struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
	} `json:"choices"`
}

type llmJSON struct {
	Sponsors []struct {
		StartMs    int64   `json:"startMs"`
		EndMs      int64   `json:"endMs"`
		Confidence float64 `json:"confidence"`
		Reason     string  `json:"reason"`
	} `json:"sponsors"`
	Chapters []struct {
		Title   string `json:"title"`
		StartMs int64  `json:"startMs"`
		EndMs   int64  `json:"endMs"`
	} `json:"chapters"`
	Clips []struct {
		StartMs     int64           `json:"startMs"`
		EndMs       int64           `json:"endMs"`
		Score       float64         `json:"score"`
		Hook        string          `json:"hook"`
		Reason      string          `json:"reason"`
		Title       string          `json:"title"`
		Description string          `json:"description"`
		Hashtags    json.RawMessage `json:"hashtags"`
	} `json:"clips"`
}

// Long transcripts are analysed in overlapping windows (in parallel), then the
// clip candidates of every window are re-scored together in one comparative
// call — scores from separate calls are not comparable.
const (
	singleCallMaxMs    int64 = 15 * 60_000
	windowMs           int64 = 12 * 60_000
	windowOverlapMs    int64 = 2 * 60_000
	windowConcurrency        = 3
	windowTranscriptCh       = 40_000
	rerankTextChars          = 600
)

type transcriptWindow struct {
	words []Word
	// Owned core range: chapters starting here belong to this window, so the
	// overlap between two windows doesn't yield duplicate chapters.
	coreStartMs, coreEndMs int64
}

func splitWindows(words []Word) []transcriptWindow {
	if len(words) == 0 {
		return nil
	}
	begin := words[0].SourceStartMs
	end := words[len(words)-1].SourceEndMs
	if end-begin <= singleCallMaxMs {
		return []transcriptWindow{{words: words, coreStartMs: math.MinInt64, coreEndMs: math.MaxInt64}}
	}
	step := windowMs - windowOverlapMs
	out := make([]transcriptWindow, 0, int((end-begin)/step)+1)
	for ws := begin; ; ws += step {
		we := ws + windowMs
		last := we >= end || end-we < windowOverlapMs
		if last {
			we = end
		}
		w := transcriptWindow{coreStartMs: ws + windowOverlapMs/2, coreEndMs: we - windowOverlapMs/2}
		if len(out) == 0 {
			w.coreStartMs = math.MinInt64
		}
		if last {
			w.coreEndMs = math.MaxInt64
		}
		for _, word := range words {
			if word.SourceEndMs > ws && word.SourceStartMs < we {
				w.words = append(w.words, word)
			}
		}
		if len(w.words) > 0 {
			out = append(out, w)
		}
		if last {
			break
		}
	}
	return out
}

func (a *OpenAICompatibleAnalyzer) Analyze(ctx context.Context, words []Word, tasks []string, language string) (*Result, error) {
	if a.APIKey == "" {
		return nil, fmt.Errorf("LLM API key is required")
	}
	want := taskSet(tasks)
	windows := splitWindows(words)
	if len(windows) == 0 {
		windows = []transcriptWindow{{coreStartMs: math.MinInt64, coreEndMs: math.MaxInt64}}
	}
	var mediaMs int64
	if len(words) > 0 {
		mediaMs = words[len(words)-1].SourceEndMs
	}
	// Ask for a pool comfortably above the final cap; extras are dropped later.
	perWindow := int(math.Ceil(float64(MaxClipsFor(mediaMs))*1.5/float64(len(windows)))) + 1
	if perWindow < 3 {
		perWindow = 3
	}
	if perWindow > 10 {
		perWindow = 10
	}

	payloads := make([]*llmJSON, len(windows))
	errs := make([]error, len(windows))
	sem := make(chan struct{}, windowConcurrency)
	var wg sync.WaitGroup
	for i, w := range windows {
		wg.Add(1)
		go func(i int, w transcriptWindow) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			prompt := buildPrompt(w.words, want, language, perWindow, len(windows) > 1)
			var payload llmJSON
			err := a.chatJSON(ctx, analyzeSystemPrompt, prompt, &payload)
			if err != nil && ctx.Err() == nil {
				// One retry per window for invalid / transient provider errors.
				err = a.chatJSON(ctx, analyzeSystemPrompt, prompt, &payload)
			}
			if err != nil {
				errs[i] = err
				return
			}
			payloads[i] = &payload
		}(i, w)
	}
	wg.Wait()

	out := &Result{Provider: a.Provider, Sponsors: []SponsorHit{}, Chapters: []ChapterHit{}, Clips: []ClipHit{}}
	ok := 0
	for i, payload := range payloads {
		if payload == nil {
			slog.Warn("llm window failed", "window", i, "windows", len(windows), "err", errs[i])
			continue
		}
		ok++
		a.collect(out, payload, words, want, windows[i])
	}
	if ok == 0 {
		return nil, fmt.Errorf("llm analysis failed: %w", errors.Join(errs...))
	}
	out.Sponsors = mergeSponsors(out.Sponsors)
	sort.SliceStable(out.Chapters, func(i, j int) bool { return out.Chapters[i].SourceStartMs < out.Chapters[j].SourceStartMs })

	if len(windows) > 1 && len(out.Clips) > 1 {
		if err := a.rerankClips(ctx, words, out.Clips); err != nil {
			// Window scores are still usable; just less comparable.
			slog.Warn("llm clip rerank failed", "err", err)
		}
	}
	return out, nil
}

const analyzeSystemPrompt = "You analyze timed transcripts. Reply with JSON only matching the schema. " +
	"Viral clips must be self-contained Shorts/Reels (about 30–75 seconds of speech). " +
	"Your job for clips is extraction and ranking, not creative rewriting."

// collect turns one window's raw answer into hits (clip edges are shaped later
// by PostProcessClips; sponsors / chapters snap to words here).
func (a *OpenAICompatibleAnalyzer) collect(out *Result, payload *llmJSON, words []Word, want map[string]bool, w transcriptWindow) {
	if want["sponsors"] {
		for _, s := range payload.Sponsors {
			first, last, ok := ResolveBounds(words, s.StartMs, s.EndMs)
			if !ok {
				continue
			}
			fi, li := first, last
			conf := s.Confidence
			if conf <= 0 {
				conf = 0.7
			}
			out.Sponsors = append(out.Sponsors, SponsorHit{
				SourceStartMs: words[first].SourceStartMs,
				SourceEndMs:   words[last].SourceEndMs,
				FirstWord:     &fi,
				LastWord:      &li,
				Confidence:    clamp01(conf),
				Reason:        s.Reason,
			})
		}
	}
	if want["chapters"] {
		for _, c := range payload.Chapters {
			first, last, ok := ResolveBounds(words, c.StartMs, c.EndMs)
			if !ok {
				continue
			}
			start := words[first].SourceStartMs
			if start < w.coreStartMs || start >= w.coreEndMs {
				continue
			}
			title := strings.TrimSpace(c.Title)
			if title == "" {
				title = "Chapter"
			}
			out.Chapters = append(out.Chapters, ChapterHit{
				Title:         title,
				SourceStartMs: start,
				SourceEndMs:   words[last].SourceEndMs,
			})
		}
	}
	if want["viral"] {
		for _, c := range payload.Clips {
			if c.EndMs <= c.StartMs {
				continue
			}
			score := c.Score
			if score > 1 {
				score /= 100
			}
			out.Clips = append(out.Clips, ClipHit{
				SourceStartMs: c.StartMs,
				SourceEndMs:   c.EndMs,
				Score:         clamp01(score),
				Hook:          c.Hook,
				Reason:        c.Reason,
				Title:         truncateRunes(strings.TrimSpace(c.Title), 200),
				Description:   truncateRunes(strings.TrimSpace(c.Description), 4000),
				Hashtags:      normalizeHashtags(c.Hashtags),
			})
		}
	}
}

// mergeSponsors unions overlapping sponsor ranges (window overlaps report the
// same read twice; two detections would split override matching).
func mergeSponsors(in []SponsorHit) []SponsorHit {
	if len(in) < 2 {
		return in
	}
	sort.SliceStable(in, func(i, j int) bool { return in[i].SourceStartMs < in[j].SourceStartMs })
	out := []SponsorHit{in[0]}
	for _, h := range in[1:] {
		cur := &out[len(out)-1]
		if h.SourceStartMs > cur.SourceEndMs {
			out = append(out, h)
			continue
		}
		if h.SourceEndMs > cur.SourceEndMs {
			cur.SourceEndMs = h.SourceEndMs
			cur.LastWord = h.LastWord
		}
		if h.Confidence > cur.Confidence {
			cur.Confidence = h.Confidence
		}
	}
	return out
}

type rerankJSON struct {
	Ranking []struct {
		ID    int     `json:"id"`
		Score float64 `json:"score"`
	} `json:"ranking"`
}

// rerankClips re-scores every candidate in one comparative call.
func (a *OpenAICompatibleAnalyzer) rerankClips(ctx context.Context, words []Word, clips []ClipHit) error {
	var b strings.Builder
	b.WriteString("Candidate short-form clips cut from the same video. Compare them against each other and score each 0..1 for how well it works as a standalone viral Short: ")
	b.WriteString("strength of the opening hook, self-contained context, clear payoff, shareability. ")
	b.WriteString("Calibrate across the whole list: the best clips 0.80–0.95, solid ones 0.60–0.80, weak ones below 0.50. ")
	b.WriteString("Return JSON {\"ranking\":[{\"id\":0,\"score\":0.0}]} with every id exactly once.\n\n")
	for i, c := range clips {
		fmt.Fprintf(&b, "id %d (%ds)", i, (c.SourceEndMs-c.SourceStartMs)/1000)
		if c.Title != "" {
			fmt.Fprintf(&b, " title: %s", c.Title)
		}
		if c.Hook != "" {
			fmt.Fprintf(&b, " | hook: %s", c.Hook)
		}
		fmt.Fprintf(&b, "\ntext: %s\n\n", truncateRunes(textBetween(words, c.SourceStartMs, c.SourceEndMs), rerankTextChars))
	}
	var payload rerankJSON
	if err := a.chatJSON(ctx, "You rank short-form video clips. Reply with JSON only.", b.String(), &payload); err != nil {
		return err
	}
	if len(payload.Ranking) == 0 {
		return fmt.Errorf("empty ranking")
	}
	for _, r := range payload.Ranking {
		if r.ID < 0 || r.ID >= len(clips) {
			continue
		}
		score := r.Score
		if score > 1 {
			score /= 100
		}
		clips[r.ID].Score = clamp01(score)
	}
	return nil
}

func textBetween(words []Word, startMs, endMs int64) string {
	parts := make([]string, 0, 64)
	for _, w := range words {
		if w.SourceEndMs <= startMs {
			continue
		}
		if w.SourceStartMs >= endMs {
			break
		}
		if t := strings.TrimSpace(w.Text); t != "" {
			parts = append(parts, t)
		}
	}
	return strings.Join(parts, " ")
}

// chatJSON sends one Chat Completions request and decodes the JSON answer.
func (a *OpenAICompatibleAnalyzer) chatJSON(ctx context.Context, system, prompt string, out any) error {
	body, _ := json.Marshal(chatRequest{
		Model: a.Model,
		Messages: []chatMessage{
			{Role: "system", Content: system},
			{Role: "user", Content: prompt},
		},
		Temperature:    0.2,
		ResponseFormat: &chatFormat{Type: "json_object"},
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, a.BaseURL+"/chat/completions", bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+a.APIKey)
	req.Header.Set("Content-Type", "application/json")
	res, err := a.HTTPClient.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(res.Body)
	if res.StatusCode >= 300 {
		return fmt.Errorf("llm http %d: %s", res.StatusCode, truncate(string(raw), 400))
	}
	var parsed chatResponse
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return err
	}
	if len(parsed.Choices) == 0 {
		return fmt.Errorf("llm empty choices")
	}
	if err := json.Unmarshal([]byte(parsed.Choices[0].Message.Content), out); err != nil {
		return fmt.Errorf("llm invalid json: %w", err)
	}
	return nil
}

func normalizeHashtags(raw json.RawMessage) []string {
	if len(raw) == 0 || string(raw) == "null" {
		return nil
	}
	var tags []string
	if err := json.Unmarshal(raw, &tags); err == nil {
		return clampHashtags(tags)
	}
	var s string
	if err := json.Unmarshal(raw, &s); err != nil {
		return nil
	}
	parts := strings.FieldsFunc(s, func(r rune) bool {
		return r == ',' || r == ' ' || r == ';'
	})
	return clampHashtags(parts)
}

func clampHashtags(in []string) []string {
	out := make([]string, 0, len(in))
	for _, t := range in {
		t = strings.TrimSpace(t)
		if t == "" {
			continue
		}
		if !strings.HasPrefix(t, "#") {
			t = "#" + t
		}
		if len(t) > 64 {
			t = t[:64]
		}
		out = append(out, t)
		if len(out) >= 8 {
			break
		}
	}
	return out
}

func truncateRunes(s string, max int) string {
	if max <= 0 || s == "" {
		return s
	}
	rs := []rune(s)
	if len(rs) <= max {
		return s
	}
	if max <= 1 {
		return string(rs[:max])
	}
	return string(rs[:max-1]) + "…"
}

func buildPrompt(words []Word, want map[string]bool, language string, clipCount int, excerpt bool) string {
	var b strings.Builder
	if excerpt {
		b.WriteString("Excerpt of a longer transcript (")
		if len(words) > 0 {
			fmt.Fprintf(&b, "%s–%s", clockMs(words[0].SourceStartMs), clockMs(words[len(words)-1].SourceEndMs))
		}
		b.WriteString("); only report what lies inside it.\n")
	}
	b.WriteString("Transcript lines as [startMs-endMs] text; each line ends at a sentence boundary. Language hint: ")
	if language == "" {
		language = "auto"
	}
	b.WriteString(language)
	b.WriteString("\nTasks: ")
	tasks := make([]string, 0, 3)
	if want["sponsors"] {
		tasks = append(tasks, "sponsors")
	}
	if want["chapters"] {
		tasks = append(tasks, "chapters")
	}
	if want["viral"] {
		tasks = append(tasks, "viral clips")
	}
	b.WriteString(strings.Join(tasks, ", "))
	b.WriteString("\nReturn JSON: {\"sponsors\":[{\"startMs\":0,\"endMs\":0,\"confidence\":0.8,\"reason\":\"\"}],\"chapters\":[{\"title\":\"\",\"startMs\":0,\"endMs\":0}],\"clips\":[{\"startMs\":0,\"endMs\":0,\"score\":0.7,\"hook\":\"\",\"reason\":\"\",\"title\":\"\",\"description\":\"\",\"hashtags\":[\"#tag\"]}]}\n")
	if want["viral"] {
		if clipCount < 1 {
			clipCount = 3
		}
		b.WriteString("Viral clips rules:\n")
		b.WriteString("- Each clip should hold 30000–75000 ms of speech (prefer ~45000 ms). Hard min 25000, hard max 90000.\n")
		b.WriteString("- startMs = start of the line that opens a standalone sentence: never mid-sentence, on a filler, on a bare agreement, or on an unresolved pronoun / back-reference.\n")
		b.WriteString("- endMs = end of the line that lands the payoff.\n")
		b.WriteString("- Self-contained arc: strong hook in the first 3s, context, clear payoff/punchline.\n")
		fmt.Fprintf(&b, "- Propose up to %d distinct, non-overlapping clips spread across the transcript; fewer if there aren't that many good ones. Skip micro-reactions under 25s.\n", clipCount)
		b.WriteString("- score 0..1 (0.8+ only for clearly great clips).\n")
		b.WriteString("- Also fill title, description and 3-8 hashtags.\n")
	}
	b.WriteString("Omit unused arrays as [].\n\n")
	writeSentenceTranscript(&b, words, windowTranscriptCh)
	return b.String()
}

func clockMs(ms int64) string {
	s := ms / 1000
	return fmt.Sprintf("%d:%02d", s/60, s%60)
}

// Line sizing for the transcript sent to the LLM.
const (
	lineMinWords = 8
	lineMaxWords = 30
)

// writeSentenceTranscript writes timed lines that end on sentence boundaries,
// so the model can only pick clip edges at sentence starts / ends. A line is
// closed at a sentence end once it has lineMinWords words, and forced closed
// at lineMaxWords (preferring the last comma, else a pause, for transcripts
// without punctuation). Stops once maxChars is reached.
func writeSentenceTranscript(b *strings.Builder, words []Word, maxChars int) {
	written := 0
	flush := func(from, to int) bool {
		parts := make([]string, 0, to-from+1)
		for j := from; j <= to; j++ {
			if t := strings.TrimSpace(words[j].Text); t != "" {
				parts = append(parts, t)
			}
		}
		if len(parts) == 0 {
			return true
		}
		line := fmt.Sprintf("[%d-%d] %s\n", words[from].SourceStartMs, words[to].SourceEndMs, strings.Join(parts, " "))
		if written+len(line) > maxChars && written > 0 {
			b.WriteString("…(truncated)\n")
			return false
		}
		b.WriteString(line)
		written += len(line)
		return true
	}
	start := 0
	for i := 0; i < len(words); i++ {
		n := i - start + 1
		last := i == len(words)-1
		switch {
		case last:
		case n >= lineMinWords && isSentenceEnd(words[i].Text):
		case n >= lineMaxWords:
			// Back off to the last comma / pause past the minimum, if any.
			cut := i
			for j := i; j >= start+lineMinWords-1; j-- {
				t := strings.TrimSpace(words[j].Text)
				if strings.HasSuffix(t, ",") || (j+1 < len(words) && words[j+1].SourceStartMs-words[j].SourceEndMs >= 600) {
					cut = j
					break
				}
			}
			i = cut
		default:
			continue
		}
		if !flush(start, i) {
			return
		}
		start = i + 1
	}
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n]
}
