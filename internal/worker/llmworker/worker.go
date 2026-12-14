package llmworker

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"

	s3store "go-api/internal/infrastructure/storage/s3"
	"go-api/internal/studio/envelope"
	"go-api/internal/studio/topology"
	"go-api/internal/worker/runner"

	amqp "github.com/rabbitmq/amqp091-go"
)

type Config struct {
	RabbitURL   string
	MediaBucket string
	WorkDir     string
	S3          s3store.Config
	Prefetch    int
	Provider    string
	APIKey      string
	BaseURL     string
	Model       string
}

type jobPayload struct {
	MediaID  string   `json:"mediaId"`
	WordsKey string   `json:"wordsKey"`
	Language string   `json:"language"`
	Tasks    []string `json:"tasks"`
}

func LoadConfigFromEnv() (Config, error) {
	cfg := Config{
		RabbitURL:   os.Getenv("RABBITMQ_URL"),
		MediaBucket: runner.EnvOr("S3_BUCKET_MEDIA", "media"),
		WorkDir:     runner.EnvOr("WORK_DIR", "/tmp/work"),
		Provider:    strings.ToLower(runner.EnvOr("LLM_PROVIDER", "mock")),
		APIKey:      os.Getenv("LLM_API_KEY"),
		BaseURL:     os.Getenv("LLM_BASE_URL"),
		Model:       runner.EnvOr("LLM_MODEL", "gpt-4o-mini"),
		S3: s3store.Config{
			Endpoint:  os.Getenv("S3_ENDPOINT"),
			Region:    runner.EnvOr("S3_REGION", "us-east-1"),
			AccessKey: os.Getenv("S3_ACCESS_KEY"),
			SecretKey: os.Getenv("S3_SECRET_KEY"),
		},
		Prefetch: runner.EnvInt("LLM_PREFETCH", 1),
	}
	if cfg.RabbitURL == "" {
		return cfg, fmt.Errorf("RABBITMQ_URL is required")
	}
	if cfg.S3.Endpoint == "" || cfg.S3.AccessKey == "" || cfg.S3.SecretKey == "" {
		return cfg, fmt.Errorf("S3_ENDPOINT, S3_ACCESS_KEY and S3_SECRET_KEY are required")
	}
	return cfg, nil
}

func NewAnalyzer(cfg Config) Analyzer {
	switch cfg.Provider {
	case "openai", "deepseek", "compatible", "grok", "xai":
		baseURL, model, provider := resolveCompatibleDefaults(cfg)
		return NewOpenAICompatibleAnalyzer(baseURL, cfg.APIKey, model, provider)
	default:
		return NewFileMockAnalyzer("")
	}
}

func resolveCompatibleDefaults(cfg Config) (baseURL, model, provider string) {
	baseURL = cfg.BaseURL
	model = cfg.Model
	provider = cfg.Provider
	switch cfg.Provider {
	case "grok", "xai":
		provider = "grok"
		if baseURL == "" {
			baseURL = "https://api.x.ai/v1"
		}
		if model == "" || model == "gpt-4o-mini" {
			model = "grok-3-mini"
		}
	case "deepseek":
		if baseURL == "" {
			baseURL = "https://api.deepseek.com/v1"
		}
		if model == "" || model == "gpt-4o-mini" {
			model = "deepseek-chat"
		}
	case "openai", "compatible":
		if baseURL == "" {
			baseURL = "https://api.openai.com/v1"
		}
		if model == "" {
			model = "gpt-4o-mini"
		}
	}
	return baseURL, model, provider
}

func Run(ctx context.Context, cfg Config) error {
	store, err := s3store.New(cfg.S3)
	if err != nil {
		return err
	}
	analyzer := NewAnalyzer(cfg)
	prefetch := cfg.Prefetch
	if prefetch <= 0 {
		prefetch = 1
	}
	slog.Info("worker-llm starting", "provider", cfg.Provider)
	return runner.Run(ctx, runner.Config{
		Name:      "worker-llm",
		RabbitURL: cfg.RabbitURL,
		Consumers: []runner.Consumer{{
			Job:      "llm",
			Tag:      "worker-llm",
			Prefetch: prefetch,
			// One analysis at a time. Keep prefetch at 1 so queued analyses go to an idle
			// replica instead of waiting behind a long LLM call here.
			Concurrency: 1,
			RetryTTLMs:  300000,
			Handle: func(ctx context.Context, bus *topology.Bus, d amqp.Delivery) error {
				return handle(ctx, cfg, store, analyzer, bus, d)
			},
		}},
	})
}

