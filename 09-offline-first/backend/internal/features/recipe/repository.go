package recipe

import (
        "context"
        "errors"
        "fmt"
        "strings"

        "github.com/jackc/pgx/v5"
        "github.com/jackc/pgx/v5/pgxpool"

        "offline-first/internal/platform/apperr"
        "offline-first/internal/platform/cost"
        "offline-first/internal/platform/db"
        "offline-first/internal/platform/price"
)

// recipeColumns is reused by every SELECT/RETURNING of the recipes table.
const recipeColumns = `id, name, description, serving_size, level, tags, total_price`

// searchLimit caps the rows a name search ("like") may return: a substring
// match can hit many rows, so the result stays bounded. It is interpolated
// into the SQL (never bound as a parameter), so it must stay an untyped
// integer constant.
const searchLimit = 20

// rowScanner is the small part of pgx.Row/pgx.Rows the helpers need.
type rowScanner interface {
        Scan(dest ...any) error
}

// Repository reads and writes recipes, their ingredients and their steps.
// It is the only file of the slice that knows pgx and SQL.
type Repository struct {
        pool *pgxpool.Pool
}

// NewRepository binds the repository to the shared connection pool.
func NewRepository(pool *pgxpool.Pool) *Repository {
        return &Repository{pool: pool}
}

// List returns every recipe with its ingredients and steps, ordered by id.
// When f.Like is set it returns only the recipes whose name contains it
// (case-insensitive), capped at searchLimit rows.
func (r *Repository) List(ctx context.Context, f ListFilter) ([]Recipe, error) {
        query := `SELECT ` + recipeColumns + ` FROM recipes`
        args := make([]any, 0, 1)
        limit := ""

        if f.Like != "" {
                // Escape LIKE wildcards so user input matches literally.
                escaped := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(f.Like)
                args = append(args, "%"+escaped+"%")
                query += fmt.Sprintf(" WHERE name ILIKE $%d", len(args))
                limit = fmt.Sprintf(" LIMIT %d", searchLimit)
        }
        query += ` ORDER BY id` + limit

        rows, err := r.pool.Query(ctx, query, args...)
        if err != nil {
                return nil, apperr.Internal("list recipes", err)
        }
        defer rows.Close()

        recipes := make([]Recipe, 0) // [] instead of null in JSON
        ids := make([]int, 0)
        for rows.Next() {
                recipe, err := scanRecipe(rows)
                if err != nil {
                        return nil, apperr.Internal("scan recipe", err)
                }
                recipes = append(recipes, recipe)
                ids = append(ids, recipe.ID)
        }
        if err := rows.Err(); err != nil {
                return nil, apperr.Internal("iterate recipes", err)
        }
        if len(recipes) == 0 {
                return recipes, nil
        }

        ingredients, err := r.ingredientsByRecipe(ctx, ids)
        if err != nil {
                return nil, err
        }
        steps, err := r.stepsByRecipe(ctx, ids)
        if err != nil {
                return nil, err
        }

        for i := range recipes {
                recipes[i].Ingredients = nonNilIngredients(ingredients[recipes[i].ID])
                recipes[i].Steps = nonNilSteps(steps[recipes[i].ID])
        }
        return recipes, nil
}

// Get returns one recipe by id, or a KindNotFound error.
func (r *Repository) Get(ctx context.Context, id int) (Recipe, error) {
        recipe, err := scanRecipe(r.pool.QueryRow(ctx,
                `SELECT `+recipeColumns+` FROM recipes WHERE id = $1`, id))
        if errors.Is(err, pgx.ErrNoRows) {
                return Recipe{}, apperr.NotFound("recipe not found")
        }
        if err != nil {
                return Recipe{}, apperr.Internal("get recipe", err)
        }

        ingredients, err := r.ingredientsByRecipe(ctx, []int{id})
        if err != nil {
                return Recipe{}, err
        }
        steps, err := r.stepsByRecipe(ctx, []int{id})
        if err != nil {
                return Recipe{}, err
        }

        recipe.Ingredients = nonNilIngredients(ingredients[id])
        recipe.Steps = nonNilSteps(steps[id])
        return recipe, nil
}

