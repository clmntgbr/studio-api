package transcribeworker

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"time"

	"go-api/internal/fixtures/external"
	s3store "go-api/internal/infrastructure/storage/s3"
	"go-api/internal/studio/envelope"
	"go-api/internal/studio/topology"
	"go-api/internal/worker/runner"

	amqp "github.com/rabbitmq/amqp091-go"
)

type Config struct {
	RabbitURL     string
	MediaBucket   string
	WorkDir       string
	AssemblyAIKey string
	Provider      string // assemblyai | mock
	S3            s3store.Config
	Prefetch      int
}

type jobPayload struct {
	MediaID  string `json:"mediaId"`
	AudioKey string `json:"audioKey"`
	Language string `json:"language"`
}

func LoadConfigFromEnv() (Config, error) {
	cfg := Config{
		RabbitURL:     os.Getenv("RABBITMQ_URL"),
		MediaBucket:   runner.EnvOr("S3_BUCKET_MEDIA", "media"),
		WorkDir:       runner.EnvOr("WORK_DIR", "/tmp/work"),
		AssemblyAIKey: os.Getenv("ASSEMBLYAI_API_KEY"),
		Provider:      strings.ToLower(runner.EnvOr("TRANSCRIBE_PROVIDER", "assemblyai")),
		S3: s3store.Config{
			Endpoint:  os.Getenv("S3_ENDPOINT"),
			Region:    runner.EnvOr("S3_REGION", "us-east-1"),
			AccessKey: os.Getenv("S3_ACCESS_KEY"),
			SecretKey: os.Getenv("S3_SECRET_KEY"),
		},
		Prefetch: runner.EnvInt("TRANSCRIBE_PREFETCH", 2),
	}
	if cfg.RabbitURL == "" {
		return cfg, fmt.Errorf("RABBITMQ_URL is required")
	}
	if cfg.Provider != "mock" && cfg.AssemblyAIKey == "" {
		return cfg, fmt.Errorf("ASSEMBLYAI_API_KEY is required")
	}
	if cfg.S3.Endpoint == "" || cfg.S3.AccessKey == "" || cfg.S3.SecretKey == "" {
		return cfg, fmt.Errorf("S3_ENDPOINT, S3_ACCESS_KEY and S3_SECRET_KEY are required")
	}
	return cfg, nil
}

func Run(ctx context.Context, cfg Config) error {
	store, err := s3store.New(cfg.S3)
	if err != nil {
		return err
	}
	var client *assemblyClient
	if cfg.Provider != "mock" {
		client = newAssemblyClient(cfg.AssemblyAIKey)
	}
	prefetch := cfg.Prefetch
	if prefetch <= 0 {
		prefetch = 2
	}
	slog.Info("worker-transcribe starting", "provider", cfg.Provider)
	return runner.Run(ctx, runner.Config{
		Name:      "worker-transcribe",
		RabbitURL: cfg.RabbitURL,
		Consumers: []runner.Consumer{{
			Job:         "transcribe",
			Tag:         "transcribe",
			Prefetch:    prefetch,
			Concurrency: prefetch,
			RetryTTLMs:  runner.DefaultRetryTTLMs,
			Handle: func(ctx context.Context, bus *topology.Bus, d amqp.Delivery) error {
				return handle(ctx, bus, store, client, cfg, d)
			},
		}},
	})
}

