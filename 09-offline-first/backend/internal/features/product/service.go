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

// clear drops both stores of the product catalog.
func (s *Service) clear() {
        s.lists.Clear()
        s.items.Clear()
}

// List returns the products matching f. Code is validated here (not in the
// repository) because "barcodes are digits only" is a domain rule, not a SQL
// concern. Validation runs before the cache lookup, so an invalid filter
// fails the same whether or not the entry would have hit. The filter is
// part of the cache key, so each combination has its entry.
func (s *Service) List(ctx context.Context, f ListFilter) ([]Product, error) {
        if f.Code != "" && !digitsOnly.MatchString(f.Code) {
                return nil, apperr.Invalid("code must contain only digits")
        }
        key := fmt.Sprintf("list:%q|%q|%q", f.Code, f.Name, f.Like)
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
        for _, item := range items {
                if item.LineType == "recipe" && item.RecipeID > 0 {
                        recipeIDs = appendUnique(recipeIDs, item.RecipeID)
                }
                if item.LineType == "ingredient" && item.IngredientID > 0 {
                        ingredientIDs = appendUnique(ingredientIDs, item.IngredientID)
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