// NameTaken reports whether another recipe already uses this name
// (case-insensitive), so the service can answer 409.
func (r *Repository) NameTaken(ctx context.Context, name string, excludeID *int) (bool, error) {
        query := `SELECT EXISTS(SELECT 1 FROM recipes WHERE lower(name) = lower($1)`
        args := []any{name}
        if excludeID != nil {
                query += ` AND id <> $2`
                args = append(args, *excludeID)
        }
        query += `)`

        var taken bool
        if err := r.pool.QueryRow(ctx, query, args...).Scan(&taken); err != nil {
                return false, apperr.Internal("check recipe name", err)
        }
        return taken, nil
}

// SubRecipeEdges returns the current subrecipe graph: recipe id → ids of
// the recipes it uses as subrecipes. The service uses it to reject cycles
// before persisting an update.
func (r *Repository) SubRecipeEdges(ctx context.Context) (map[int][]int, error) {
        rows, err := r.pool.Query(ctx,
                `SELECT recipe_id, sub_recipe_id
                 FROM recipe_steps
                 WHERE type = 'subrecipe' AND sub_recipe_id IS NOT NULL`)
        if err != nil {
                return nil, apperr.Internal("load subrecipe graph", err)
        }
        defer rows.Close()

        edges := make(map[int][]int)
        for rows.Next() {
                var parent, child int
                if err := rows.Scan(&parent, &child); err != nil {
                        return nil, apperr.Internal("scan subrecipe edge", err)
                }
                edges[parent] = append(edges[parent], child)
        }
        if err := rows.Err(); err != nil {
                return nil, apperr.Internal("iterate subrecipe graph", err)
        }
        return edges, nil
}

// ExistingRecipeIDs returns which of the given ids exist.
func (r *Repository) ExistingRecipeIDs(ctx context.Context, ids []int) (map[int]bool, error) {
        existing := make(map[int]bool, len(ids))
        if len(ids) == 0 {
                return existing, nil
        }

        rows, err := r.pool.Query(ctx, `SELECT id FROM recipes WHERE id = ANY($1::int[])`, ids)
        if err != nil {
                return nil, apperr.Internal("check recipes", err)
        }
        defer rows.Close()
        for rows.Next() {
                var id int
                if err := rows.Scan(&id); err != nil {
                        return nil, apperr.Internal("scan recipe id", err)
                }
                existing[id] = true
        }
        if err := rows.Err(); err != nil {
                return nil, apperr.Internal("iterate recipe ids", err)
        }
        return existing, nil
}

// IngredientUnitTypes returns ingredient id → unit_type for the given ids.
func (r *Repository) IngredientUnitTypes(ctx context.Context, ids []int) (map[int]string, error) {
        types := make(map[int]string, len(ids))
        if len(ids) == 0 {
                return types, nil
        }

        rows, err := r.pool.Query(ctx,
                `SELECT ing.id, u.unit_type
                 FROM ingredients ing JOIN units u ON u.id = ing.unit_id
                 WHERE ing.id = ANY($1::int[])`, ids)
        if err != nil {
                return nil, apperr.Internal("check ingredient units", err)
        }
        defer rows.Close()
        for rows.Next() {
                var id int
                var unitType string
                if err := rows.Scan(&id, &unitType); err != nil {
                        return nil, apperr.Internal("scan ingredient unit type", err)
                }
                types[id] = unitType
        }
        if err := rows.Err(); err != nil {
                return nil, apperr.Internal("iterate ingredient unit types", err)
        }
        return types, nil
}

// UnitTypes returns unit id → unit_type for the given ids.
func (r *Repository) UnitTypes(ctx context.Context, ids []int) (map[int]string, error) {
        types := make(map[int]string, len(ids))
        if len(ids) == 0 {
                return types, nil
        }

        rows, err := r.pool.Query(ctx,
                `SELECT id, unit_type FROM units WHERE id = ANY($1::int[])`, ids)
        if err != nil {
                return nil, apperr.Internal("check units", err)
        }
        defer rows.Close()
        for rows.Next() {
                var id int
                var unitType string
                if err := rows.Scan(&id, &unitType); err != nil {
                        return nil, apperr.Internal("scan unit type", err)
                }
                types[id] = unitType
        }
        if err := rows.Err(); err != nil {
                return nil, apperr.Internal("iterate unit types", err)
        }
        return types, nil
}

