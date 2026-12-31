package unit

import (
	"context"
	"fmt"
	"log/slog"
	"strings"

	"offline-first/internal/platform/apperr"
	"offline-first/internal/platform/cache"
	"offline-first/internal/platform/logger"
	"offline-first/internal/platform/metrics"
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
// Reads go through a cache-aside store (phase 8): the repository is only
// touched on a miss.
type Service struct {
	repo repository
	// A catalog caches two shapes, so it needs two stores: whole lists and
	// single rows. Both register under the same name, so Invalidate("unit")
	// drops both.
	lists *cache.Cache[[]Unit]
	items *cache.Cache[Unit]
}

// NewService wires the service to its repository and creates the catalog
// caches.
func NewService(repo repository) *Service {
	return &Service{
		repo:  repo,
		lists: cache.New[[]Unit]("unit", cache.DefaultTTL()),
		items: cache.New[Unit]("unit", cache.DefaultTTL()),
	}
}

// clear drops both stores of the unit catalog. Both are registered
// under the catalog name, so Invalidate finds them, drops them and counts
// the invalidation once for the dashboard.
func (s *Service) clear() {
	cache.Invalidate("unit")
}

// List returns every unit, through the cache.
func (s *Service) List(ctx context.Context) ([]Unit, error) {
	const key = "list:all"
	if units, ok := s.lists.Get(key); ok {
		return units, nil
	}
	units, err := s.repo.List(ctx)
	if err != nil {
		return nil, err
	}
	s.lists.Set(key, units)
	return units, nil
}

// Get returns one unit by id, through the cache.
func (s *Service) Get(ctx context.Context, id int) (Unit, error) {
	key := fmt.Sprintf("id:%d", id)
	if u, ok := s.items.Get(key); ok {
		return u, nil
	}
	u, err := s.repo.Get(ctx, id)
	if err != nil {
		return Unit{}, err
	}
	s.items.Set(key, u)
	return u, nil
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
	// A brand-new unit is referenced by nothing yet, so only the unit
	// catalog goes stale.
	s.clear()
	return created, nil
}

// Update validates each field present in the patch and applies it.
//
// Changing unit_type is only allowed when no inventory package, ingredient
// or recipe ingredient uses the unit: existing conversions would silently
// become invalid. Changing base_multiplier is allowed; the repository
// recalculates the recipe cost cache after the write.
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
			return Unit{}, apperr.Invalid("unitType must be MASS, VOLUME, UNITS or OTHER")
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
	s.invalidateUpdate(patch)
	return updated, nil
}

// Delete removes a unit unless an inventory package, an ingredient or a
// recipe ingredient still uses it.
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

	// InUse already guaranteed that no package, ingredient or recipe line
	// references the unit, so only the unit catalog goes stale.
	s.clear()

	logger.From(ctx).Info("unit deleted", slog.Int("id", id))
	return nil
}

// invalidateUpdate drops the catalogs a unit update makes stale. Every
// ingredient, inventory and recipe read embeds the unit row (name,
// abbreviation, type and base_multiplier appear in their SELECTs), so those
// catalogs always go. Product rows embed unit_abbreviation but not the unit
// name, so an abbreviation change drops product while a name-only update
// leaves it. When base_multiplier changes the repository also recalculates
// recipe costs in the same transaction, and product prices read both the
// unit price and the recalculated recipes.total_price, so product goes too.
func (s *Service) invalidateUpdate(patch UnitPatch) {
	s.clear()
	cache.Invalidate("ingredient", "inventory", "recipe")
	if patch.BaseMultiplier != nil || patch.Abbreviation != nil {
		cache.Invalidate("product")
	}
}

func normalizeType(t string) string {
	return strings.ToUpper(strings.TrimSpace(t))
}

func validUnitType(t string) bool {
	switch t {
	case "MASS", "VOLUME", "UNITS", "OTHER":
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
		return "unitType must be MASS, VOLUME, UNITS or OTHER"
	}
	return ""
}
