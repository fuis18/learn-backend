package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"time"

	"offline-first/internal/api"
	"offline-first/internal/platform/db"
	"offline-first/internal/platform/logger"
)

func main() {
	// Healthcheck mode: used by Container (image is scratch). It runs before
	// the logger is configured, so it stays silent and dependency-free.
	if len(os.Args) > 1 && os.Args[1] == "-healthcheck" {
		healthcheck()
		return
	}

	// Structured logging from the very beginning, so every later line
	// (startup, middlewares, handlers, db) goes through the same handler.
	// LOG_FORMAT=text|json and LOG_LEVEL=debug|info|warn|error.
	logger.Setup()

	// Database: connect and migrate before serving
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	if err := db.Connect(ctx); err != nil {
		slog.Error("database connection failed", slog.Any("error", err))
		os.Exit(1)
	}
	if err := db.Migrate(ctx); err != nil {
		slog.Error("migration failed", slog.Any("error", err))
		os.Exit(1)
	}
	defer db.Close()
	slog.Info("database connected and up to date")

	// HTTP API: routes, middlewares and every feature slice are built
	// inside api.NewHandler, so this file only owns the process lifecycle
	// (logging, database, server) and knows nothing about the features.
	handler, err := api.NewHandler(db.Pool)
	if err != nil {
		slog.Error("api setup failed", slog.Any("error", err))
		os.Exit(1)
	}

	// Server configuration
	srv := &http.Server{
		Addr:              ":8080",
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
	}

	slog.Info("server listening", slog.String("addr", "http://localhost"+srv.Addr))

	if err := srv.ListenAndServe(); err != nil {
		slog.Error("server failed to start", slog.Any("error", err))
		os.Exit(1)
	}
}

// healthcheck asks /health and exits 1 unless it answers 200. It is the
// Containerfile's healthcheck (the image is FROM scratch: no shell, no
// curl), so it must not depend on the logger or the database.
func healthcheck() {
	client := http.Client{Timeout: 2 * time.Second}
	resp, err := client.Get("http://localhost:8080/health")
	if err != nil {
		os.Exit(1)
	}
	// One-shot process: close explicitly and discard error for the linter.
	_ = resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		os.Exit(1)
	}
}
