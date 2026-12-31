package product

import (
	"context"
	"fmt"
	"log/slog"
	"regexp"
	"strings"

	"offline-first/internal/platform/apperr"
	"offline-first/internal/platform/cache"
	"offline-first/internal/platform/logger"
	"offline-first/internal/platform/metrics"
)

// digitsOnly matches a barcode value (numeric content, leading zeros allowed).
var digitsOnly = regexp.MustCompile(`^[0-9]+$`)

// Service holds the product business rules. It knows validation, the
// request-scoped logger and the business metrics, but neither net/http (it
// receives a context, not a request) nor pgx (it only talks to the
// repository). Every failure it reports is an *apperr.Error. Reads go
// through a cache-aside store (phase 8).
type Service struct {
	repo *Repository
	// Two stores: whole lists and single rows, both registered under the
	// catalog name so Invalidate("product") drops both.
	lists *cache.Cache[[]Product]
	items *cache.Cache[Product]
}

// NewService wires the service to its repository and creates the catalog
// caches.
func NewService(repo *Repository) *Service {
	return &Service{
		repo:  repo,
		lists: cache.New[[]Product]("product", cache.DefaultTTL()),
		items: cache.New[Product]("product", cache.DefaultTTL()),
	}
}

// clear drops both stores of the product catalog. Both are registered
// under the catalog name, so Invalidate finds them, drops them and counts
// the invalidation once for the dashboard.
func (s *Service) clear() {
	cache.Invalidate("product")
}

// List returns the products matching f. Code is validated here (not in the
// repository) because "barcodes are digits only" is a domain rule, not a SQL
// concern. Validation runs before any query, so an invalid filter fails the
// same whether or not it would have hit the cache.
//
// Only the unfiltered listing goes through the cache. The lookups the
// registry types (?code= ?name= ?like=) build a fresh key per keystroke or
// scan: an entry that is written and never read again, so caching it only
// pollutes the store and drags the hit ratio down. They are point reads on
// indexed columns, cheap enough to always run.
func (s *Service) List(ctx context.Context, f ListFilter) ([]Product, error) {
	if f.Code != "" && !digitsOnly.MatchString(f.Code) {
		return nil, apperr.Invalid("code must contain only digits")
	}
	if f.Code != "" || f.Name != "" || f.Like != "" {
		return s.repo.List(ctx, f)
	}
	// No filter: one stable key holds the whole catalog.
	const key = "list:"
	if products, ok := s.lists.Get(key); ok {
		return products, nil
	}
	products, err := s.repo.List(ctx, f)
	if err != nil {
		return nil, err
	}
	s.lists.Set(key, products)
	return products, nil
}

// Get returns one product by id, through the cache.
func (s *Service) Get(ctx context.Context, id int) (Product, error) {
	key := fmt.Sprintf("id:%d", id)
	if p, ok := s.items.Get(key); ok {
		return p, nil
	}
	p, err := s.repo.Get(ctx, id)
	if err != nil {
		return Product{}, err
	}
	s.items.Set(key, p)
	return p, nil
}

