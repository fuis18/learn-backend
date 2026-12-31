package inventory

import (
	"context"
	"fmt"
	"log/slog"
	"sort"

	"offline-first/internal/platform/apperr"
	"offline-first/internal/platform/cache"
	"offline-first/internal/platform/logger"
	"offline-first/internal/platform/metrics"
)

// repository is the narrow surface the service needs. The concrete
// *Repository implements it; tests can use an in-memory fake.
type repository interface {
	List(ctx context.Context, f ListFilter) ([]Inventory, error)
	Get(ctx context.Context, id int) (Inventory, error)
	SupplierExists(ctx context.Context, id int64) (bool, error)
	Create(ctx context.Context, in InventoryInput) (Inventory, error)
	Update(ctx context.Context, id int, patch InventoryPatch) (Inventory, error)
	Delete(ctx context.Context, id int) error
	UnitType(ctx context.Context, id int) (string, error)
	Unit(ctx context.Context, id int) (UnitRef, error)
	IngredientUnit(ctx context.Context, id int) (int, string, error)
	Ingredient(ctx context.Context, id int) (IngredientRef, UnitRef, error)
	Quote(ctx context.Context, ingredientID int, unitType string, neededBase float64) ([]QuoteCandidate, error)
}

// Service holds the inventory business rules. It knows validation, the
// compatibility rules between an ingredient, its package unit and its
// supplier, and the scoring of the quote, but neither net/http (it receives
// a context, not a request) nor pgx (it only talks to the repository). Every
// failure it reports is an *apperr.Error. Reads go through a cache-aside
// store (phase 8).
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

