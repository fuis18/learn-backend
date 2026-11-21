package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"time"

	"https-anubis/controllers"
	"https-anubis/db"
	"https-anubis/logger"
	"https-anubis/middleware"
)

func main() {
	// Healthcheck mode: used by Container (image is scratch). It runs before
	// the logger is configured, so it stays silent and dependency-free.
	if len(os.Args) > 1 && os.Args[1] == "-healthcheck" {
		client := http.Client{Timeout: 2 * time.Second}
		resp, err := client.Get("http://localhost:8080/health")
		if err != nil || resp.StatusCode != http.StatusOK {
			os.Exit(1)
		}
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			os.Exit(1)
		}
		return
	}

	// Structured logging from the very beginning, so every later line
	// (startup, middlewares, controllers, db) goes through the same handler.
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
	puerto := ":8080"
	srv := &http.Server{
		Addr:              puerto,
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
	}

	slog.Info("server listening", slog.String("addr", "http://localhost"+srv.Addr))

	if err := srv.ListenAndServe(); err != nil {
		slog.Error("server failed to start", slog.Any("error", err))
		os.Exit(1)
	}
}
