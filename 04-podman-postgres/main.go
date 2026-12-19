package main

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"time"

	"podman-postgres/controllers"
	"podman-postgres/db"
	"podman-postgres/middleware"
)

// Hooks replaced by tests so main/run can be exercised without exiting
// the process or binding a real port.
var (
	fatalf = log.Fatalf
	listen = func(srv *http.Server) error { return srv.ListenAndServe() }
)

func main() {
	if err := run(":8080"); err != nil {
		fatalf("❌ %v", err)
	}
}

// run prepares templates and database, then serves HTTP on addr.
func run(addr string) error {
	if err := controllers.LoadTemplates("views/index.html"); err != nil {
		return fmt.Errorf("loading templates failed: %w", err)
	}

	// Database: connect and migrate before serving
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	if err := db.Connect(ctx); err != nil {
		return fmt.Errorf("database connection failed: %w", err)
	}
	defer db.Close()

	if err := db.Migrate(ctx); err != nil {
		return fmt.Errorf("migration failed: %w", err)
	}
	log.Printf("✅ Database connected and up to date")

	srv := newServer(addr)
	log.Printf("🚀 Server listening at http://localhost%s\n", srv.Addr)

	if err := listen(srv); err != nil {
		return fmt.Errorf("critical error starting the server: %w", err)
	}
	return nil
}

// newServer builds the HTTP server with routes and middlewares.
func newServer(addr string) *http.Server {
	// Routing
	mux := http.NewServeMux()

	// Static files (css, js)
	mux.Handle("GET /static/", http.StripPrefix("/static/", http.FileServer(http.Dir("static"))))

	// Handlers
	mux.HandleFunc("GET /", controllers.Home)
	mux.HandleFunc("GET /health", controllers.Health)

	// API: products CRUD (JSON)
	mux.HandleFunc("GET /api/products", controllers.ListProducts)
	mux.HandleFunc("POST /api/products", controllers.CreateProduct)
	mux.HandleFunc("GET /api/products/{id}", controllers.GetProduct)
	mux.HandleFunc("PUT /api/products/{id}", controllers.ReplaceProduct)
	mux.HandleFunc("PATCH /api/products/{id}", controllers.UpdateProduct)
	mux.HandleFunc("DELETE /api/products/{id}", controllers.DeleteProduct)

	// Middlewares: Recover inside so Logger records the 500
	handler := middleware.Logger(middleware.Recover(mux))

	// Server configuration
	return &http.Server{
		Addr:              addr,
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
	}
}
