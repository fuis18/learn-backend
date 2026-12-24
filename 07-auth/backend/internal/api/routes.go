package api

import (
	"net/http"

	"auth/internal/features/auth"
	"auth/internal/features/health"
	"auth/internal/features/product"
	"auth/internal/features/sales"
	"auth/internal/platform/metrics"
)

// handlers is the set of feature handlers the router exposes. Grouping them
// keeps routes() a single readable function instead of a list of locals
// threaded through every registration.
type handlers struct {
	health   *health.Handler
	products *product.Handler
	sales    *sales.Handler
	auth     *auth.Handler
}

// routes registers every endpoint on mux.
//
// require wraps an endpoint with the session check: products and sales are
// private, while health, metrics and the auth endpoints (register, login,
// logout) stay public.
func routes(mux *http.ServeMux, h *handlers) {
	require := func(fn http.HandlerFunc) http.Handler {
		return h.auth.RequireAuth(fn)
	}

	// Observability: Prometheus scrape endpoint. It is only reachable on
	// the internal compose network (the prometheus service scrapes
	// backend:8080 directly); nginx never exposes it publicly.
	mux.Handle("GET /metrics", metrics.Handler())

	// Handlers
	mux.HandleFunc("GET /health", h.health.Check)
	mux.HandleFunc("GET /api/health", h.health.Check)

	// API: auth (register/login/logout are public, me needs a session)
	mux.HandleFunc("POST /api/auth/register", h.auth.Register)
	mux.HandleFunc("POST /api/auth/login", h.auth.Login)
	mux.HandleFunc("POST /api/auth/logout", h.auth.Logout)
	mux.Handle("GET /api/auth/me", require(h.auth.Me))

	// API: products CRUD (JSON) — session required
	mux.Handle("GET /api/products", require(h.products.List))
	mux.Handle("POST /api/products", require(h.products.Create))
	// Literal segment before {id}: the import is not a product id.
	mux.Handle("POST /api/products/import", require(h.products.Import))
	mux.Handle("GET /api/products/{id}", require(h.products.Get))
	mux.Handle("PATCH /api/products/{id}", require(h.products.Update))
	mux.Handle("DELETE /api/products/{id}", require(h.products.Delete))

	// API: sales (list+filters, items, export, reports, delete) — session required
	mux.Handle("GET /api/sales", require(h.sales.List))
	mux.Handle("POST /api/sales", require(h.sales.Create))
	mux.Handle("GET /api/sales/export", require(h.sales.Export))
	mux.Handle("GET /api/sales/{id}/items", require(h.sales.Items))
	mux.Handle("POST /api/sales/{id}/report", require(h.sales.CreateReport))
	mux.Handle("GET /api/sales/{id}/report", require(h.sales.GetReport))
	mux.Handle("DELETE /api/sales/{id}/report", require(h.sales.CancelReport))
	mux.Handle("DELETE /api/sales/{id}", require(h.sales.Delete))
}
