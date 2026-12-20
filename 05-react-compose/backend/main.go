package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"time"

	"react-compose/controllers"
	"react-compose/db"
	"react-compose/logger"
	"react-compose/middleware"
)

// Hooks replaced by tests so main/run can be exercised without exiting
// the process or binding a real port.
var (
	exit   = os.Exit
	listen = func(srv *http.Server) error { return srv.ListenAndServe() }
)

func main() {
	// Logger: structured logging with log/slog, configured by LOG_FORMAT and
	// LOG_LEVEL. Must run before anything else logs.
	l := logger.Setup()

	if err := run(l, ":8080"); err != nil {
		exit(1)
	}
}

// run connects and migrates the database, then serves HTTP on addr.
// Every failure is logged here with its context before being returned.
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

	srv := newServer(addr)
	l.Info("server listening", slog.String("addr", "http://localhost"+srv.Addr))

	if err := listen(srv); err != nil {
		l.Error("critical error starting the server", slog.Any("error", err))
		return err
	}
	return nil
}

// newServer builds the HTTP server with routes and middlewares.
func newServer(addr string) *http.Server {
	// Routing
	mux := http.NewServeMux()

	// Handlers
	mux.HandleFunc("GET /health", controllers.Health)

	// API: products CRUD (JSON)
	mux.HandleFunc("GET /api/products", controllers.ListProducts)
	mux.HandleFunc("POST /api/products", controllers.CreateProduct)
	mux.HandleFunc("GET /api/products/{id}", controllers.GetProduct)
	mux.HandleFunc("PATCH /api/products/{id}", controllers.UpdateProduct)
	mux.HandleFunc("DELETE /api/products/{id}", controllers.DeleteProduct)

	// Middlewares: RequestID outermost (every log line of a request carries
	// its request_id), then Logger so it records the 500 produced by Recover.
	handler := middleware.RequestID(middleware.Logger(middleware.Recover(mux)))

	// Server configuration
	return &http.Server{
		Addr:              addr,
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
	}
}
