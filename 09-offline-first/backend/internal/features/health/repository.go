// Package health implements the health check endpoint with the same three
// layers as the rest of the API: the repository pings PostgreSQL, the
// service applies the time budget, the handler answers 200 or 503.
package health

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Repository is the only file of the slice that touches pgx: it measures
// how long PostgreSQL takes to answer a ping.
type Repository struct {
	pool *pgxpool.Pool
}

// NewRepository binds the repository to the shared connection pool.
func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{pool: pool}
}

// Ping reports the round trip latency of the database. The error is the
// raw connectivity failure: the service logs it, the handler never sees it.
func (r *Repository) Ping(ctx context.Context) (time.Duration, error) {
	start := time.Now()
	err := r.pool.Ping(ctx)
	return time.Since(start), err
}
