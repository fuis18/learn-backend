package recipe

import (
	"context"
	"fmt"
	"log/slog"
	"math"
	"strings"
	"unicode/utf8"

	"cache-aside/internal/platform/apperr"
	"cache-aside/internal/platform/cache"
	"cache-aside/internal/platform/logger"
	"cache-aside/internal/platform/metrics"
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
	RecipeNames(ctx context.Context) (map[string]int, error)
	Import(ctx context.Context, items []RecipeInput) error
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

// clear drops both stores of the recipe catalog. Both are registered
// under the catalog name, so Invalidate finds them, drops them and counts
// the invalidation once for the dashboard.
func (s *Service) clear() {
	cache.Invalidate("recipe")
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

const maxImportRows = 1000

// Import validates and writes a batch of new recipes in a single transaction
// (all-or-nothing). A subrecipe step can point at an existing recipe or at
// another row of the same batch through SubRecipeName; the server resolves
// the name to the id before writing the steps.
func (s *Service) Import(ctx context.Context, items []RecipeInput) (ImportResult, error) {
	if len(items) == 0 {
		return ImportResult{}, apperr.Invalid("recipes must contain at least one row")
	}
	if len(items) > maxImportRows {
		return ImportResult{}, apperr.Invalid(fmt.Sprintf("too many rows: %d (max %d)", len(items), maxImportRows))
	}

	for i := range items {
		items[i] = normalizeInput(items[i])
	}

	var problems []string
	seenNames := make(map[string]int, len(items))
	batchIdx := make(map[string]int, len(items))
	for i := range items {
		row := i + 1
		if msg := validateImportBasics(items[i]); msg != "" {
			problems = append(problems, fmt.Sprintf("row %d: %s", row, msg))
			continue
		}
		key := strings.ToLower(strings.TrimSpace(items[i].Name))
		if prev, dup := seenNames[key]; dup {
			problems = append(problems, fmt.Sprintf("row %d: name %q already used by row %d", row, items[i].Name, prev))
			continue
		}
		seenNames[key] = row
		batchIdx[key] = i
	}
	if len(problems) > 0 {
		return ImportResult{}, apperr.Invalid(strings.Join(problems, "; "))
	}

	existingNames, err := s.repo.RecipeNames(ctx)
	if err != nil {
		return ImportResult{}, err
	}

	var conflicts []string
	for i := range items {
		if _, ok := existingNames[strings.ToLower(strings.TrimSpace(items[i].Name))]; ok {
			conflicts = append(conflicts, fmt.Sprintf("row %d: name already exists", i+1))
		}
	}

	// Resolve every subrecipe name: another row of the batch becomes a
	// temporary negative id (-(rowIndex+1)); an existing recipe becomes its
	// real id.
	var existingSubIDs []int
	for i := range items {
		row := i + 1
		for j := range items[i].Steps {
			step := &items[i].Steps[j]
			if step.Type != "subrecipe" {
				continue
			}
			if step.SubRecipeID > 0 {
				existingSubIDs = appendUnique(existingSubIDs, step.SubRecipeID)
				continue
			}
			name := strings.TrimSpace(step.SubRecipeName)
			if name == "" {
				continue // validateImportBasics already reported it
			}
			key := strings.ToLower(name)
			if idx, ok := batchIdx[key]; ok {
				if idx == i {
					problems = append(problems, fmt.Sprintf("row %d: a recipe cannot use itself as a subrecipe", row))
					continue
				}
				step.SubRecipeID = -(idx + 1)
				step.SubRecipeName = ""
				continue
			}
			if id, ok := existingNames[key]; ok {
				step.SubRecipeID = id
				step.SubRecipeName = ""
				existingSubIDs = appendUnique(existingSubIDs, id)
				continue
			}
			problems = append(problems, fmt.Sprintf("row %d: subrecipe %q not found", row, name))
		}
	}
	if len(problems) > 0 {
		return ImportResult{}, apperr.Invalid(strings.Join(problems, "; "))
	}

	// Validate ingredient and unit references across the whole batch.
	var ingredientIDs, unitIDs []int
	for _, in := range items {
		for _, ing := range in.Ingredients {
			ingredientIDs = appendUnique(ingredientIDs, ing.IngredientID)
			unitIDs = appendUnique(unitIDs, ing.UnitID)
		}
	}
	ingredientTypes, err := s.repo.IngredientUnitTypes(ctx, ingredientIDs)
	if err != nil {
		return ImportResult{}, err
	}
	unitTypes, err := s.repo.UnitTypes(ctx, unitIDs)
	if err != nil {
		return ImportResult{}, err
	}
	for i := range items {
		row := i + 1
		for _, ing := range items[i].Ingredients {
			ingredientType, ok := ingredientTypes[ing.IngredientID]
			if !ok {
				problems = append(problems, fmt.Sprintf("row %d: ingredient %d not found", row, ing.IngredientID))
				continue
			}
			unitType, ok := unitTypes[ing.UnitID]
			if !ok {
				problems = append(problems, fmt.Sprintf("row %d: unit %d not found", row, ing.UnitID))
				continue
			}
			if ingredientType != unitType {
				problems = append(problems, fmt.Sprintf(
					"row %d: unit %d (%s) is not compatible with ingredient %d (%s)",
					row, ing.UnitID, unitType, ing.IngredientID, ingredientType))
			}
		}
	}
	if len(problems) > 0 {
		return ImportResult{}, apperr.Invalid(strings.Join(problems, "; "))
	}

	if len(existingSubIDs) > 0 {
		existing, err := s.repo.ExistingRecipeIDs(ctx, existingSubIDs)
		if err != nil {
			return ImportResult{}, err
		}
		for i := range items {
			row := i + 1
			for _, step := range items[i].Steps {
				if step.Type == "subrecipe" && step.SubRecipeID > 0 && !existing[step.SubRecipeID] {
					problems = append(problems, fmt.Sprintf("row %d: subrecipe %d not found", row, step.SubRecipeID))
				}
			}
		}
		if len(problems) > 0 {
			return ImportResult{}, apperr.Invalid(strings.Join(problems, "; "))
		}
	}

	// Reject a cycle among the batch and the stored subrecipe graph.
	edges, err := s.repo.SubRecipeEdges(ctx)
	if err != nil {
		return ImportResult{}, err
	}
	for i := range items {
		node := -(i + 1)
		out := make([]int, 0)
		for _, step := range items[i].Steps {
			if step.Type == "subrecipe" {
				out = append(out, step.SubRecipeID)
			}
		}
		if len(out) > 0 {
			edges[node] = out
		}
	}
	for i := range items {
		if createsCycle(-(i + 1), edges) {
			return ImportResult{}, apperr.Invalid(fmt.Sprintf("row %d: subrecipe cycle detected", i+1))
		}
	}

	if len(conflicts) > 0 {
		return ImportResult{}, apperr.Conflict(strings.Join(conflicts, "; "))
	}

	if err := s.repo.Import(ctx, items); err != nil {
		return ImportResult{}, err
	}
	s.invalidate()

	result := ImportResult{Imported: len(items)}
	logger.From(ctx).Info("recipes imported", slog.Int("imported", result.Imported))
	metrics.RecipesCreated.Add(float64(result.Imported))
	return result, nil
}

// validateImportBasics mirrors validateBasics but lets a subrecipe step point
// at its target by name instead of id.
func validateImportBasics(in RecipeInput) string {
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
			if step.SubRecipeID <= 0 && strings.TrimSpace(step.SubRecipeName) == "" {
				return "subrecipe step requires a subRecipeId"
			}
		default:
			return "step type must be instruction or subrecipe"
		}
	}
	return ""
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

func ingredientLineTotal(ing Ingredient) float64 {
	if ing.UnitType != ing.ingredientUnitType || ing.unitMultiplier <= 0 {
		return 0
	}
	return round2(ing.Quantity * ing.unitMultiplier * ing.pricePerBaseUnit)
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
