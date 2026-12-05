package presentation

import (
        "context"
        "fmt"
        "log/slog"

        "offline-first/internal/platform/apperr"
        "offline-first/internal/platform/cache"
        "offline-first/internal/platform/logger"
        "offline-first/internal/platform/metrics"
)

// Service holds the presentation business rules. It knows validation and
// the request-scoped logger, but neither net/http (it receives a context,
// not a request) nor pgx (it only talks to the repository). Every failure
// it reports is an *apperr.Error. Reads go through a cache-aside store.
type Service struct {
        repo *Repository
        // Two stores: whole lists and single rows, both registered under the
        // catalog name so Invalidate("presentation") drops both.
        lists *cache.Cache[[]Presentation]
        items *cache.Cache[Presentation]
}

// NewService wires the service to its repository and creates the catalog
// caches.
func NewService(repo *Repository) *Service {
        return &Service{
                repo:  repo,
                lists: cache.New[[]Presentation]("presentation", cache.DefaultTTL()),
                items: cache.New[Presentation]("presentation", cache.DefaultTTL()),
        }
}

// clear drops both stores of the presentation catalog.
func (s *Service) clear() {
        s.lists.Clear()
        s.items.Clear()
}

// List returns the presentations matching f, through the cache. The
// filter is part of the cache key, so each combination has its entry.
func (s *Service) List(ctx context.Context, f ListFilter) ([]Presentation, error) {
        key := fmt.Sprintf("list:%d|%q", f.IngredientID, f.Like)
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

// Get returns one presentation by id, through the cache.
func (s *Service) Get(ctx context.Context, id int) (Presentation, error) {
        key := fmt.Sprintf("id:%d", id)
        if item, ok := s.items.Get(key); ok {
                return item, nil
        }
        item, err := s.repo.Get(ctx, id)
        if err != nil {
                return Presentation{}, err
        }
        s.items.Set(key, item)
        return item, nil
}

// Create validates the payload, resolves the default unit when none was
// sent and persists the presentation.
func (s *Service) Create(ctx context.Context, in PresentationInput) (Presentation, error) {
        if msg := validateBasics(in); msg != "" {
                return Presentation{}, apperr.Invalid(msg)
        }

        ingredientUnitID, ingredientType, err := s.ingredientUnit(ctx, in.IngredientID)
        if err != nil {
                return Presentation{}, err
        }
        if in.UnitID == 0 {
                in.UnitID = ingredientUnitID
        } else if err := s.ensureUnitCompatible(ctx, in.UnitID, ingredientType); err != nil {
                return Presentation{}, err
        }

        if err := s.ensureSupplier(ctx, in.SupplierID); err != nil {
                return Presentation{}, err
        }

        item, err := s.repo.Create(ctx, in)
        if err != nil {
                return Presentation{}, err
        }

        logger.From(ctx).Info("presentation created",
                slog.Int("id", item.ID),
                slog.Int64("supplier_id", item.SupplierID),
                slog.Int("ingredient_id", item.IngredientID),
                slog.Float64("package_quantity", item.PackageQuantity),
                slog.Float64("price", item.Price),
        )
        metrics.PresentationsCreated.Inc()
        s.invalidate()
        return item, nil
}

// Update validates the patch (each field present is checked on its own,
// and at least one field must be sent) and applies it.
func (s *Service) Update(ctx context.Context, id int, patch PresentationPatch) (Presentation, error) {
        if v := patch.SupplierID; v != nil && *v <= 0 {
                return Presentation{}, apperr.Invalid("supplierId must be a positive integer")
        }
        if v := patch.IngredientID; v != nil && *v <= 0 {
                return Presentation{}, apperr.Invalid("ingredientId must be a positive integer")
        }
        if v := patch.PackageQuantity; v != nil && *v <= 0 {
                return Presentation{}, apperr.Invalid("packageQuantity must be > 0")
        }
        if v := patch.UnitID; v != nil && *v <= 0 {
                return Presentation{}, apperr.Invalid("unitId must be a positive integer")
        }
        if v := patch.Price; v != nil && *v < 0 {
                return Presentation{}, apperr.Invalid("price must be >= 0")
        }
        if patch.SupplierID == nil && patch.IngredientID == nil &&
                patch.PackageQuantity == nil && patch.UnitID == nil && patch.Price == nil {
                return Presentation{}, apperr.Invalid("no fields to update (send supplierId, ingredientId, packageQuantity, unitId and/or price)")
        }

        current, err := s.repo.Get(ctx, id)
        if err != nil {
                return Presentation{}, err
        }

        ingredientID := current.IngredientID
        if patch.IngredientID != nil {
                ingredientID = *patch.IngredientID
        }
        _, ingredientType, err := s.ingredientUnit(ctx, ingredientID)
        if err != nil {
                return Presentation{}, err
        }

        unitID := current.UnitID
        if patch.UnitID != nil {
                unitID = *patch.UnitID
        }
        if err := s.ensureUnitCompatible(ctx, unitID, ingredientType); err != nil {
                return Presentation{}, err
        }

        supplierID := current.SupplierID
        if patch.SupplierID != nil {
                supplierID = *patch.SupplierID
        }
        if err := s.ensureSupplier(ctx, supplierID); err != nil {
                return Presentation{}, err
        }

        item, err := s.repo.Update(ctx, id, patch)
        if err != nil {
                return Presentation{}, err
        }

        logger.From(ctx).Info("presentation updated",
                slog.Int("id", item.ID),
                slog.Int64("supplier_id", item.SupplierID),
                slog.Int("ingredient_id", item.IngredientID),
                slog.Float64("package_quantity", item.PackageQuantity),
                slog.Float64("price", item.Price),
        )
        s.invalidate()
        return item, nil
}

// Delete removes a presentation.
func (s *Service) Delete(ctx context.Context, id int) error {
        if err := s.repo.Delete(ctx, id); err != nil {
                return err
        }
        s.invalidate()
        logger.From(ctx).Info("presentation deleted", slog.Int("id", id))
        return nil
}

func (s *Service) invalidate() {
        s.clear()
        // A presentation write recalculated the recipes in the same
        // transaction; products read those totals and the same presentation
        // choice for their ingredient lines.
        cache.Invalidate("recipe", "product")
}

// ingredientUnit turns a missing ingredient reference into a 400 instead of
// letting the foreign key answer with an opaque internal error.
func (s *Service) ingredientUnit(ctx context.Context, id int) (int, string, error) {
        unitID, unitType, err := s.repo.IngredientUnit(ctx, id)
        if apperr.KindOf(err) == apperr.KindNotFound {
                return 0, "", apperr.Invalid("ingredient not found")
        }
        if err != nil {
                return 0, "", err
        }
        return unitID, unitType, nil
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

// ensureSupplier checks the supplier exists, turning an unknown id into a
// 400 instead of an opaque FK error.
func (s *Service) ensureSupplier(ctx context.Context, id int64) error {
        if id <= 0 {
                return apperr.Invalid("supplierId must be a positive integer")
        }
        exists, err := s.repo.SupplierExists(ctx, id)
        if err != nil {
                return err
        }
        if !exists {
                return apperr.Invalid("supplier not found")
        }
        return nil
}

// validateBasics returns an error message when the payload is not valid.
func validateBasics(in PresentationInput) string {
        if in.SupplierID <= 0 {
                return "supplierId must be a positive integer"
        }
        if in.IngredientID <= 0 {
                return "ingredientId must be a positive integer"
        }
        if in.PackageQuantity <= 0 {
                return "packageQuantity must be > 0"
        }
        if in.Price < 0 {
                return "price must be >= 0"
        }
        return ""
}