// List returns the inventory offers matching f, through the cache.
// The filter is part of the cache key, so each combination has its entry.
func (s *Service) List(ctx context.Context, f ListFilter) ([]Inventory, error) {
	key := fmt.Sprintf("list:%q:%d:%d", f.Like, f.SupplierID, f.IngredientID)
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

// Get returns one inventory offer by id, through the cache.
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

// Create validates the payload, resolves the default unit when none was
// sent and persists the offer.
func (s *Service) Create(ctx context.Context, in InventoryInput) (Inventory, error) {
	if msg := validateBasics(in); msg != "" {
		return Inventory{}, apperr.Invalid(msg)
	}
	if err := s.ensureSupplier(ctx, in.SupplierID); err != nil {
		return Inventory{}, err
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
		slog.Int64("supplier_id", item.SupplierID),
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
	if v := patch.SupplierID; v != nil && *v <= 0 {
		return Inventory{}, apperr.Invalid("supplierId must be a positive integer")
	}
	if v := patch.UnitID; v != nil && *v <= 0 {
		return Inventory{}, apperr.Invalid("unitId must be a positive integer")
	}
	if patch.Price == nil && patch.IngredientID == nil &&
		patch.SupplierID == nil && patch.PackageQuantity == nil &&
		patch.UnitID == nil {
		return Inventory{}, apperr.Invalid("no fields to update (send price, ingredientId, supplierId, packageQuantity and/or unitId)")
	}

	if patch.SupplierID != nil {
		if err := s.ensureSupplier(ctx, *patch.SupplierID); err != nil {
			return Inventory{}, err
		}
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
		slog.Int64("supplier_id", item.SupplierID),
		slog.Float64("package_quantity", item.PackageQuantity),
		slog.Int("unit_id", item.UnitID),
	)
	s.invalidate()
	return item, nil
}

// Delete removes an inventory offer.
func (s *Service) Delete(ctx context.Context, id int) error {
	if err := s.repo.Delete(ctx, id); err != nil {
		return err
	}
	s.invalidate()
	logger.From(ctx).Info("inventory item deleted", slog.Int("id", id))
	return nil
}

// Quote answers "who sells me this much of this ingredient and for how
// much": every offer of the ingredient in a compatible unit, evaluated for
// the needed quantity, ordered by score (lowest first) with the winner
// flagged.
func (s *Service) Quote(ctx context.Context, ingredientID int, quantity float64, unitID int) (Quote, error) {
	if ingredientID <= 0 {
		return Quote{}, apperr.Invalid("ingredientId must be a positive integer")
	}
	if quantity <= 0 {
		return Quote{}, apperr.Invalid("quantity must be > 0")
	}

	ref, ingredientUnit, err := s.ingredient(ctx, ingredientID)
	if err != nil {
		return Quote{}, err
	}

	if unitID == 0 {
		unitID = ingredientUnit.ID
	}
	fromUnit, err := s.repo.Unit(ctx, unitID)
	if apperr.KindOf(err) == apperr.KindNotFound {
		return Quote{}, apperr.Invalid("unit not found")
	}
	if err != nil {
		return Quote{}, err
	}
	if fromUnit.UnitType != ingredientUnit.UnitType {
		return Quote{}, apperr.Invalid("unit type is not compatible with the ingredient unit")
	}

	neededBase := quantity * fromUnit.BaseMultiplier
	candidates, err := s.repo.Quote(ctx, ingredientID, ingredientUnit.UnitType, neededBase)
	if err != nil {
		return Quote{}, err
	}

	// The amounts arrive in the base unit; the quote speaks the
	// ingredient's own unit so it can be read next to the stock column.
	candidates = rankCandidates(candidates, ingredientUnit.BaseMultiplier)

	return Quote{
		IngredientID:   ingredientID,
		IngredientName: ref.Name,
		Needed:         neededBase / ingredientUnit.BaseMultiplier,
		Unit:           ingredientUnit.Abbreviation,
		Candidates:     candidates,
	}, nil
}

// rankCandidates rescales the quote amounts from the base unit to the
// ingredient's own unit, orders the candidates by score (the lowest total
// price penalized by the leftover value first, then the smaller amount,
// then the cheaper total, then the lower id so the order is deterministic)
// and flags the winner. The buyer sees the best offer first and can still
// compare the rest.
func rankCandidates(candidates []QuoteCandidate, scale float64) []QuoteCandidate {
	for i := range candidates {
		candidates[i].Amount /= scale
		candidates[i].Leftover /= scale
	}
	sort.SliceStable(candidates, func(i, j int) bool {
		if candidates[i].Score != candidates[j].Score {
			return candidates[i].Score < candidates[j].Score
		}
		if candidates[i].Amount != candidates[j].Amount {
			return candidates[i].Amount < candidates[j].Amount
		}
		if candidates[i].Total != candidates[j].Total {
			return candidates[i].Total < candidates[j].Total
		}
		return candidates[i].ID < candidates[j].ID
	})
	if len(candidates) > 0 {
		candidates[0].Best = true
	}
	return candidates
}

// invalidate drops the inventory catalog and the two caches an offer can
// stale: a price, package or supplier change can move the ingredient's
// cheapest price per base unit, and that number is what recipes and products
// cache.
func (s *Service) invalidate() {
	s.clear()
	cache.Invalidate("recipe", "product")
}

// ingredient turns a missing ingredient reference into a 400 instead of
// letting the foreign key answer with an opaque internal error.
func (s *Service) ingredient(ctx context.Context, id int) (IngredientRef, UnitRef, error) {
	ref, unit, err := s.repo.Ingredient(ctx, id)
	if apperr.KindOf(err) == apperr.KindNotFound {
		return IngredientRef{}, UnitRef{}, apperr.Invalid("ingredient not found")
	}
	if err != nil {
		return IngredientRef{}, UnitRef{}, err
	}
	return ref, unit, nil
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

// ensureSupplier checks the supplier exists, turning an unknown id into a
// 400 instead of an opaque foreign key error.
func (s *Service) ensureSupplier(ctx context.Context, id int64) error {
	exists, err := s.repo.SupplierExists(ctx, id)
	if err != nil {
		return err
	}
	if !exists {
		return apperr.Invalid("supplier not found")
	}
	return nil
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
func validateBasics(in InventoryInput) string {
	if in.Price < 0 {
		return "price must be >= 0"
	}
	if in.IngredientID <= 0 {
		return "ingredientId must be a positive integer"
	}
	if in.SupplierID <= 0 {
		return "supplierId must be a positive integer"
	}
	if in.PackageQuantity <= 0 {
		return "packageQuantity must be > 0"
	}
	return ""
}
