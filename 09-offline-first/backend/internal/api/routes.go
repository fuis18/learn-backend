package api

import (
        "net/http"

        "offline-first/internal/features/admin"
        "offline-first/internal/features/auth"
        "offline-first/internal/features/health"
        "offline-first/internal/features/ingredient"
        "offline-first/internal/features/inventory"
        "offline-first/internal/features/presentation"
        "offline-first/internal/features/product"
        "offline-first/internal/features/recipe"
        "offline-first/internal/features/sales"
        "offline-first/internal/features/unit"
        "offline-first/internal/platform/metrics"
)

// handlers is the set of feature handlers the router exposes. Grouping
// them keeps routes() a single readable function instead of a list of
// locals threaded through every registration.
type handlers struct {
        health        *health.Handler
        products      *product.Handler
        inventory     *inventory.Handler
        ingredients   *ingredient.Handler
        units         *unit.Handler
        recipes       *recipe.Handler
        sales         *sales.Handler
        auth          *auth.Handler
        admin         *admin.Handler
        presentations *presentation.Handler
}

// routes registers every endpoint on mux.
//
// require wraps an endpoint with the auth check: every API endpoint
// except health, metrics and the auth endpoints (register, login,
// refresh) requires a valid access JWT. logout is special: it accepts
// the refresh cookie (not the access JWT) so the cookie can be cleared
// even when the access token has already expired.
func routes(mux *http.ServeMux, h *handlers) {
        require := func(fn http.HandlerFunc) http.Handler {
                return h.auth.RequireAuth(fn)
        }

        // Observability: Prometheus scrape endpoint. It is only reachable
        // on the internal compose network (the prometheus service scrapes
        // backend:8080 directly); nginx never exposes it publicly.
        mux.Handle("GET /metrics", metrics.Handler())

        // Handlers
        mux.HandleFunc("GET /health", h.health.Check)
        mux.HandleFunc("GET /api/health", h.health.Check)

        // API: auth (register, login, refresh are public; logout accepts the
        // refresh cookie; me requires the access JWT)
        mux.HandleFunc("POST /api/auth/register", h.auth.Register)
        mux.HandleFunc("POST /api/auth/login", h.auth.Login)
        mux.HandleFunc("POST /api/auth/refresh", h.auth.Refresh)
        mux.HandleFunc("POST /api/auth/logout", h.auth.Logout)
        mux.Handle("GET /api/auth/me", require(h.auth.Me))

        // API: products CRUD (JSON) — access JWT required
        mux.Handle("GET /api/products", require(h.products.List))
        mux.Handle("POST /api/products", require(h.products.Create))
        mux.Handle("GET /api/products/{id}", require(h.products.Get))
        mux.Handle("PATCH /api/products/{id}", require(h.products.Update))
        mux.Handle("DELETE /api/products/{id}", require(h.products.Delete))

        // API: ingredients CRUD (JSON) — access JWT required
        mux.Handle("GET /api/ingredients", require(h.ingredients.List))
        mux.Handle("POST /api/ingredients", require(h.ingredients.Create))
        mux.Handle("GET /api/ingredients/{id}", require(h.ingredients.Get))
        mux.Handle("PATCH /api/ingredients/{id}", require(h.ingredients.Update))
        mux.Handle("DELETE /api/ingredients/{id}", require(h.ingredients.Delete))

        // API: inventory CRUD (JSON) plus the stock and quote endpoints —
        // access JWT required.
        mux.Handle("GET /api/inventory", require(h.inventory.List))
        mux.Handle("POST /api/inventory", require(h.inventory.Create))
        // /api/inventory/quote must be registered before /{id} patterns:
        // ServeMux picks the most specific pattern, but keeping the literal
        // first documents the intent.
        mux.Handle("GET /api/inventory/quote", require(h.inventory.Quote))
        mux.Handle("GET /api/inventory/{id}", require(h.inventory.Get))
        mux.Handle("PATCH /api/inventory/{id}", require(h.inventory.Update))
        mux.Handle("POST /api/inventory/{id}/stock", require(h.inventory.AddStock))
        mux.Handle("DELETE /api/inventory/{id}", require(h.inventory.Delete))

        // API: units CRUD (JSON) — access JWT required
        mux.Handle("GET /api/units", require(h.units.List))
        mux.Handle("POST /api/units", require(h.units.Create))
        mux.Handle("GET /api/units/{id}", require(h.units.Get))
        mux.Handle("PATCH /api/units/{id}", require(h.units.Update))
        mux.Handle("DELETE /api/units/{id}", require(h.units.Delete))

        // API: recipes CRUD (JSON) — access JWT required
        mux.Handle("GET /api/recipes", require(h.recipes.List))
        mux.Handle("POST /api/recipes", require(h.recipes.Create))
        mux.Handle("GET /api/recipes/{id}", require(h.recipes.Get))
        mux.Handle("PUT /api/recipes/{id}", require(h.recipes.Update))
        mux.Handle("DELETE /api/recipes/{id}", require(h.recipes.Delete))

        // API: sales (list+filters, items, export, report flag, delete) — access JWT required
        mux.Handle("GET /api/sales", require(h.sales.List))
        mux.Handle("POST /api/sales", require(h.sales.Create))
        mux.Handle("GET /api/sales/export", require(h.sales.Export))
        mux.Handle("GET /api/sales/{id}/items", require(h.sales.Items))
        mux.Handle("POST /api/sales/{id}/report", require(h.sales.CreateReport))
        mux.Handle("GET /api/sales/{id}/report", require(h.sales.GetReport))
        mux.Handle("DELETE /api/sales/{id}/report", require(h.sales.DeleteReport))
        mux.Handle("DELETE /api/sales/{id}", require(h.sales.Delete))

        // API: admin (sale report review queue, suppliers CRUD) — access JWT
        // required. The admin subdomain only changes which SPA shell reaches
        // them; access is controlled here so a direct call to /api/admin/*
        // from anywhere still needs a valid token.
        mux.Handle("GET /api/admin/sale-reports", require(h.admin.ListReportedSales))
        mux.Handle("POST /api/admin/sale-reports/{id}/approve", require(h.admin.ApproveReport))
        mux.Handle("DELETE /api/admin/sale-reports/{id}", require(h.admin.CancelReport))
        mux.Handle("GET /api/admin/suppliers", require(h.admin.ListSuppliers))
        mux.Handle("POST /api/admin/suppliers", require(h.admin.CreateSupplier))
        mux.Handle("GET /api/admin/suppliers/{id}", require(h.admin.GetSupplier))
        mux.Handle("PATCH /api/admin/suppliers/{id}", require(h.admin.UpdateSupplier))
        mux.Handle("DELETE /api/admin/suppliers/{id}", require(h.admin.DeleteSupplier))

        // API: supplier presentations CRUD (what each supplier sells of an
        // ingredient: the package and its price) — access JWT required. The
        // admin subdomain is where the UI manages them; recipes and products
        // cost their ingredients through them.
        mux.Handle("GET /api/admin/presentations", require(h.presentations.List))
        mux.Handle("POST /api/admin/presentations", require(h.presentations.Create))
        mux.Handle("GET /api/admin/presentations/{id}", require(h.presentations.Get))
        mux.Handle("PATCH /api/admin/presentations/{id}", require(h.presentations.Update))
        mux.Handle("DELETE /api/admin/presentations/{id}", require(h.presentations.Delete))
}
