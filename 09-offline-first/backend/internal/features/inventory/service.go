package inventory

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

// Service holds the inventory business rules. It knows validation and the
// request-scoped logger, but neither net/http (it receives a context, not a
// request) nor pgx (it only talks to the repository). Every failure it
// reports is an *apperr.Error. Reads go through a cache-aside store
// (phase 8).
type Service struct {
	repo *Repository
	// Two stores: whole lists and single rows, both registered under the
	// catalog name so Invalidate("inventory") drops both.
	lists *cache.Cache[[]Inventory]
	items *cache.Cache[Inventory]
}

// NewService wires the service to its repository and creates the catalog
// caches.
func NewService(repo *Repository) *Service {
	return &Service{
		repo:  repo,
		lists: cache.New[[]Inventory]("inventory", cache.DefaultTTL()),
		items: cache.New[Inventory]("inventory", cache.DefaultTTL()),
	}
}

// clear drops both stores of the inventory catalog.
func (s *Service) clear() {
	s.lists.Clear()
	s.items.Clear()
}

// List returns the inventory presentations matching f, through the cache.
// The filter is part of the cache key, so each combination has its entry.
func (s *Service) List(ctx context.Context, f ListFilter) ([]Inventory, error) {
	key := fmt.Sprintf("list:%q", f.Like)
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
	in.Name = strings.TrimSpace(in.Name)
	if msg := validateBasics(in.Name, in.Price, in.Stock, in.IngredientID, in.PackageQuantity); msg != "" {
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

	taken, err := s.repo.NameTaken(ctx, in.Name, nil)
	if err != nil {
		return Inventory{}, err
	}
	if taken {
		return Inventory{}, apperr.Conflict("name already exists")
	}

	if err := s.ensureSupplier(ctx, in.SupplierID); err != nil {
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
		slog.Int("stock", item.Stock),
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
	if v := patch.Name; v != nil {
		trimmed := strings.TrimSpace(*v)
		if trimmed == "" {
			return Inventory{}, apperr.Invalid("name is required")
		}
		patch.Name = &trimmed
		taken, err := s.repo.NameTaken(ctx, trimmed, &id)
		if err != nil {
			return Inventory{}, err
		}
		if taken {
			return Inventory{}, apperr.Conflict("name already exists")
		}
	}
	if v := patch.Price; v != nil && *v < 0 {
		return Inventory{}, apperr.Invalid("price must be >= 0")
	}
	if v := patch.Stock; v != nil && *v < 0 {
		return Inventory{}, apperr.Invalid("stock must be >= 0")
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
	if v := patch.SupplierID; v != nil && *v < 0 {
		return Inventory{}, apperr.Invalid("supplierId must be a non-negative integer (0 clears the link)")
	}
	if patch.Name == nil && patch.Price == nil && patch.Stock == nil &&
		patch.IngredientID == nil && patch.PackageQuantity == nil && patch.UnitID == nil &&
		patch.SupplierID == nil {
		return Inventory{}, apperr.Invalid("no fields to update (send name, price, stock, ingredientId, packageQuantity, unitId and/or supplierId)")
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

	if err := s.ensureSupplier(ctx, patch.SupplierID); err != nil {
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
		slog.Int("stock", item.Stock),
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

// invalidate drops the catalogs an inventory write makes stale: the
// inventory itself; ingredients, whose price view is built from inventory
// prices; recipes, recalculated by the repository in the same transaction
// and read through that same view; and products, whose price reads
// inventory prices and the recalculated recipes.total_price.
func (s *Service) invalidate() {
	s.clear()
	cache.Invalidate("ingredient", "recipe", "product")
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

// ensureSupplier checks the linked supplier exists (nil/0 = no link, always
// valid), turning an unknown id into a 400 instead of an opaque FK error.
func (s *Service) ensureSupplier(ctx context.Context, id *int64) error {
	if id == nil || *id == 0 {
		return nil
	}
	exists, err := s.repo.SupplierExists(ctx, *id)
	if err != nil {
		return err
	}
	if !exists {
		return apperr.Invalid("supplier not found")
	}
	return nil
}

// validateBasics returns an error message when the payload is not valid.
func validateBasics(name string, price float64, stock, ingredientID int, packageQuantity float64) string {
	if name == "" {
		return "name is required"
	}
	if price < 0 {
		return "price must be >= 0"
	}
	if stock < 0 {
		return "stock must be >= 0"
	}
	if ingredientID <= 0 {
		return "ingredientId must be a positive integer"
	}
	if packageQuantity <= 0 {
		return "packageQuantity must be > 0"
	}
	return ""
}
