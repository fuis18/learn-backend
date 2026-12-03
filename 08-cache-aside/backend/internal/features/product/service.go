package product

import (
	"context"
	"log/slog"
	"regexp"
	"strings"

	"cache-aside/internal/platform/apperr"
	"cache-aside/internal/platform/logger"
	"cache-aside/internal/platform/metrics"
)

// digitsOnly matches a barcode value (numeric content, leading zeros allowed).
var digitsOnly = regexp.MustCompile(`^[0-9]+$`)

// Service holds the product business rules. It knows validation, the
// request-scoped logger and the business metrics, but neither net/http
// (it receives a context, not a request) nor pgx (it only talks to the
// repository). Every failure it reports is an *apperr.Error.
type Service struct {
	repo *Repository
}

// NewService wires the service to its repository.
func NewService(repo *Repository) *Service {
	return &Service{repo: repo}
}

// List returns the products matching f. code is validated here (not in the
// repository) because "barcodes are digits only" is a domain rule, not a SQL
// concern.
func (s *Service) List(ctx context.Context, f ListFilter) ([]Product, error) {
	if f.Code != "" && !digitsOnly.MatchString(f.Code) {
		return nil, apperr.Invalid("code must contain only digits")
	}
	return s.repo.List(ctx, f)
}

// Get returns one product by id.
func (s *Service) Get(ctx context.Context, id int) (Product, error) {
	return s.repo.Get(ctx, id)
}

// Create validates the payload, refuses a name another product already
// uses and persists the row. The success side effects (audit line and
// business metric) happen only after the row is really committed.
func (s *Service) Create(ctx context.Context, in Product) (Product, error) {
	if msg := validate(in); msg != "" {
		return Product{}, apperr.Invalid(msg)
	}

	taken, err := s.repo.NameTaken(ctx, in.Name, nil)
	if err != nil {
		return Product{}, err
	}
	if taken {
		return Product{}, apperr.Conflict("name already exists")
	}

	p, err := s.repo.Create(ctx, in)
	if err != nil {
		return Product{}, err
	}

	// Audit trail: the row as persisted (numeric rounding included).
	logger.From(ctx).Info("product created",
		slog.Int("id", p.ID),
		slog.String("code", p.Code),
		slog.String("name", p.Name),
		slog.Float64("price", p.Price),
	)

	// Business metric: products_created_total.
	metrics.ProductsCreated.Inc()

	return p, nil
}

// Update validates the patch (each field present is checked on its own,
// and at least one field must be sent) and applies it.
func (s *Service) Update(ctx context.Context, id int, patch ProductPatch) (Product, error) {
	// The checks run in the order the API documents them: a missing name
	// is reported before the uniqueness check, which is reported before
	// price and code.
	if v := patch.Name; v != nil {
		if strings.TrimSpace(*v) == "" {
			return Product{}, apperr.Invalid("name is required")
		}
		taken, err := s.repo.NameTaken(ctx, *v, &id)
		if err != nil {
			return Product{}, err
		}
		if taken {
			return Product{}, apperr.Conflict("name already exists")
		}
	}
	if v := patch.Price; v != nil && *v < 0 {
		return Product{}, apperr.Invalid("price must be >= 0")
	}
	if v := patch.Code; v != nil && !digitsOnly.MatchString(*v) {
		return Product{}, apperr.Invalid("code must contain only digits")
	}
	if patch.Name == nil && patch.Price == nil && patch.Code == nil {
		return Product{}, apperr.Invalid("no fields to update (send code, name and/or price)")
	}

	p, err := s.repo.Update(ctx, id, patch)
	if err != nil {
		return Product{}, err
	}

	// Audit trail: the final state of the row after the patch.
	logger.From(ctx).Info("product updated",
		slog.Int("id", p.ID),
		slog.String("code", p.Code),
		slog.String("name", p.Name),
		slog.Float64("price", p.Price),
	)

	return p, nil
}

// Delete removes a product, refusing the ones a sale still points at.
func (s *Service) Delete(ctx context.Context, id int) error {
	if err := s.repo.Delete(ctx, id); err != nil {
		return err
	}

	// Audit trail: the row is gone, only the id is left to log.
	logger.From(ctx).Info("product deleted", slog.Int("id", id))
	return nil
}

// validate returns an error message when the payload is not valid.
// code is optional: when empty the database generates it (sequence fallback).
func validate(p Product) string {
	if p.Code != "" && !digitsOnly.MatchString(p.Code) {
		return "code must contain only digits"
	}
	if strings.TrimSpace(p.Name) == "" {
		return "name is required"
	}
	if p.Price < 0 {
		return "price must be >= 0"
	}
	return ""
}
