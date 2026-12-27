package api

import (
	"net/http"

	"cache-aside/internal/features/auth"
	"cache-aside/internal/features/health"
	"cache-aside/internal/features/ingredient"
	"cache-aside/internal/features/inventory"
	"cache-aside/internal/features/product"
	"cache-aside/internal/features/recipe"
	"cache-aside/internal/features/sales"
	"cache-aside/internal/features/unit"
	"cache-aside/internal/platform/metrics"
)

// handlers is the set of feature handlers the router exposes. Grouping them
// keeps routes() a single readable function instead of a list of locals
// threaded through every registration.
type handlers struct {
	health      *health.Handler
	products    *product.Handler
	inventory   *inventory.Handler
	ingredients *ingredient.Handler
	units       *unit.Handler
	recipes     *recipe.Handler
	sales       *sales.Handler
	auth        *auth.Handler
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

	// API: ingredients CRUD (JSON) — session required
	mux.Handle("GET /api/ingredients", require(h.ingredients.List))
	mux.Handle("POST /api/ingredients", require(h.ingredients.Create))
	mux.Handle("GET /api/ingredients/{id}", require(h.ingredients.Get))
	mux.Handle("PATCH /api/ingredients/{id}", require(h.ingredients.Update))
	mux.Handle("DELETE /api/ingredients/{id}", require(h.ingredients.Delete))

	// API: inventory CRUD (JSON) — session required
	mux.Handle("GET /api/inventory", require(h.inventory.List))
	mux.Handle("POST /api/inventory", require(h.inventory.Create))
	mux.Handle("GET /api/inventory/{id}", require(h.inventory.Get))
	mux.Handle("PATCH /api/inventory/{id}", require(h.inventory.Update))
	mux.Handle("DELETE /api/inventory/{id}", require(h.inventory.Delete))

	// API: units CRUD (JSON) — session required
	mux.Handle("GET /api/units", require(h.units.List))
	mux.Handle("POST /api/units", require(h.units.Create))
	mux.Handle("GET /api/units/{id}", require(h.units.Get))
	mux.Handle("PATCH /api/units/{id}", require(h.units.Update))
	mux.Handle("DELETE /api/units/{id}", require(h.units.Delete))

	// API: recipes CRUD (JSON) — session required
	mux.Handle("GET /api/recipes", require(h.recipes.List))
	mux.Handle("POST /api/recipes", require(h.recipes.Create))
	mux.Handle("GET /api/recipes/{id}", require(h.recipes.Get))
	mux.Handle("PUT /api/recipes/{id}", require(h.recipes.Update))
	mux.Handle("DELETE /api/recipes/{id}", require(h.recipes.Delete))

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