// Create validates the payload, refuses a name another product already uses,
// checks that every item references an existing recipe or ingredient and
// persists the bundle.
func (s *Service) Create(ctx context.Context, in ProductInput) (Product, error) {
	if msg := validateInput(in); msg != "" {
		return Product{}, apperr.Invalid(msg)
	}
	if err := s.validateRefs(ctx, in.Items); err != nil {
		return Product{}, err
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

	logger.From(ctx).Info("product created",
		slog.Int("id", p.ID),
		slog.String("code", p.Code),
		slog.String("name", p.Name),
		slog.Int("items", len(p.Items)),
		slog.Float64("price", p.Price),
	)
	metrics.ProductsCreated.Inc()
	// A product write changes the product catalog and the cached price
	// the repository just rewrote in the same transaction.
	s.clear()
	return p, nil
}

// Update validates the patch (name + items, both required and replaced
// wholesale) and applies it.

const maxImportRows = 1000

// Import validates and upserts a batch of bundle products (all-or-nothing).
func (s *Service) Import(ctx context.Context, items []ImportItem) (ImportResult, error) {
	if len(items) == 0 {
		return ImportResult{}, apperr.Invalid("products must contain at least one row")
	}
	if len(items) > maxImportRows {
		return ImportResult{}, apperr.Invalid(fmt.Sprintf("too many rows: %d (max %d)", len(items), maxImportRows))
	}

	var problems []string
	codes := make([]string, 0, len(items))
	names := make([]string, 0, len(items))
	seenCodes := make(map[string]int, len(items))
	seenNames := make(map[string]int, len(items))
	for i, it := range items {
		row := i + 1
		if msg := validateInput(ProductInput(it)); msg != "" {
			problems = append(problems, fmt.Sprintf("row %d: %s", row, msg))
			continue
		}
		if it.Code != "" {
			if prev, dup := seenCodes[it.Code]; dup {
				problems = append(problems, fmt.Sprintf("row %d: code %s already used by row %d", row, it.Code, prev))
				continue
			}
			seenCodes[it.Code] = row
			codes = append(codes, it.Code)
		}
		ln := strings.ToLower(strings.TrimSpace(it.Name))
		if prev, dup := seenNames[ln]; dup {
			problems = append(problems, fmt.Sprintf("row %d: name %q already used by row %d", row, it.Name, prev))
			continue
		}
		seenNames[ln] = row
		names = append(names, it.Name)
	}
	if len(problems) > 0 {
		return ImportResult{}, apperr.Invalid(strings.Join(problems, "; "))
	}

	// Validate refs (existence + unit rules) for all rows.
	for i, it := range items {
		if err := s.validateRefs(ctx, it.Items); err != nil {
			// wrap row number when it's a validation/conflict style message
			return ImportResult{}, apperr.Invalid(fmt.Sprintf("row %d: %s", i+1, err.Error()))
		}
	}

	existingByCode, err := s.repo.GetByCodes(ctx, codes)
	if err != nil {
		return ImportResult{}, err
	}
	taken, err := s.repo.NamesTaken(ctx, names)
	if err != nil {
		return ImportResult{}, err
	}
	// Names belonging to products matched by code are free to move.
	batchIDs := make(map[int]bool, len(existingByCode))
	for _, p := range existingByCode {
		batchIDs[p.ID] = true
	}

	var conflicts []string
	creates := make([]ProductInput, 0, len(items))
	updates := make([]importUpdate, 0, len(items))
	skipped := 0
	for i, it := range items {
		row := i + 1
		// case-insensitive name conflict check
		conflict := false
		for n, id := range taken {
			if strings.EqualFold(n, it.Name) && !batchIDs[id] {
				conflicts = append(conflicts, fmt.Sprintf("row %d: name already exists", row))
				conflict = true
				break
			}
		}
		if conflict {
			continue
		}

		ex, exists := existingByCode[it.Code]
		if !exists {
			creates = append(creates, ProductInput(it))
			continue
		}
		if sameProduct(ex, it) {
			skipped++
			continue
		}
		updates = append(updates, importUpdate{ID: ex.ID, Name: it.Name, Items: it.Items})
	}
	if len(conflicts) > 0 {
		return ImportResult{}, apperr.Conflict(strings.Join(conflicts, "; "))
	}

	if len(creates) > 0 || len(updates) > 0 {
		if err := s.repo.BulkImport(ctx, creates, updates); err != nil {
			return ImportResult{}, err
		}
		// The import rewrote the catalog: the cached lists and rows are
		// stale exactly the way Create/Update/Delete make them stale. An
		// import whose rows were all skipped wrote nothing, so there is
		// nothing to drop.
		s.clear()
	}

	result := ImportResult{Imported: len(creates), Updated: len(updates), Skipped: skipped}
	logger.From(ctx).Info("products imported", slog.Int("imported", result.Imported), slog.Int("updated", result.Updated), slog.Int("skipped", result.Skipped))
	if result.Imported > 0 {
		metrics.ProductsCreated.Add(float64(result.Imported))
	}
	return result, nil
}

func sameProduct(p Product, it ImportItem) bool {
	if p.Name != it.Name || len(p.Items) != len(it.Items) {
		return false
	}
	for i := range it.Items {
		a, b := p.Items[i], it.Items[i]
		if a.LineType != b.LineType || a.RecipeID != b.RecipeID || a.IngredientID != b.IngredientID || a.UnitID != b.UnitID || a.Quantity != b.Quantity {
			return false
		}
	}
	return true
}
func (s *Service) Update(ctx context.Context, id int, in ProductUpdate) (Product, error) {
	if msg := validateUpdate(in); msg != "" {
		return Product{}, apperr.Invalid(msg)
	}
	if err := s.validateRefs(ctx, in.Items); err != nil {
		return Product{}, err
	}

	taken, err := s.repo.NameTaken(ctx, in.Name, &id)
	if err != nil {
		return Product{}, err
	}
	if taken {
		return Product{}, apperr.Conflict("name already exists")
	}

	p, err := s.repo.Update(ctx, id, in)
	if err != nil {
		return Product{}, err
	}

	logger.From(ctx).Info("product updated",
		slog.Int("id", p.ID),
		slog.String("code", p.Code),
		slog.String("name", p.Name),
		slog.Int("items", len(p.Items)),
		slog.Float64("price", p.Price),
	)
	s.clear()
	return p, nil
}

// Delete removes a product. A product still referenced by a sale is a
// KindConflict.
func (s *Service) Delete(ctx context.Context, id int) error {
	if err := s.repo.Delete(ctx, id); err != nil {
		return err
	}
	s.clear()
	logger.From(ctx).Info("product deleted", slog.Int("id", id))
	return nil
}

// validateRefs checks that every recipe/ingredient id referenced by the items
// exists, turning a missing reference into a 400 instead of letting the
// foreign key answer with an opaque internal error.
func (s *Service) validateRefs(ctx context.Context, items []ProductItemInput) error {
	recipeIDs := make([]int, 0, len(items))
	ingredientIDs := make([]int, 0, len(items))
	unitIDs := make([]int, 0, len(items))
	for _, item := range items {
		if item.LineType == "recipe" && item.RecipeID > 0 {
			recipeIDs = appendUnique(recipeIDs, item.RecipeID)
		}
		if item.LineType == "ingredient" && item.IngredientID > 0 {
			ingredientIDs = appendUnique(ingredientIDs, item.IngredientID)
		}
		if item.UnitID > 0 {
			unitIDs = appendUnique(unitIDs, item.UnitID)
		}
	}

	unitTypes, err := s.repo.UnitTypes(ctx, unitIDs)
	if err != nil {
		return err
	}
	for _, id := range unitIDs {
		if _, ok := unitTypes[id]; !ok {
			return apperr.Invalid("unit not found")
		}
	}

	if len(recipeIDs) > 0 {
		existing, err := s.repo.ExistingRecipeIDs(ctx, recipeIDs)
		if err != nil {
			return err
		}
		for _, id := range recipeIDs {
			if !existing[id] {
				return apperr.Invalid("recipe not found")
			}
		}
	}
	ingUnitTypes, err := s.repo.IngredientUnitTypes(ctx, ingredientIDs)
	if err != nil {
		return err
	}
	if len(ingredientIDs) > 0 {
		existing, err := s.repo.ExistingIngredientIDs(ctx, ingredientIDs)
		if err != nil {
			return err
		}
		for _, id := range ingredientIDs {
			if !existing[id] {
				return apperr.Invalid("ingredient not found")
			}
		}
	}
	for _, item := range items {
		ut := unitTypes[item.UnitID]
		switch item.LineType {
		case "recipe":
			if ut != "UNITS" {
				return apperr.Invalid("recipe line unit must be a count unit (UNITS)")
			}
		case "ingredient":
			it := ingUnitTypes[item.IngredientID]
			if it != "" && ut != it {
				return apperr.Invalid("ingredient line unit must match the ingredient unit type")
			}
		}
	}
	return nil
}

// validateInput returns an error message when the create payload is not valid.
// Code is optional: when empty the database generates it (sequence fallback).
func validateInput(in ProductInput) string {
	if in.Code != "" && !digitsOnly.MatchString(in.Code) {
		return "code must contain only digits"
	}
	if strings.TrimSpace(in.Name) == "" {
		return "name is required"
	}
	return validateItems(in.Items)
}

// validateUpdate returns an error message when the update payload is not
// valid. Code is immutable and therefore not part of the body.
func validateUpdate(in ProductUpdate) string {
	if strings.TrimSpace(in.Name) == "" {
		return "name is required"
	}
	return validateItems(in.Items)
}

// validateItems enforces that each line is well-formed: a known line type,
// the matching id set, a positive quantity and at least one line overall (an
// empty bundle has no price and no meaning).
func validateItems(items []ProductItemInput) string {
	if len(items) == 0 {
		return "a product must contain at least one item"
	}
	for _, item := range items {
		switch item.LineType {
		case "recipe":
			if item.RecipeID <= 0 {
				return "recipe item requires a recipeId"
			}
			if item.IngredientID != 0 {
				return "recipe item must not set ingredientId"
			}
		case "ingredient":
			if item.IngredientID <= 0 {
				return "ingredient item requires an ingredientId"
			}
			if item.RecipeID != 0 {
				return "ingredient item must not set recipeId"
			}
		default:
			return "item lineType must be recipe or ingredient"
		}
		if item.Quantity <= 0 {
			return "item quantity must be > 0"
		}
		if item.UnitID <= 0 {
			return "item unitId is required"
		}
	}
	return ""
}

func appendUnique(ids []int, id int) []int {
	for _, existing := range ids {
		if existing == id {
			return ids
		}
	}
	return append(ids, id)
}
