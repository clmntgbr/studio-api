package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"go-api/internal/worker/silenceworker"

	"github.com/joho/godotenv"
)

func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)))
	if err := run(); err != nil {
		slog.Error("worker-silence stopped", "err", err)
		os.Exit(1)
	}
}

// run returns nil on SIGINT/SIGTERM and an error when the worker cannot start
// or stops on its own, so the process exits non-zero and the orchestrator sees it.
func run() error {
	_ = godotenv.Load()
	cfg, err := silenceworker.LoadConfigFromEnv()
	if err != nil {
		return fmt.Errorf("config: %w", err)
	}

	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()

	return silenceworker.Run(ctx, cfg)
}