// Create inserts a recipe, its children and the recalculated cost cache in a
// single transaction, then reads the row back.
func (r *Repository) Create(ctx context.Context, in RecipeInput) (Recipe, error) {
        tx, err := r.pool.Begin(ctx)
        if err != nil {
                return Recipe{}, apperr.Internal("begin recipe create", err)
        }
        defer func() { _ = tx.Rollback(ctx) }()

        id, err := insertRecipe(ctx, tx, in)
        if err != nil {
                return Recipe{}, err
        }
        if err := insertChildren(ctx, tx, id, in); err != nil {
                return Recipe{}, err
        }
        if err := cost.RecalculateFromSeeds(ctx, tx, []int{id}); err != nil {
                return Recipe{}, apperr.Internal("recalculate recipe totals", err)
        }
        if err := price.Recalculate(ctx, tx, []int{}, []int{id}); err != nil {
                return Recipe{}, apperr.Internal("recalculate product prices", err)
        }
        if err := tx.Commit(ctx); err != nil {
                return Recipe{}, apperr.Internal("commit recipe create", err)
        }
        return r.Get(ctx, id)
}

// Update replaces the recipe fields, ingredients and steps in one
// transaction and recalculates the cost cache before committing.
func (r *Repository) Update(ctx context.Context, id int, in RecipeInput) (Recipe, error) {
        tx, err := r.pool.Begin(ctx)
        if err != nil {
                return Recipe{}, apperr.Internal("begin recipe update", err)
        }
        defer func() { _ = tx.Rollback(ctx) }()

        var updatedID int
        err = tx.QueryRow(ctx,
                `UPDATE recipes SET
                        name = $1, description = $2, serving_size = $3,
                        level = $4, tags = $5
                 WHERE id = $6
                 RETURNING id`,
                in.Name, in.Description, in.ServingSize, in.Level, in.Tags, id).
                Scan(&updatedID)
        if constraint, ok := db.IsUniqueViolation(err); ok {
                return Recipe{}, apperr.Conflict(conflictMessage(constraint))
        }
        if errors.Is(err, pgx.ErrNoRows) {
                return Recipe{}, apperr.NotFound("recipe not found")
        }
        if err != nil {
                return Recipe{}, apperr.Internal("update recipe", err)
        }

        if _, err := tx.Exec(ctx,
                `DELETE FROM recipe_ingredients WHERE recipe_id = $1`, id); err != nil {
                return Recipe{}, apperr.Internal("replace recipe ingredients", err)
        }
        if _, err := tx.Exec(ctx,
                `DELETE FROM recipe_steps WHERE recipe_id = $1`, id); err != nil {
                return Recipe{}, apperr.Internal("replace recipe steps", err)
        }
        if err := insertChildren(ctx, tx, id, in); err != nil {
                return Recipe{}, err
        }
        if err := cost.RecalculateFromSeeds(ctx, tx, []int{id}); err != nil {
                return Recipe{}, apperr.Internal("recalculate recipe totals", err)
        }
        if err := price.Recalculate(ctx, tx, []int{}, []int{id}); err != nil {
                return Recipe{}, apperr.Internal("recalculate product prices", err)
        }
        if err := tx.Commit(ctx); err != nil {
                return Recipe{}, apperr.Internal("commit recipe update", err)
        }
        return r.Get(ctx, id)
}

// Delete removes a recipe. Steps of other recipes that used it as a
// subrecipe become null through the foreign key, and the cost cache is
// recalculated for those parents and their ancestors in the same transaction.
func (r *Repository) Delete(ctx context.Context, id int) error {
        tx, err := r.pool.Begin(ctx)
        if err != nil {
                return apperr.Internal("begin recipe delete", err)
        }
        defer func() { _ = tx.Rollback(ctx) }()

        parents, err := subRecipeParentIDs(ctx, tx, id)
        if err != nil {
                return err
        }

        // Products that pointed at the deleted recipe lose a line, so their
        // price is refreshed from the product ids read before the cascade.
        bundles, err := productIDsUsingRecipe(ctx, tx, id)
        if err != nil {
                return err
        }

        tag, err := tx.Exec(ctx, `DELETE FROM recipes WHERE id = $1`, id)
        if err != nil {
                return apperr.Internal("delete recipe", err)
        }
        if tag.RowsAffected() == 0 {
                return apperr.NotFound("recipe not found")
        }

        if err := cost.RecalculateFromSeeds(ctx, tx, parents); err != nil {
                return apperr.Internal("recalculate recipe totals", err)
        }
        if err := price.Recalculate(ctx, tx, []int{}, parents); err != nil {
                return apperr.Internal("recalculate product prices", err)
        }
        // The cascade already removed the lines of the deleted recipe, so
        // these products can no longer be found through their items.
        if err := price.RecalculateProducts(ctx, tx, bundles); err != nil {
                return apperr.Internal("recalculate product prices", err)
        }
        if err := tx.Commit(ctx); err != nil {
                return apperr.Internal("commit recipe delete", err)
        }
        return nil
}