func handle(ctx context.Context, cfg Config, store *s3store.Client, analyzer Analyzer, bus *topology.Bus, d amqp.Delivery) error {
	msg, err := envelope.Parse(d.Body)
	if err != nil {
		runner.LogNackErr("llm", bus.Nack(d))
		return err
	}
	var req jobPayload
	if err := json.Unmarshal(msg.Payload, &req); err != nil || req.MediaID == "" || req.WordsKey == "" {
		return finish(ctx, bus, d, msg, runner.Result{Code: "invalid_payload", Message: "invalid llm job"})
	}

	workDir := filepath.Join(cfg.WorkDir, "llm-"+req.MediaID)
	_ = os.RemoveAll(workDir)
	if err := os.MkdirAll(workDir, 0o755); err != nil {
		return finish(ctx, bus, d, msg, runner.Result{Code: "workdir", Message: err.Error(), Retryable: true})
	}
	defer os.RemoveAll(workDir)

	runner.LogProgressErr("llm", publishProgress(ctx, bus, msg, 10, "download", "Downloading words.json"))
	local := filepath.Join(workDir, "words.json")
	if err := store.DownloadFile(ctx, cfg.MediaBucket, req.WordsKey, local); err != nil {
		return finish(ctx, bus, d, msg, runner.Result{Code: "download", Message: err.Error(), Retryable: true})
	}
	raw, err := os.ReadFile(local)
	if err != nil {
		return finish(ctx, bus, d, msg, runner.Result{Code: "read", Message: err.Error()})
	}
	words, err := parseWords(raw)
	if err != nil {
		return finish(ctx, bus, d, msg, runner.Result{Code: "words", Message: err.Error()})
	}

	runner.LogProgressErr("llm", publishProgress(ctx, bus, msg, 40, "analyze", "Running LLM analysis"))
	// Analyzers retry per call (one LLM request per transcript window).
	result, err := analyzer.Analyze(ctx, words, req.Tasks, req.Language)
	if err != nil {
		return finish(ctx, bus, d, msg, runner.Result{Code: "analyze", Message: err.Error(), Retryable: true})
	}
	// Sentence-aligned edges, spoken-duration band, dedupe, 1 clip / 5 min cap.
	result.Clips = PostProcessClips(words, result.Clips)

	artifactsKey := fmt.Sprintf("media/%s/analysis/llm.json", req.MediaID)
	artifactBody, _ := json.Marshal(result)
	tmp := filepath.Join(workDir, "llm.json")
	if err := os.WriteFile(tmp, artifactBody, 0o644); err != nil {
		return finish(ctx, bus, d, msg, runner.Result{Code: "write", Message: err.Error()})
	}
	runner.LogProgressErr("llm", publishProgress(ctx, bus, msg, 85, "upload", "Uploading llm.json"))
	if err := store.UploadFile(ctx, cfg.MediaBucket, artifactsKey, tmp, "application/json"); err != nil {
		return finish(ctx, bus, d, msg, runner.Result{Code: "upload", Message: err.Error(), Retryable: true})
	}
	runner.LogProgressErr("llm", publishProgress(ctx, bus, msg, 100, "done", "LLM analysis completed"))
	return finish(ctx, bus, d, msg, runner.Result{OK: true, Output: map[string]any{
		"artifactsKey": artifactsKey,
		"provider":     result.Provider,
		"sponsors":     result.Sponsors,
		"chapters":     result.Chapters,
		"clips":        result.Clips,
	}})
}

func parseWords(raw []byte) ([]Word, error) {
	var asArray []Word
	if err := json.Unmarshal(raw, &asArray); err == nil {
		return asArray, nil
	}
	var wrap struct {
		Words []Word `json:"words"`
	}
	if err := json.Unmarshal(raw, &wrap); err != nil {
		return nil, err
	}
	return wrap.Words, nil
}

func finish(ctx context.Context, bus *topology.Bus, d amqp.Delivery, msg *envelope.Message, r runner.Result) error {
	return runner.Finish(ctx, bus, d, "llm", msg, r)
}

func publishProgress(ctx context.Context, bus *topology.Bus, msg *envelope.Message, pct float64, stage, message string) error {
	return runner.PublishProgress(ctx, bus, "llm", msg, pct, stage, message)
}
