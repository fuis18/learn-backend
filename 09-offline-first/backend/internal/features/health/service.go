package health

import (
	"context"
	"log/slog"
	"time"

	"offline-first/internal/platform/logger"
)

// checkTimeout is the budget the health check grants PostgreSQL before the
// endpoint answers 503. A database that needs longer than this to answer a
// ping is already a problem worth reporting.
const checkTimeout = 300 * time.Millisecond

// Service turns the repository ping into a health verdict. It owns the
// timeout policy and the warning log, and knows neither net/http nor SQL.
type Service struct {
	repo *Repository
}

// NewService wires the service to its repository.
func NewService(repo *Repository) *Service {
	return &Service{repo: repo}
}

// Check pings PostgreSQL within the health budget. It returns the latency
// measured (up or down, so both answers can report it) and the failure, if
// any.
func (s *Service) Check(ctx context.Context) (time.Duration, error) {
	ctx, cancel := context.WithTimeout(ctx, checkTimeout)
	defer cancel()

	latency, err := s.repo.Ping(ctx)
	if err != nil {
		logger.From(ctx).Warn("health check failed",
			slog.String("check", "postgres"),
			slog.Any("error", err),
			slog.Int64("latency_ms", latency.Milliseconds()),
		)
	}
	return latency, err
}