// productIDsUsingRecipe returns the products with a line pointing at recipeID.
// It must run before the delete: the foreign key cascades those lines away.
func productIDsUsingRecipe(ctx context.Context, tx pgx.Tx, recipeID int) ([]int, error) {
        rows, err := tx.Query(ctx,
                `SELECT DISTINCT product_id FROM product_items WHERE recipe_id = $1`, recipeID)
        if err != nil {
                return nil, apperr.Internal("find products using recipe", err)
        }
        defer rows.Close()
        ids := make([]int, 0)
        for rows.Next() {
                var id int
                if err := rows.Scan(&id); err != nil {
                        return nil, apperr.Internal("scan product using recipe", err)
                }
                ids = append(ids, id)
        }
        if err := rows.Err(); err != nil {
                return nil, apperr.Internal("iterate products using recipe", err)
        }
        return ids, nil
}

// subRecipeParentIDs returns the recipes that use recipeID as a subrecipe.
// It must run before the delete: the foreign key clears the references.
func subRecipeParentIDs(ctx context.Context, tx pgx.Tx, recipeID int) ([]int, error) {
        rows, err := tx.Query(ctx,
                `SELECT DISTINCT recipe_id
                 FROM recipe_steps
                 WHERE type = 'subrecipe' AND sub_recipe_id = $1`, recipeID)
        if err != nil {
                return nil, apperr.Internal("find subrecipe parents", err)
        }
        defer rows.Close()

        ids := make([]int, 0)
        for rows.Next() {
                var id int
                if err := rows.Scan(&id); err != nil {
                        return nil, apperr.Internal("scan subrecipe parent", err)
                }
                ids = append(ids, id)
        }
        if err := rows.Err(); err != nil {
                return nil, apperr.Internal("iterate subrecipe parents", err)
        }
        return ids, nil
}

func insertRecipe(ctx context.Context, tx pgx.Tx, in RecipeInput) (int, error) {
        var id int
        err := tx.QueryRow(ctx,
                `INSERT INTO recipes
                        (name, description, serving_size, level, tags)
                 VALUES ($1, $2, $3, $4, $5)
                 RETURNING id`,
                in.Name, in.Description, in.ServingSize, in.Level, in.Tags).
                Scan(&id)
        if constraint, ok := db.IsUniqueViolation(err); ok {
                return 0, apperr.Conflict(conflictMessage(constraint))
        }
        if err != nil {
                return 0, apperr.Internal("create recipe", err)
        }
        return id, nil
}

func insertChildren(ctx context.Context, tx pgx.Tx, recipeID int, in RecipeInput) error {
        for position, ing := range in.Ingredients {
                _, err := tx.Exec(ctx,
                        `INSERT INTO recipe_ingredients
                                (recipe_id, ingredient_id, unit_id, quantity, notes, optional, position)
                         VALUES ($1, $2, $3, $4, $5, $6, $7)`,
                        recipeID, ing.IngredientID, ing.UnitID, ing.Quantity,
                        nullString(ing.Notes), ing.Optional, position)
                if db.IsForeignKeyViolation(err) {
                        return apperr.Invalid("ingredient references a missing ingredient or unit")
                }
                if err != nil {
                        return apperr.Internal("insert recipe ingredient", err)
                }
        }

        for index, step := range in.Steps {
                _, err := tx.Exec(ctx,
                        `INSERT INTO recipe_steps
                                (recipe_id, step_number, type, instruction, sub_recipe_id, duration_min, notes)
                         VALUES ($1, $2, $3, $4, $5, $6, $7)`,
                        recipeID, index+1, step.Type, nullString(step.Instruction),
                        nullInt(step.SubRecipeID), step.DurationMin, nullString(step.Notes))
                if db.IsForeignKeyViolation(err) {
                        return apperr.Invalid("step references a missing subrecipe")
                }
                if err != nil {
                        return apperr.Internal("insert recipe step", err)
                }
        }
        return nil
}

