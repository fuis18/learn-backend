package inventory

import (
	"context"
	"log/slog"
	"strings"

	"offline-first/internal/platform/apperr"
	"offline-first/internal/platform/logger"
	"offline-first/internal/platform/metrics"
)

// Service holds the inventory business rules. It knows validation and the
// request-scoped logger, but neither net/http (it receives a context, not a
// request) nor pgx (it only talks to the repository). Every failure it
// reports is an *apperr.Error.
type Service struct {
	repo *Repository
}

// NewService wires the service to its repository.
func NewService(repo *Repository) *Service {
	return &Service{repo: repo}
}

// List returns the inventory presentations matching f.
func (s *Service) List(ctx context.Context, f ListFilter) ([]Inventory, error) {
	return s.repo.List(ctx, f)
}

// Get returns one inventory presentation by id.
func (s *Service) Get(ctx context.Context, id int) (Inventory, error) {
	return s.repo.Get(ctx, id)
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
	if patch.Name == nil && patch.Price == nil && patch.Stock == nil &&
		patch.IngredientID == nil && patch.PackageQuantity == nil && patch.UnitID == nil {
		return Inventory{}, apperr.Invalid("no fields to update (send name, price, stock, ingredientId, packageQuantity and/or unitId)")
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
		slog.Int("stock", item.Stock),
		slog.Int("ingredient_id", item.IngredientID),
		slog.Float64("package_quantity", item.PackageQuantity),
		slog.Int("unit_id", item.UnitID),
	)
	return item, nil
}

// Delete removes an inventory presentation.
func (s *Service) Delete(ctx context.Context, id int) error {
	if err := s.repo.Delete(ctx, id); err != nil {
		return err
	}
	logger.From(ctx).Info("inventory item deleted", slog.Int("id", id))
	return nil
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
