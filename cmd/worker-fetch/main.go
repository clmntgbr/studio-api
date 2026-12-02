package main

import (
	"context"
	"log"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"go-api/internal/fetch"

	"github.com/joho/godotenv"
)

func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)))

	_ = godotenv.Load()

	cfg, err := fetch.LoadConfigFromEnv()
	if err != nil {
		log.Fatalf("worker-fetch config: %v", err)
	}

	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()

	if err := fetch.Run(ctx, cfg); err != nil {
		slog.Error("worker-fetch stopped", "err", err)
		return
	}
}
