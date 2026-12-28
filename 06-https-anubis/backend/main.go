package main

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"time"

	"https-anubis/controllers"
	"https-anubis/db"
	"https-anubis/logger"
	"https-anubis/middleware"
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
	// (startup, middlewares, controllers, db) goes through the same handler.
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
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("healthcheck: status %d", resp.StatusCode)
	}
	return nil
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
		l.Error("server failed to start", slog.Any("error", err))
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
	mux.HandleFunc("GET /api/health", controllers.Health)

	// API: products CRUD (JSON)
	mux.HandleFunc("GET /api/products", controllers.ListProducts)
	mux.HandleFunc("POST /api/products", controllers.CreateProduct)
	mux.HandleFunc("GET /api/products/{id}", controllers.GetProduct)
	mux.HandleFunc("PATCH /api/products/{id}", controllers.UpdateProduct)
	mux.HandleFunc("DELETE /api/products/{id}", controllers.DeleteProduct)

	// API: sales (list+filters, items, export, reports, delete)
	mux.HandleFunc("GET /api/sales", controllers.ListSales)
	mux.HandleFunc("POST /api/sales", controllers.CreateSale)
	mux.HandleFunc("GET /api/sales/export", controllers.ExportSales)
	mux.HandleFunc("GET /api/sales/{id}/items", controllers.GetSaleItems)
	mux.HandleFunc("POST /api/sales/{id}/report", controllers.CreateSaleReport)
	mux.HandleFunc("GET /api/sales/{id}/report", controllers.GetSaleReport)
	mux.HandleFunc("DELETE /api/sales/{id}/report", controllers.CancelSaleReport)
	mux.HandleFunc("DELETE /api/sales/{id}", controllers.DeleteSale)

	// Middlewares: RequestID outermost so both the access log and every
	// controller line carry request_id; Recover inside so Logger records
	// the 500 it answers.
	handler := middleware.RequestID(middleware.Logger(middleware.Recover(mux)))

	// Server configuration
	return &http.Server{
		Addr:              addr,
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
	}
}
