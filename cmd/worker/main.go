package main

import (
	"context"
	"log"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"go-api/cmd/worker/di"
	"go-api/internal/infrastructure/config"
	"go-api/internal/infrastructure/persistence/schema"
)

func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)))

	env := config.Load()
	if err := env.ValidateForWorker(); err != nil {
		log.Fatalf("config validation failed: %v", err)
	}
	db := config.ConnectDatabase(env)

	if err := schema.AssertModelsMatchDB(db); err != nil {
		log.Fatalf("schema check failed: %v", err)
	}

	container := di.NewContainer(db, env)
	defer container.Conn.Close()

	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()

	go container.Relay.Start(ctx)
	go func() {
		if err := container.ResultsConsumer.Start(ctx); err != nil && ctx.Err() == nil {
			slog.Error("results consumer stopped", "err", err)
		}
	}()
	go func() {
		if err := container.ProgressConsumer.Start(ctx); err != nil && ctx.Err() == nil {
			slog.Error("progress consumer stopped", "err", err)
		}
	}()

	if err := container.Consumer.Start(ctx); err != nil {
		slog.Error("worker stopped with error", "err", err)
		return
	}
}
