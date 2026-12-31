package inventory

import (
	"context"
	"fmt"
	"log/slog"

	"cache-aside/internal/platform/apperr"
	"cache-aside/internal/platform/cache"
	"cache-aside/internal/platform/logger"
	"cache-aside/internal/platform/metrics"
)

// repository is the narrow surface the service needs. The concrete
// *Repository implements it; tests can use an in-memory fake.
type repository interface {
	List(ctx context.Context, f ListFilter) ([]Inventory, error)
	Get(ctx context.Context, id int) (Inventory, error)
	Create(ctx context.Context, in InventoryInput) (Inventory, error)
	Update(ctx context.Context, id int, patch InventoryPatch) (Inventory, error)
	Delete(ctx context.Context, id int) error
	IngredientUnit(ctx context.Context, id int) (int, string, error)
	UnitType(ctx context.Context, id int) (string, error)
}

// Service holds the inventory business rules. It knows validation and the
// request-scoped logger, but neither net/http (it receives a context, not a
// request) nor pgx (it only talks to the repository). Every failure it
// reports is an *apperr.Error. Reads go through a cache-aside store
// (phase 8).
type Service struct {
	repo repository
	// Two stores: whole lists and single rows, both registered under the
	// catalog name so Invalidate("inventory") drops both.
	lists *cache.Cache[[]Inventory]
	items *cache.Cache[Inventory]
}

// NewService wires the service to its repository and creates the catalog
// caches.
func NewService(repo repository) *Service {
	return &Service{
		repo:  repo,
		lists: cache.New[[]Inventory]("inventory", cache.DefaultTTL()),
		items: cache.New[Inventory]("inventory", cache.DefaultTTL()),
	}
}

// clear drops both stores of the inventory catalog. Both are registered
// under the catalog name, so Invalidate finds them, drops them and counts
// the invalidation once for the dashboard.
func (s *Service) clear() {
	cache.Invalidate("inventory")
}

// List returns the inventory presentations matching f, through the cache.
// The filter is part of the cache key, so each combination has its entry.
func (s *Service) List(ctx context.Context, f ListFilter) ([]Inventory, error) {
	key := fmt.Sprintf("list:%q:%d", f.Like, f.IngredientID)
	if items, ok := s.lists.Get(key); ok {
		return items, nil
	}
	items, err := s.repo.List(ctx, f)
	if err != nil {
		return nil, err
	}
	s.lists.Set(key, items)
	return items, nil
}

// Get returns one inventory presentation by id, through the cache.
func (s *Service) Get(ctx context.Context, id int) (Inventory, error) {
	key := fmt.Sprintf("id:%d", id)
	if item, ok := s.items.Get(key); ok {
		return item, nil
	}
	item, err := s.repo.Get(ctx, id)
	if err != nil {
		return Inventory{}, err
	}
	s.items.Set(key, item)
	return item, nil
}

// Create validates the payload, resolves the default unit when none was sent
// and persists the presentation.
func (s *Service) Create(ctx context.Context, in InventoryInput) (Inventory, error) {
	if msg := validateBasics(in.Price, in.IngredientID, in.PackageQuantity); msg != "" {
		return Inventory{}, apperr.Invalid(msg)
	}

	ingredientUnitID, ingredientType, err := s.ingredientUnit(ctx, in.IngredientID)
	if err != nil {
		return Inventory{}, err
	}
	if in.UnitID == 0 {
		in.UnitID = ingredientUnitID
	} else if err := s.ensureUnitCompatible(ctx, in.UnitID, ingredientType); err != nil {
		return Inventory{}, err
	}

	item, err := s.repo.Create(ctx, in)
	if err != nil {
		return Inventory{}, err
	}

	logger.From(ctx).Info("inventory item created",
		slog.Int("id", item.ID),
		slog.String("name", item.Name),
		slog.Float64("price", item.Price),
		slog.Int("ingredient_id", item.IngredientID),
		slog.Float64("package_quantity", item.PackageQuantity),
		slog.Int("unit_id", item.UnitID),
	)
	metrics.InventoryCreated.Inc()
	s.invalidate()
	return item, nil
}