func handle(ctx context.Context, bus *topology.Bus, store *s3store.Client, client *assemblyClient, cfg Config, d amqp.Delivery) error {
	msg, err := envelope.Parse(d.Body)
	if err != nil {
		_ = bus.Nack(d)
		return err
	}
	var req jobPayload
	if err := json.Unmarshal(msg.Payload, &req); err != nil || req.MediaID == "" || req.AudioKey == "" {
		return finish(ctx, bus, d, msg, runner.Result{Code: "INVALID_PAYLOAD", Message: "mediaId and audioKey required"})
	}

	workDir := filepath.Join(cfg.WorkDir, "transcribe-"+req.MediaID+"-"+fmt.Sprintf("%d", time.Now().UnixNano()))
	if err := os.MkdirAll(workDir, 0o755); err != nil {
		return finish(ctx, bus, d, msg, runner.Result{Code: "WORKDIR", Message: err.Error(), Retryable: true})
	}
	defer os.RemoveAll(workDir)

	if cfg.Provider == "mock" {
		return handleMock(ctx, bus, store, cfg, d, msg, req, workDir)
	}

	markerKey := fmt.Sprintf("media/%s/transcript/provider.job", req.MediaID)
	jobID, err := readProviderJob(ctx, store, cfg.MediaBucket, markerKey, workDir)
	if err != nil {
		return finish(ctx, bus, d, msg, runner.Result{Code: "MARKER", Message: err.Error(), Retryable: true})
	}

	if jobID == "" {
		_ = publishProgress(ctx, bus, msg, 5, "download", "Downloading audio")
		local := filepath.Join(workDir, "audio.m4a")
		if err := store.DownloadFile(ctx, cfg.MediaBucket, req.AudioKey, local); err != nil {
			return finish(ctx, bus, d, msg, runner.Result{Code: "DOWNLOAD", Message: err.Error(), Retryable: true})
		}
		_ = publishProgress(ctx, bus, msg, 20, "upload", "Uploading to AssemblyAI")
		audioURL, err := client.uploadFile(ctx, local)
		if err != nil {
			return finish(ctx, bus, d, msg, runner.Result{Code: "AAI_UPLOAD", Message: err.Error(), Retryable: true})
		}
		_ = publishProgress(ctx, bus, msg, 35, "submit", "Submitting transcription")
		jobID, err = client.submit(ctx, audioURL, req.Language)
		if err != nil {
			return finish(ctx, bus, d, msg, runner.Result{Code: "AAI_SUBMIT", Message: err.Error(), Retryable: true})
		}
		if err := writeProviderJob(ctx, store, cfg.MediaBucket, markerKey, workDir, jobID); err != nil {
			return finish(ctx, bus, d, msg, runner.Result{Code: "MARKER_WRITE", Message: err.Error(), Retryable: true})
		}
	} else {
		slog.Info("reusing provider job", "worker", "worker-transcribe", "provider_job", jobID, "media_id", req.MediaID)
	}

	_ = publishProgress(ctx, bus, msg, 50, "poll", "Waiting for transcription")
	tr, err := client.wait(ctx, jobID)
	if err != nil {
		return finish(ctx, bus, d, msg, runner.Result{Code: "AAI_WAIT", Message: err.Error(), Retryable: true})
	}

	words := make([]map[string]any, 0, len(tr.Words))
	for _, w := range tr.Words {
		item := map[string]any{
			"text":          w.Text,
			"sourceStartMs": w.Start,
			"sourceEndMs":   w.End,
		}
		if w.Confidence > 0 {
			c := w.Confidence
			item["confidence"] = c
		}
		if w.Speaker != nil && *w.Speaker != "" {
			item["speaker"] = *w.Speaker
		}
		words = append(words, item)
	}

	wordsKey := fmt.Sprintf("media/%s/transcript/words.json", req.MediaID)
	raw, err := json.Marshal(map[string]any{
		"provider":      "assemblyai",
		"providerJobId": jobID,
		"language":      tr.Language,
		"text":          tr.Text,
		"words":         words,
	})
	if err != nil {
		return finish(ctx, bus, d, msg, runner.Result{Code: "ENCODE", Message: err.Error()})
	}
	tmp := filepath.Join(workDir, "words.json")
	if err := os.WriteFile(tmp, raw, 0o644); err != nil {
		return finish(ctx, bus, d, msg, runner.Result{Code: "WRITE", Message: err.Error(), Retryable: true})
	}
	_ = publishProgress(ctx, bus, msg, 90, "upload", "Uploading words.json")
	if err := store.UploadFile(ctx, cfg.MediaBucket, wordsKey, tmp, "application/json"); err != nil {
		return finish(ctx, bus, d, msg, runner.Result{Code: "UPLOAD", Message: err.Error(), Retryable: true})
	}

	_ = publishProgress(ctx, bus, msg, 100, "done", "Transcription completed")
	return finish(ctx, bus, d, msg, runner.Result{OK: true, Output: map[string]any{
		"wordsKey":      wordsKey,
		"language":      tr.Language,
		"text":          tr.Text,
		"provider":      "assemblyai",
		"providerJobId": jobID,
		"words":         words,
	}})
}