// ingredientsByRecipe loads every ingredient of the given recipes in one
// query and groups them by recipe id. The line cost is computed in SQL from
// the ingredient_unit_prices view (the cheapest price per base unit of the
// line's unit type) and stays in the unexported lineCost field for the
// service to round into LineTotal.
func (r *Repository) ingredientsByRecipe(ctx context.Context, recipeIDs []int) (map[int][]Ingredient, error) {
        rows, err := r.pool.Query(ctx,
                `SELECT
                        ri.recipe_id, ri.id, ing.name, ri.ingredient_id, ri.quantity,
                        ri.unit_id, u.abbreviation, u.unit_type, u.base_multiplier,
                        iu.unit_type,
                        COALESCE(iup.price_per_base_unit, 0) * ri.quantity * u.base_multiplier,
                        COALESCE(ri.notes, ''), ri.optional
                 FROM recipe_ingredients ri
                 JOIN ingredients ing ON ing.id = ri.ingredient_id
                 JOIN units u ON u.id = ri.unit_id
                 JOIN units iu ON iu.id = ing.unit_id
                 LEFT JOIN ingredient_unit_prices iup
                   ON iup.ingredient_id = ri.ingredient_id
                  AND iup.unit_type = iu.unit_type
                 WHERE ri.recipe_id = ANY($1::int[])
                 ORDER BY ri.recipe_id, ri.position`, recipeIDs)
        if err != nil {
                return nil, apperr.Internal("list recipe ingredients", err)
        }
        defer rows.Close()

        grouped := make(map[int][]Ingredient)
        for rows.Next() {
                var recipeID int
                var ing Ingredient
                if err := rows.Scan(
                        &recipeID, &ing.ID, &ing.Name, &ing.IngredientID, &ing.Quantity,
                        &ing.UnitID, &ing.Unit, &ing.UnitType, &ing.unitMultiplier,
                        &ing.ingredientUnitType, &ing.lineCost,
                        &ing.Notes, &ing.Optional,
                ); err != nil {
                        return nil, apperr.Internal("scan recipe ingredient", err)
                }
                grouped[recipeID] = append(grouped[recipeID], ing)
        }
        if err := rows.Err(); err != nil {
                return nil, apperr.Internal("iterate recipe ingredients", err)
        }
        return grouped, nil
}

// stepsByRecipe loads every step of the given recipes in one query and
// groups them by recipe id.
func (r *Repository) stepsByRecipe(ctx context.Context, recipeIDs []int) (map[int][]Step, error) {
        rows, err := r.pool.Query(ctx,
                `SELECT
                        s.recipe_id, s.id, s.step_number, s.type,
                        COALESCE(s.instruction, ''),
                        COALESCE(s.sub_recipe_id, 0),
                        COALESCE(sr.name, ''),
                        COALESCE(s.duration_min, 0),
                        COALESCE(s.notes, '')
                 FROM recipe_steps s
                 LEFT JOIN recipes sr ON sr.id = s.sub_recipe_id
                 WHERE s.recipe_id = ANY($1::int[])
                 ORDER BY s.recipe_id, s.step_number`, recipeIDs)
        if err != nil {
                return nil, apperr.Internal("list recipe steps", err)
        }
        defer rows.Close()

        grouped := make(map[int][]Step)
        for rows.Next() {
                var recipeID int
                var step Step
                if err := rows.Scan(
                        &recipeID, &step.ID, &step.StepNumber, &step.Type,
                        &step.Instruction, &step.SubRecipeID, &step.SubRecipeName,
                        &step.DurationMin, &step.Notes,
                ); err != nil {
                        return nil, apperr.Internal("scan recipe step", err)
                }
                grouped[recipeID] = append(grouped[recipeID], step)
        }
        if err := rows.Err(); err != nil {
                return nil, apperr.Internal("iterate recipe steps", err)
        }
        return grouped, nil
}

func scanRecipe(row rowScanner) (Recipe, error) {
        var recipe Recipe
        err := row.Scan(
                &recipe.ID, &recipe.Name, &recipe.Description, &recipe.ServingSize,
                &recipe.Level, &recipe.Tags, &recipe.TotalPrice,
        )
        return recipe, err
}

func nonNilIngredients(in []Ingredient) []Ingredient {
        if in == nil {
                return []Ingredient{}
        }
        return in
}

func nonNilSteps(in []Step) []Step {
        if in == nil {
                return []Step{}
        }
        return in
}

func nullString(s string) any {
        if s == "" {
                return nil
        }
        return s
}

func nullInt(n int) any {
        if n <= 0 {
                return nil
        }
        return n
}

func conflictMessage(constraint string) string {
        if constraint == "recipes_name_lower_key" {
                return "name already exists"
        }
        return "recipe already exists"
}
