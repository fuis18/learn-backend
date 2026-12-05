package recipe

import (
        "context"
        "fmt"
        "log/slog"
        "math"
        "strings"
        "unicode/utf8"

        "offline-first/internal/platform/apperr"
        "offline-first/internal/platform/cache"
        "offline-first/internal/platform/logger"
        "offline-first/internal/platform/metrics"
)

// repository is the narrow surface the service needs. The concrete
// *Repository implements it; tests can use an in-memory fake.
type repository interface {
        List(ctx context.Context, f ListFilter) ([]Recipe, error)
        Get(ctx context.Context, id int) (Recipe, error)
        NameTaken(ctx context.Context, name string, excludeID *int) (bool, error)
        SubRecipeEdges(ctx context.Context) (map[int][]int, error)
        ExistingRecipeIDs(ctx context.Context, ids []int) (map[int]bool, error)
        IngredientUnitTypes(ctx context.Context, ids []int) (map[int]string, error)
        UnitTypes(ctx context.Context, ids []int) (map[int]string, error)
        Create(ctx context.Context, in RecipeInput) (Recipe, error)
        Update(ctx context.Context, id int, in RecipeInput) (Recipe, error)
        Delete(ctx context.Context, id int) error
}

// Service owns the recipe rules: normalization, reference validation,
// subrecipe cycle detection and the derived prices. Reads go through a
// cache-aside store (phase 8).
type Service struct {
        repo repository
        // Two stores: whole lists and single rows, both registered under the
        // catalog name so Invalidate("recipe") drops both.
        lists *cache.Cache[[]Recipe]
        items *cache.Cache[Recipe]
}

// NewService wires the service to its repository and creates the catalog
// caches.
func NewService(repo repository) *Service {
        return &Service{
                repo:  repo,
                lists: cache.New[[]Recipe]("recipe", cache.DefaultTTL()),
                items: cache.New[Recipe]("recipe", cache.DefaultTTL()),
        }
}

// clear drops both stores of the recipe catalog.
func (s *Service) clear() {
        s.lists.Clear()
        s.items.Clear()
}

// List returns the recipes matching f with their derived prices, through
// the cache. The decorated value is what gets cached, so a hit returns the
// ready-to-serve recipe. The filter is part of the cache key.
func (s *Service) List(ctx context.Context, f ListFilter) ([]Recipe, error) {
        key := fmt.Sprintf("list:%q", f.Like)
        if recipes, ok := s.lists.Get(key); ok {
                return recipes, nil
        }
        recipes, err := s.repo.List(ctx, f)
        if err != nil {
                return nil, err
        }
        for i := range recipes {
                decorate(&recipes[i])
        }
        s.lists.Set(key, recipes)
        return recipes, nil
}

// Get returns one recipe with its derived prices, through the cache.
func (s *Service) Get(ctx context.Context, id int) (Recipe, error) {
        key := fmt.Sprintf("id:%d", id)
        if recipe, ok := s.items.Get(key); ok {
                return recipe, nil
        }
        recipe, err := s.repo.Get(ctx, id)
        if err != nil {
                return Recipe{}, err
        }
        decorate(&recipe)
        s.items.Set(key, recipe)
        return recipe, nil
}

// Create validates the payload and persists the recipe with its children.
func (s *Service) Create(ctx context.Context, in RecipeInput) (Recipe, error) {
        in = normalizeInput(in)
        if msg := validateBasics(in); msg != "" {
                return Recipe{}, apperr.Invalid(msg)
        }
        if err := s.validateRefs(ctx, 0, in); err != nil {
                return Recipe{}, err
        }

        taken, err := s.repo.NameTaken(ctx, in.Name, nil)
        if err != nil {
                return Recipe{}, err
        }
        if taken {
                return Recipe{}, apperr.Conflict("name already exists")
        }

        recipe, err := s.repo.Create(ctx, in)
        if err != nil {
                return Recipe{}, err
        }
        decorate(&recipe)

        logger.From(ctx).Info("recipe created",
                slog.Int("id", recipe.ID),
                slog.String("name", recipe.Name),
                slog.Int("ingredients", len(recipe.Ingredients)),
                slog.Int("steps", len(recipe.Steps)),
        )
        metrics.RecipesCreated.Inc()
        // A new recipe is referenced by no product yet and changes no other
        // cost, so only recipes go stale.
        s.clear()
        return recipe, nil
}

