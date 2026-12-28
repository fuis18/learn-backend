package main

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"time"

	"offline-first/internal/api"
	"offline-first/internal/platform/db"
	"offline-first/internal/platform/logger"
)

// Hooks replaced by tests so main/run/healthcheck can be exercised without
// exiting the process or binding a real port.
var (
	exit   = os.Exit
	listen = func(srv *http.Server) error { return srv.ListenAndServe() }
	// healthURL is what -healthcheck probes; tests point it at a local server.
	healthURL = "http://localhost:8080/health"
)

func main() {
	// Healthcheck mode: used by Container (image is scratch). It runs before
	// the logger is configured, so it stays silent and dependency-free.
	if len(os.Args) > 1 && os.Args[1] == "-healthcheck" {
		if err := healthcheck(); err != nil {
			exit(1)
		}
		return
	}

	// Structured logging from the very beginning, so every later line
	// (startup, middlewares, handlers, db) goes through the same handler.
	// LOG_FORMAT=text|json and LOG_LEVEL=debug|info|warn|error.
	l := logger.Setup()

	if err := run(l, ":8080"); err != nil {
		exit(1)
	}
}

// healthcheck asks the local server for /health and succeeds only on a 200
// within the 2-second timeout (the image has no shell to run curl).
func healthcheck() error {
	client := http.Client{Timeout: 2 * time.Second}
	resp, err := client.Get(healthURL)
	if err != nil {
		return fmt.Errorf("healthcheck: %w", err)
	}
	// One-shot process: close explicitly and discard error for the linter.
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("healthcheck: status %d", resp.StatusCode)
	}
	return nil
}

// run connects and migrates the database, builds the API and serves HTTP on
// addr. Every failure is logged here with its context before being returned,
// so main only has to translate an error into an exit code.
func run(l *slog.Logger, addr string) error {
	// Database: connect and migrate before serving
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	if err := db.Connect(ctx); err != nil {
		l.Error("database connection failed", slog.Any("error", err))
		return err
	}
	defer db.Close()
	if err := db.Migrate(ctx); err != nil {
		l.Error("migration failed", slog.Any("error", err))
		return err
	}
	l.Info("database connected and up to date")

	// HTTP API: routes, middlewares and every feature slice are built
	// inside api.NewHandler, so this file only owns the process lifecycle
	// (logging, database, server) and knows nothing about the features.
	handler, err := api.NewHandler(db.Pool)
	if err != nil {
		l.Error("api setup failed", slog.Any("error", err))
		return err
	}

	srv := newServer(addr, handler)
	l.Info("server listening", slog.String("addr", "http://localhost"+srv.Addr))

	if err := listen(srv); err != nil {
		l.Error("server failed to start", slog.Any("error", err))
		return err
	}
	return nil
}

// newServer builds the HTTP server around the handler (the routes and
// middlewares api.NewHandler owns) with a read-header timeout.
func newServer(addr string, handler http.Handler) *http.Server {
	return &http.Server{
		Addr:              addr,
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
	}
}
