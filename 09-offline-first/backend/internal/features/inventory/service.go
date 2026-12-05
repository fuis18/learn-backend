package inventory

import (
	"context"
	"fmt"
	"log/slog"
	"sort"
	"strings"

	"offline-first/internal/platform/apperr"
	"offline-first/internal/platform/cache"
	"offline-first/internal/platform/logger"
	"offline-first/internal/platform/metrics"
)

// Service holds the inventory business rules. It knows validation, the
// unit conversion of the stock additions and the scoring of the supplier
// quote, but neither net/http (it receives a context, not a request) nor
// pgx (it only talks to the repository). Every failure it reports is an
// *apperr.Error. Reads go through a cache-aside store (phase 8).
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

// List returns the stock rows matching f, through the cache. The filter is
// part of the cache key, so each combination has its entry.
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

// Get returns one inventory item by id, through the cache.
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

// Create validates the payload, converts the opening quantity to the
// ingredient's unit and persists the stock row.
func (s *Service) Create(ctx context.Context, in InventoryInput) (Inventory, error) {
	in.Name = strings.TrimSpace(in.Name)
	if msg := validateBasics(in); msg != "" {
		return Inventory{}, apperr.Invalid(msg)
	}

	_, ingredientUnit, err := s.ingredient(ctx, in.IngredientID)
	if err != nil {
		return Inventory{}, err
	}
	if in.UnitID == 0 {
		in.UnitID = ingredientUnit.ID
	}
	converted, err := s.convert(ctx, in.Quantity, in.UnitID, ingredientUnit)
	if err != nil {
		return Inventory{}, err
	}

	taken, err := s.repo.NameTaken(ctx, in.Name, nil)
	if err != nil {
		return Inventory{}, err
	}
	if taken {
		return Inventory{}, apperr.Conflict("name already exists")
	}

	item, err := s.repo.Create(ctx, InventoryInput{
		Name:         in.Name,
		IngredientID: in.IngredientID,
		Quantity:     converted,
	})
	if err != nil {
		return Inventory{}, err
	}

	logger.From(ctx).Info("inventory item created",
		slog.Int("id", item.ID),
		slog.String("name", item.Name),
		slog.Int("ingredient_id", item.IngredientID),
		slog.Float64("quantity", item.Quantity),
	)
	metrics.InventoryCreated.Inc()
	s.invalidate()
	return item, nil
}

// Update validates the patch (each field present is checked on its own,
// and at least one field must be sent) and applies it. Quantity arrives in
// the ingredient's own unit (a manual correction of the accumulated
// stock).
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
	if v := patch.Quantity; v != nil && *v < 0 {
		return Inventory{}, apperr.Invalid("quantity must be >= 0")
	}
	if v := patch.IngredientID; v != nil && *v <= 0 {
		return Inventory{}, apperr.Invalid("ingredientId must be a positive integer")
	}
	if patch.Name == nil && patch.IngredientID == nil && patch.Quantity == nil {
		return Inventory{}, apperr.Invalid("no fields to update (send name, ingredientId and/or quantity)")
	}

	// Changing the ingredient is allowed only when the new one measures in
	// the same unit type: the accumulated quantity is stored in the
	// ingredient's unit, so a type change would silently reinterpret it.
	current, err := s.repo.Get(ctx, id)
	if err != nil {
		return Inventory{}, err
	}
	ingredientID := current.IngredientID
	if patch.IngredientID != nil {
		ingredientID = *patch.IngredientID
	}
	_, newUnit, err := s.ingredient(ctx, ingredientID)
	if err != nil {
		return Inventory{}, err
	}
	if newUnit.UnitType != current.Unit.UnitType {
		return Inventory{}, apperr.Invalid("ingredient unit type is not compatible with the stored quantity")
	}

	item, err := s.repo.Update(ctx, id, patch)
	if err != nil {
		return Inventory{}, err
	}

	logger.From(ctx).Info("inventory item updated",
		slog.Int("id", item.ID),
		slog.String("name", item.Name),
		slog.Int("ingredient_id", item.IngredientID),
		slog.Float64("quantity", item.Quantity),
	)
	s.invalidate()
	return item, nil
}

// AddStock adds stock to an inventory row: the quantity arrives in UnitID
// (any unit compatible with the ingredient's type, its own unit when the
// field is absent) and is converted to the ingredient's unit before being
// summed, so additions in other units or in the same one always accumulate
// on the same number.
func (s *Service) AddStock(ctx context.Context, id int, in StockInput) (Inventory, error) {
	if in.Quantity <= 0 {
		return Inventory{}, apperr.Invalid("quantity must be > 0")
	}

	item, err := s.repo.Get(ctx, id)
	if err != nil {
		return Inventory{}, err
	}
	if in.UnitID == 0 {
		in.UnitID = item.Unit.ID
	}
	amount, err := s.convert(ctx, in.Quantity, in.UnitID, item.Unit)
	if err != nil {
		return Inventory{}, err
	}

	updated, err := s.repo.AddStock(ctx, id, amount)
	if err != nil {
		return Inventory{}, err
	}

	logger.From(ctx).Info("inventory stock added",
		slog.Int("id", id),
		slog.Int("ingredient_id", updated.IngredientID),
		slog.Float64("added", amount),
		slog.Float64("quantity", updated.Quantity),
	)
	s.invalidate()
	return updated, nil
}

// Delete removes a stock row.
func (s *Service) Delete(ctx context.Context, id int) error {
	if err := s.repo.Delete(ctx, id); err != nil {
		return err
	}
	s.invalidate()
	logger.From(ctx).Info("inventory item deleted", slog.Int("id", id))
	return nil
}

// Quote answers "who sells me this much of this ingredient and for how
// much": every presentation of the ingredient in a compatible unit,
// evaluated for the needed quantity, ordered by score (lowest first) with
// the winner flagged.
func (s *Service) Quote(ctx context.Context, ingredientID int, quantity float64, unitID int) (Quote, error) {
	if ingredientID <= 0 {
		return Quote{}, apperr.Invalid("ingredientId must be a positive integer")
	}
	if quantity <= 0 {
		return Quote{}, apperr.Invalid("quantity must be > 0")
	}

	ref, ingredientUnit, err := s.ingredient(ctx, ingredientID)
	if err != nil {
		if apperr.KindOf(err) == apperr.KindNotFound {
			return Quote{}, apperr.Invalid("ingredient not found")
		}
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

// convert turns a quantity measured in fromUnit into the ingredient's unit
// through the shared base unit of their unit type.
func (s *Service) convert(ctx context.Context, quantity float64, fromUnit int, ingredientUnit UnitRef) (float64, error) {
	from, err := s.repo.Unit(ctx, fromUnit)
	if apperr.KindOf(err) == apperr.KindNotFound {
		return 0, apperr.Invalid("unit not found")
	}
	if err != nil {
		return 0, err
	}
	if from.UnitType != ingredientUnit.UnitType {
		return 0, apperr.Invalid("unit type is not compatible with the ingredient unit")
	}
	return quantity * from.BaseMultiplier / ingredientUnit.BaseMultiplier, nil
}

// invalidate drops the inventory catalog: stock changes nothing else (no
// price, no recipe cost).
func (s *Service) invalidate() {
	s.clear()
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

// validateBasics returns an error message when the payload is not valid.
func validateBasics(in InventoryInput) string {
	if in.Name == "" {
		return "name is required"
	}
	if in.IngredientID <= 0 {
		return "ingredientId must be a positive integer"
	}
	if in.Quantity < 0 {
		return "quantity must be >= 0"
	}
	return ""
}