func handleMock(ctx context.Context, bus *topology.Bus, store *s3store.Client, cfg Config, d amqp.Delivery, msg *envelope.Message, req jobPayload, workDir string) error {
	_ = publishProgress(ctx, bus, msg, 20, "mock", "Loading recorded AssemblyAI words")
	src := external.AssemblyAIWordsPath()
	raw, err := os.ReadFile(src)
	if err != nil {
		return finish(ctx, bus, d, msg, runner.Result{Code: "MOCK_READ", Message: err.Error()})
	}

	var wrap struct {
		Language      string           `json:"language"`
		Text          string           `json:"text"`
		ProviderJobID string           `json:"providerJobId"`
		Words         []map[string]any `json:"words"`
	}
	if err := json.Unmarshal(raw, &wrap); err != nil {
		return finish(ctx, bus, d, msg, runner.Result{Code: "MOCK_PARSE", Message: err.Error()})
	}
	jobID := wrap.ProviderJobID
	if jobID == "" {
		if b, err := os.ReadFile(external.AssemblyAIProviderJobPath()); err == nil {
			jobID = strings.TrimSpace(string(b))
		}
	}
	if jobID == "" {
		jobID = "mock-assemblyai"
	}

	outRaw, err := json.Marshal(map[string]any{
		"provider":      "mock",
		"providerJobId": jobID,
		"language":      wrap.Language,
		"text":          wrap.Text,
		"words":         wrap.Words,
	})
	if err != nil {
		return finish(ctx, bus, d, msg, runner.Result{Code: "ENCODE", Message: err.Error()})
	}
	tmp := filepath.Join(workDir, "words.json")
	if err := os.WriteFile(tmp, outRaw, 0o644); err != nil {
		return finish(ctx, bus, d, msg, runner.Result{Code: "WRITE", Message: err.Error(), Retryable: true})
	}

	markerKey := fmt.Sprintf("media/%s/transcript/provider.job", req.MediaID)
	if err := writeProviderJob(ctx, store, cfg.MediaBucket, markerKey, workDir, jobID); err != nil {
		return finish(ctx, bus, d, msg, runner.Result{Code: "MARKER_WRITE", Message: err.Error(), Retryable: true})
	}

	wordsKey := fmt.Sprintf("media/%s/transcript/words.json", req.MediaID)
	_ = publishProgress(ctx, bus, msg, 90, "upload", "Uploading mocked words.json")
	if err := store.UploadFile(ctx, cfg.MediaBucket, wordsKey, tmp, "application/json"); err != nil {
		return finish(ctx, bus, d, msg, runner.Result{Code: "UPLOAD", Message: err.Error(), Retryable: true})
	}
	_ = publishProgress(ctx, bus, msg, 100, "done", "Mock transcription completed")
	return finish(ctx, bus, d, msg, runner.Result{OK: true, Output: map[string]any{
		"wordsKey":      wordsKey,
		"language":      wrap.Language,
		"text":          wrap.Text,
		"provider":      "mock",
		"providerJobId": jobID,
		"words":         wrap.Words,
	}})
}

func readProviderJob(ctx context.Context, store *s3store.Client, bucket, key, workDir string) (string, error) {
	dest := filepath.Join(workDir, "provider.job")
	if err := store.DownloadFile(ctx, bucket, key, dest); err != nil {
		if isNotFound(err) {
			return "", nil
		}
		return "", err
	}
	raw, err := os.ReadFile(dest)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(raw)), nil
}

func writeProviderJob(ctx context.Context, store *s3store.Client, bucket, key, workDir, jobID string) error {
	path := filepath.Join(workDir, "provider.job")
	if err := os.WriteFile(path, []byte(jobID), 0o644); err != nil {
		return err
	}
	return store.UploadFile(ctx, bucket, key, path, "text/plain")
}

func isNotFound(err error) bool {
	if err == nil {
		return false
	}
	s := strings.ToLower(err.Error())
	return strings.Contains(s, "nosuchkey") || strings.Contains(s, "not found") || strings.Contains(s, "404")
}

func finish(ctx context.Context, bus *topology.Bus, d amqp.Delivery, msg *envelope.Message, r runner.Result) error {
	return runner.Finish(ctx, bus, d, "transcribe", msg, r)
}

func publishProgress(ctx context.Context, bus *topology.Bus, msg *envelope.Message, pct float64, stage, message string) error {
	return runner.PublishProgress(ctx, bus, "transcribe", msg, pct, stage, message)
}