// Update validates the patch (each field present is checked on its own,
// and at least one field must be sent) and applies it.
func (s *Service) Update(ctx context.Context, id int, patch InventoryPatch) (Inventory, error) {
	if v := patch.Price; v != nil && *v < 0 {
		return Inventory{}, apperr.Invalid("price must be >= 0")
	}
	if v := patch.PackageQuantity; v != nil && *v <= 0 {
		return Inventory{}, apperr.Invalid("packageQuantity must be > 0")
	}
	if v := patch.IngredientID; v != nil && *v <= 0 {
		return Inventory{}, apperr.Invalid("ingredientId must be a positive integer")
	}
	if v := patch.UnitID; v != nil && *v <= 0 {
		return Inventory{}, apperr.Invalid("unitId must be a positive integer")
	}
	if patch.Price == nil && patch.IngredientID == nil &&
		patch.PackageQuantity == nil && patch.UnitID == nil {
		return Inventory{}, apperr.Invalid("no fields to update (send price, ingredientId, packageQuantity and/or unitId)")
	}

	current, err := s.repo.Get(ctx, id)
	if err != nil {
		return Inventory{}, err
	}

	ingredientID := current.IngredientID
	if patch.IngredientID != nil {
		ingredientID = *patch.IngredientID
	}
	_, ingredientType, err := s.ingredientUnit(ctx, ingredientID)
	if err != nil {
		return Inventory{}, err
	}

	unitID := current.UnitID
	if patch.UnitID != nil {
		unitID = *patch.UnitID
	}
	if err := s.ensureUnitCompatible(ctx, unitID, ingredientType); err != nil {
		return Inventory{}, err
	}

	item, err := s.repo.Update(ctx, id, patch)
	if err != nil {
		return Inventory{}, err
	}

	logger.From(ctx).Info("inventory item updated",
		slog.Int("id", item.ID),
		slog.String("name", item.Name),
		slog.Float64("price", item.Price),
		slog.Int("ingredient_id", item.IngredientID),
		slog.Float64("package_quantity", item.PackageQuantity),
		slog.Int("unit_id", item.UnitID),
	)
	s.invalidate()
	return item, nil
}

// Delete removes an inventory presentation.
func (s *Service) Delete(ctx context.Context, id int) error {
	if err := s.repo.Delete(ctx, id); err != nil {
		return err
	}
	s.invalidate()
	logger.From(ctx).Info("inventory item deleted", slog.Int("id", id))
	return nil
}

// invalidate drops the inventory catalog and the two caches a presentation
// can stale: a price, package or unit change can move the ingredient's
// cheapest price per base unit, and that number is what recipes and products
// cache.
func (s *Service) invalidate() {
	s.clear()
	cache.Invalidate("recipe", "product")
}

// ingredientUnit turns a missing ingredient reference into a 400 instead of
// letting the foreign key answer with an opaque internal error.
func (s *Service) ingredientUnit(ctx context.Context, id int) (int, string, error) {
	unitID, unitType, err := s.repo.IngredientUnit(ctx, id)
	if err == nil {
		return unitID, unitType, nil
	}
	if apperr.KindOf(err) == apperr.KindNotFound {
		return 0, "", apperr.Invalid("ingredient not found")
	}
	return 0, "", err
}

// ensureUnitCompatible checks that the unit exists and shares the
// ingredient's unit type, because a package can only contain a compatible
// unit.
func (s *Service) ensureUnitCompatible(ctx context.Context, unitID int, ingredientType string) error {
	unitType, err := s.repo.UnitType(ctx, unitID)
	if apperr.KindOf(err) == apperr.KindNotFound {
		return apperr.Invalid("unit not found")
	}
	if err != nil {
		return err
	}
	if unitType != ingredientType {
		return apperr.Invalid("unit type is not compatible with the ingredient unit")
	}
	return nil
}

// validateBasics returns an error message when the payload is not valid.
func validateBasics(price float64, ingredientID int, packageQuantity float64) string {
	if price < 0 {
		return "price must be >= 0"
	}
	if ingredientID <= 0 {
		return "ingredientId must be a positive integer"
	}
	if packageQuantity <= 0 {
		return "packageQuantity must be > 0"
	}
	return ""
}
