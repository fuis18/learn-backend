package unit

import (
	"context"
	"log/slog"
	"strings"

	"cache-aside/internal/platform/apperr"
	"cache-aside/internal/platform/logger"
	"cache-aside/internal/platform/metrics"
)

// repository is the narrow surface the service needs. The concrete
// *Repository implements it; tests can use an in-memory fake.
type repository interface {
	List(ctx context.Context) ([]Unit, error)
	Get(ctx context.Context, id int) (Unit, error)
	InUse(ctx context.Context, id int) (bool, error)
	Create(ctx context.Context, in Unit) (Unit, error)
	Update(ctx context.Context, id int, patch UnitPatch) (Unit, error)
	Delete(ctx context.Context, id int) error
}

// Service owns the unit catalog rules: validation, uniqueness hand-off and
// the guard that prevents a type change on a unit that is already in use.
type Service struct {
	repo repository
}

// NewService wires the service to its repository.
func NewService(repo repository) *Service {
	return &Service{repo: repo}
}

// List returns every unit.
func (s *Service) List(ctx context.Context) ([]Unit, error) {
	return s.repo.List(ctx)
}

// Get returns one unit by id.
func (s *Service) Get(ctx context.Context, id int) (Unit, error) {
	return s.repo.Get(ctx, id)
}

// Create validates the payload and persists the unit. The repository turns
// a duplicate abbreviation into a KindConflict error.
func (s *Service) Create(ctx context.Context, in Unit) (Unit, error) {
	in.Name = strings.TrimSpace(in.Name)
	in.Abbreviation = strings.TrimSpace(in.Abbreviation)
	in.UnitType = normalizeType(in.UnitType)

	if msg := validate(in); msg != "" {
		return Unit{}, apperr.Invalid(msg)
	}

	created, err := s.repo.Create(ctx, in)
	if err != nil {
		return Unit{}, err
	}

	logger.From(ctx).Info("unit created",
		slog.Int("id", created.ID),
		slog.String("abbreviation", created.Abbreviation),
		slog.String("unit_type", created.UnitType),
	)
	metrics.UnitsCreated.Inc()
	return created, nil
}

// Update validates each field present in the patch and applies it.
//
// Changing unit_type is only allowed when no inventory item or recipe
// ingredient uses the unit: existing conversions would silently become
// invalid. Changing base_multiplier is allowed; the repository recalculates
// the recipe cost cache after the write.
func (s *Service) Update(ctx context.Context, id int, patch UnitPatch) (Unit, error) {
	if patch.Name != nil {
		trimmed := strings.TrimSpace(*patch.Name)
		if trimmed == "" {
			return Unit{}, apperr.Invalid("name is required")
		}
		patch.Name = &trimmed
	}
	if patch.Abbreviation != nil {
		trimmed := strings.TrimSpace(*patch.Abbreviation)
		if trimmed == "" {
			return Unit{}, apperr.Invalid("abbreviation is required")
		}
		patch.Abbreviation = &trimmed
	}
	if patch.BaseMultiplier != nil && *patch.BaseMultiplier <= 0 {
		return Unit{}, apperr.Invalid("baseMultiplier must be > 0")
	}
	if patch.UnitType != nil {
		normalized := normalizeType(*patch.UnitType)
		if !validUnitType(normalized) {
			return Unit{}, apperr.Invalid("unitType must be MASA, VOLUMEN, UNIDADES or OTRO")
		}
		patch.UnitType = &normalized
	}
	if patch.Name == nil && patch.Abbreviation == nil &&
		patch.BaseMultiplier == nil && patch.UnitType == nil {
		return Unit{}, apperr.Invalid("no fields to update")
	}

	if patch.UnitType != nil {
		current, err := s.repo.Get(ctx, id)
		if err != nil {
			return Unit{}, err
		}
		if current.UnitType != *patch.UnitType {
			inUse, err := s.repo.InUse(ctx, id)
			if err != nil {
				return Unit{}, err
			}
			if inUse {
				return Unit{}, apperr.Conflict("cannot change the type of a unit that is in use")
			}
		}
	}

	updated, err := s.repo.Update(ctx, id, patch)
	if err != nil {
		return Unit{}, err
	}

	logger.From(ctx).Info("unit updated",
		slog.Int("id", updated.ID),
		slog.String("abbreviation", updated.Abbreviation),
		slog.String("unit_type", updated.UnitType),
	)
	return updated, nil
}

// Delete removes a unit unless inventory or a recipe ingredient still uses
// it.
func (s *Service) Delete(ctx context.Context, id int) error {
	inUse, err := s.repo.InUse(ctx, id)
	if err != nil {
		return err
	}
	if inUse {
		return apperr.Conflict("unit is in use")
	}

	if err := s.repo.Delete(ctx, id); err != nil {
		return err
	}

	logger.From(ctx).Info("unit deleted", slog.Int("id", id))
	return nil
}

func normalizeType(t string) string {
	return strings.ToUpper(strings.TrimSpace(t))
}

func validUnitType(t string) bool {
	switch t {
	case "MASA", "VOLUMEN", "UNIDADES", "OTRO":
		return true
	default:
		return false
	}
}

func validate(in Unit) string {
	if in.Name == "" {
		return "name is required"
	}
	if in.Abbreviation == "" {
		return "abbreviation is required"
	}
	if in.BaseMultiplier <= 0 {
		return "baseMultiplier must be > 0"
	}
	if !validUnitType(in.UnitType) {
		return "unitType must be MASA, VOLUMEN, UNIDADES or OTRO"
	}
	return ""
}