// Update validates the payload, rejects a subrecipe cycle and replaces the
// recipe wholesale.
func (s *Service) Update(ctx context.Context, id int, in RecipeInput) (Recipe, error) {
        in = normalizeInput(in)
        if msg := validateBasics(in); msg != "" {
                return Recipe{}, apperr.Invalid(msg)
        }

        existing, err := s.repo.ExistingRecipeIDs(ctx, []int{id})
        if err != nil {
                return Recipe{}, err
        }
        if !existing[id] {
                return Recipe{}, apperr.NotFound("recipe not found")
        }

        if err := s.validateRefs(ctx, id, in); err != nil {
                return Recipe{}, err
        }
        if err := s.checkCycle(ctx, id, in.Steps); err != nil {
                return Recipe{}, err
        }

        taken, err := s.repo.NameTaken(ctx, in.Name, &id)
        if err != nil {
                return Recipe{}, err
        }
        if taken {
                return Recipe{}, apperr.Conflict("name already exists")
        }

        recipe, err := s.repo.Update(ctx, id, in)
        if err != nil {
                return Recipe{}, err
        }
        decorate(&recipe)

        logger.From(ctx).Info("recipe updated",
                slog.Int("id", recipe.ID),
                slog.String("name", recipe.Name),
                slog.Int("ingredients", len(recipe.Ingredients)),
                slog.Int("steps", len(recipe.Steps)),
        )
        s.invalidate()
        return recipe, nil
}

// Delete removes a recipe. The repository recalculates the ancestors that
// used it as a subrecipe, so products are invalidated too.
func (s *Service) Delete(ctx context.Context, id int) error {
        if err := s.repo.Delete(ctx, id); err != nil {
                return err
        }
        s.invalidate()
        logger.From(ctx).Info("recipe deleted", slog.Int("id", id))
        return nil
}

// invalidate drops the catalogs a recipe change makes stale: recipes (the
// repository recalculates the costs of the affected recipes and their
// ancestors in the same transaction) and products, whose price reads
// recipes.total_price.
func (s *Service) invalidate() {
        s.clear()
        cache.Invalidate("product")
}

// normalizeInput trims every text field, deduplicates tags and clears the
// field that does not belong to the step type (an instruction cannot carry a
// subrecipe id and a subrecipe step cannot carry text).
func normalizeInput(in RecipeInput) RecipeInput {
        in.Name = strings.TrimSpace(in.Name)
        in.Description = strings.TrimSpace(in.Description)
        in.Level = strings.TrimSpace(in.Level)
        in.Tags = normalizeTags(in.Tags)
        if in.Tags == nil {
                in.Tags = []string{}
        }

        for i := range in.Ingredients {
                in.Ingredients[i].Notes = strings.TrimSpace(in.Ingredients[i].Notes)
        }

        for i := range in.Steps {
                step := &in.Steps[i]
                step.Type = strings.ToLower(strings.TrimSpace(step.Type))
                step.Instruction = strings.TrimSpace(step.Instruction)
                step.Notes = strings.TrimSpace(step.Notes)
                if step.Type == "instruction" {
                        step.SubRecipeID = 0
                } else {
                        step.Instruction = ""
                }
        }
        return in
}

func normalizeTags(tags []string) []string {
        out := make([]string, 0, len(tags))
        seen := make(map[string]bool, len(tags))
        for _, tag := range tags {
                tag = strings.TrimSpace(tag)
                if tag == "" || seen[tag] {
                        continue
                }
                seen[tag] = true
                out = append(out, tag)
        }
        return out
}

// validateBasics checks everything that does not need the database.
func validateBasics(in RecipeInput) string {
        nameLen := utf8.RuneCountInString(in.Name)
        if nameLen < 3 || nameLen > 80 {
                return "name must be between 3 and 80 characters"
        }
        if in.Description == "" {
                return "description is required"
        }
        if in.ServingSize <= 0 {
                return "servingSize must be > 0"
        }
        switch in.Level {
        case "Easy", "Medium", "Hard":
        default:
                return "level must be Easy, Medium or Hard"
        }

        for _, ing := range in.Ingredients {
                if ing.IngredientID <= 0 {
                        return "ingredient ingredientId must be a positive integer"
                }
                if ing.UnitID <= 0 {
                        return "ingredient unitId must be a positive integer"
                }
                if ing.Quantity <= 0 {
                        return "ingredient quantity must be > 0"
                }
        }

        for _, step := range in.Steps {
                if step.DurationMin < 0 {
                        return "step durationMin must be >= 0"
                }
                switch step.Type {
                case "instruction":
                        if step.Instruction == "" {
                                return "instruction step requires an instruction"
                        }
                case "subrecipe":
                        if step.SubRecipeID <= 0 {
                                return "subrecipe step requires a subRecipeId"
                        }
                default:
                        return "step type must be instruction or subrecipe"
                }
        }
        return ""
}

