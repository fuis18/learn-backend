// Package api assembles the HTTP API. It builds every feature slice
// (repository → service → handler), registers the routes on the router
// and wraps the router with the shared middlewares, so main.go only has
// to ask for a handler and hand it to the server.
package api

import (
        "fmt"
        "net/http"

        "github.com/jackc/pgx/v5/pgxpool"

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
        "offline-first/internal/platform/middleware"
)

// NewHandler builds the whole HTTP API over the connection pool and returns
// the root handler the server should run, middlewares included.
//
// The auth configuration comes from the environment: a missing or short
// JWT_ACCESS_SECRET or REFRESH_SECRET is an error, because tokens and
// cookies must never be signed with an empty or guessable key. Every other
// failure of the wiring is reported the same way, so main can treat "the
// API could not be built" as a startup error without knowing what is
// inside.
func NewHandler(pool *pgxpool.Pool) (http.Handler, error) {
        cfg, err := auth.ConfigFromEnv()
        if err != nil {
                return nil, fmt.Errorf("auth config: %w", err)
        }

        // Composition root: each vertical slice is assembled bottom-up
        // (repository → service → handler) and the handlers are the only
        // thing the router ever sees.
        h := &handlers{
                health:        health.NewHandler(health.NewService(health.NewRepository(pool))),
                products:      product.NewHandler(product.NewService(product.NewRepository(pool))),
                inventory:     inventory.NewHandler(inventory.NewService(inventory.NewRepository(pool))),
                ingredients:   ingredient.NewHandler(ingredient.NewService(ingredient.NewRepository(pool))),
                units:         unit.NewHandler(unit.NewService(unit.NewRepository(pool))),
                recipes:       recipe.NewHandler(recipe.NewService(recipe.NewRepository(pool))),
                sales:         sales.NewHandler(sales.NewService(sales.NewRepository(pool))),
                auth:          auth.NewHandler(auth.NewService(auth.NewRepository(pool), cfg), cfg),
                admin:         admin.NewHandler(admin.NewService(admin.NewRepository(pool))),
                presentations: presentation.NewHandler(presentation.NewService(presentation.NewRepository(pool))),
        }

        mux := http.NewServeMux()
        routes(mux, h)

        // Middlewares: RequestID outermost so both the access log and every
        // handler line carry request_id; Recover inside so Logger records
        // the 500 it answers; Instrument outside Recover so a recovered panic
        // is still observed with its final status code.
        return middleware.RequestID(
                middleware.Logger(
                        metrics.Instrument(
                                middleware.Recover(mux),
                        ),
                ),
        ), nil
}