// validateRefs checks that ingredients, units and subrecipes exist and that
// each ingredient unit can convert to its ingredient's unit.
func (s *Service) validateRefs(ctx context.Context, recipeID int, in RecipeInput) error {
        ingredientIDs := make([]int, 0, len(in.Ingredients))
        unitIDs := make([]int, 0, len(in.Ingredients))
        for _, ing := range in.Ingredients {
                ingredientIDs = appendUnique(ingredientIDs, ing.IngredientID)
                unitIDs = appendUnique(unitIDs, ing.UnitID)
        }

        ingredientTypes, err := s.repo.IngredientUnitTypes(ctx, ingredientIDs)
        if err != nil {
                return err
        }
        unitTypes, err := s.repo.UnitTypes(ctx, unitIDs)
        if err != nil {
                return err
        }

        for _, ing := range in.Ingredients {
                ingredientType, ok := ingredientTypes[ing.IngredientID]
                if !ok {
                        return apperr.Invalid(fmt.Sprintf("ingredient %d not found", ing.IngredientID))
                }
                unitType, ok := unitTypes[ing.UnitID]
                if !ok {
                        return apperr.Invalid(fmt.Sprintf("unit %d not found", ing.UnitID))
                }
                if ingredientType != unitType {
                        return apperr.Invalid(fmt.Sprintf(
                                "unit %d (%s) is not compatible with ingredient %d (%s)",
                                ing.UnitID, unitType, ing.IngredientID, ingredientType,
                        ))
                }
        }

        subRecipeIDs := make([]int, 0, len(in.Steps))
        for _, step := range in.Steps {
                if step.Type != "subrecipe" {
                        continue
                }
                if recipeID > 0 && step.SubRecipeID == recipeID {
                        return apperr.Invalid("a recipe cannot use itself as a subrecipe")
                }
                subRecipeIDs = appendUnique(subRecipeIDs, step.SubRecipeID)
        }

        if len(subRecipeIDs) == 0 {
                return nil
        }
        existing, err := s.repo.ExistingRecipeIDs(ctx, subRecipeIDs)
        if err != nil {
                return err
        }
        for _, id := range subRecipeIDs {
                if !existing[id] {
                        return apperr.Invalid(fmt.Sprintf("subrecipe %d not found", id))
                }
        }
        return nil
}

// checkCycle builds the resulting subrecipe graph with the new steps of the
// recipe being updated and rejects it if the recipe can reach itself.
func (s *Service) checkCycle(ctx context.Context, id int, steps []StepInput) error {
        edges, err := s.repo.SubRecipeEdges(ctx)
        if err != nil {
                return err
        }

        delete(edges, id)
        newEdges := make([]int, 0)
        for _, step := range steps {
                if step.Type == "subrecipe" {
                        newEdges = append(newEdges, step.SubRecipeID)
                }
        }
        if len(newEdges) > 0 {
                edges[id] = newEdges
        }

        if createsCycle(id, edges) {
                return apperr.Invalid("subrecipe cycle detected")
        }
        return nil
}

// createsCycle reports whether any path that starts at start reaches start
// again. visited prevents infinite recursion on unrelated cycles.
func createsCycle(start int, edges map[int][]int) bool {
        visited := make(map[int]bool)
        var dfs func(node int) bool
        dfs = func(node int) bool {
                for _, child := range edges[node] {
                        if child == start {
                                return true
                        }
                        if visited[child] {
                                continue
                        }
                        visited[child] = true
                        if dfs(child) {
                                return true
                        }
                }
                return false
        }
        return dfs(start)
}

// decorate fills the derived values of a recipe read from the repository:
// each ingredient line total, the price per serving and the total duration
// (the sum of the step durations, since the steps are what decide the
// time of a recipe).
func decorate(recipe *Recipe) {
        for i := range recipe.Ingredients {
                recipe.Ingredients[i].LineTotal = ingredientLineTotal(recipe.Ingredients[i])
        }
        if recipe.ServingSize > 0 {
                recipe.PricePerServing = round2(recipe.TotalPrice / float64(recipe.ServingSize))
        }
        total := 0
        for _, step := range recipe.Steps {
                total += step.DurationMin
        }
        recipe.TotalDurationMin = total
}

// ingredientLineTotal rounds the SQL-computed cost of the line (the best
// presentation covering the needed quantity, paid proportionally to what
// is used). A line whose unit drifted away from its ingredient's unit type
// costs nothing rather than failing the whole read.
func ingredientLineTotal(ing Ingredient) float64 {
        if ing.UnitType != ing.ingredientUnitType {
                return 0
        }
        return round2(ing.lineCost)
}

func round2(v float64) float64 {
        return math.Round(v*100) / 100
}

func appendUnique(ids []int, id int) []int {
        for _, existing := range ids {
                if existing == id {
                        return ids
                }
        }
        return append(ids, id)
}
