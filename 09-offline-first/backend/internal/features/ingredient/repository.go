package ingredient

import (
        "context"
        "errors"
        "fmt"
        "strings"

        "github.com/jackc/pgx/v5"
        "github.com/jackc/pgx/v5/pgxpool"

        "offline-first/internal/platform/apperr"
        "offline-first/internal/platform/db"
)

// ingredientColumns is reused by every SELECT/RETURNING. The unit cost is
// derived: what one of the ingredient's own units costs through the best
// supplier presentation (best_presentation_line_cost, migration 004) — the
// products combobox shows it.
const ingredientColumns = `ing.id, ing.name, ing.unit_id,
        u.id, u.name, u.abbreviation, u.base_multiplier, u.unit_type, u.is_primary,
        COALESCE((SELECT sel.line_cost
                  FROM best_presentation_line_cost(ing.id, u.unit_type, u.base_multiplier) sel), 0)`

const ingredientFrom = ` FROM ingredients ing
        JOIN units u ON u.id = ing.unit_id`

// searchLimit caps the rows a name search ("like") may return: a substring
// match can hit many rows, so the result stays bounded. It is interpolated
// into the SQL (never bound as a parameter), so it must stay an untyped
// integer constant.
const searchLimit = 20

type rowScanner interface {
        Scan(dest ...any) error
}

// Repository reads and writes the ingredient catalog. It is the only file of
// the slice that knows pgx, SQL and PostgreSQL error codes.
type Repository struct {
        pool *pgxpool.Pool
}

// NewRepository binds the repository to the shared connection pool.
func NewRepository(pool *pgxpool.Pool) *Repository {
        return &Repository{pool: pool}
}

// List returns every ingredient, ordered by id. When f.Name is set it
// returns only the ingredient whose name matches exactly (case-insensitive);
// when f.Like is set it returns only the ingredients whose name contains it
// (case-insensitive), capped at searchLimit rows — the same lookups the
// products slice offers with GET /api/products?name= and ?like=.
func (r *Repository) List(ctx context.Context, f ListFilter) ([]Ingredient, error) {
        query := `SELECT ` + ingredientColumns + ingredientFrom
        where := make([]string, 0, 2)
        args := make([]any, 0, 2)
        limit := ""

        if f.Name != "" {
                args = append(args, f.Name)
                where = append(where, fmt.Sprintf("lower(ing.name) = lower($%d)", len(args)))
        }
        if f.Like != "" {
                // Escape LIKE wildcards so user input matches literally.
                escaped := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(f.Like)
                args = append(args, "%"+escaped+"%")
                where = append(where, fmt.Sprintf("ing.name ILIKE $%d", len(args)))
                limit = fmt.Sprintf(" LIMIT %d", searchLimit)
        }

        if len(where) > 0 {
                query += " WHERE " + strings.Join(where, " AND ")
        }
        query += ` ORDER BY ing.id` + limit

        rows, err := r.pool.Query(ctx, query, args...)
        if err != nil {
                return nil, apperr.Internal("list ingredients", err)
        }
        defer rows.Close()

        ingredients := make([]Ingredient, 0)
        for rows.Next() {
                item, err := scanIngredient(rows)
                if err != nil {
                        return nil, apperr.Internal("scan ingredient", err)
                }
                ingredients = append(ingredients, item)
        }
        if err := rows.Err(); err != nil {
                return nil, apperr.Internal("iterate ingredients", err)
        }
        return ingredients, nil
}

// Get returns one ingredient by id, or a KindNotFound error.
func (r *Repository) Get(ctx context.Context, id int) (Ingredient, error) {
        item, err := scanIngredient(r.pool.QueryRow(ctx,
                `SELECT `+ingredientColumns+ingredientFrom+` WHERE ing.id = $1`, id))
        if errors.Is(err, pgx.ErrNoRows) {
                return Ingredient{}, apperr.NotFound("ingredient not found")
        }
        if err != nil {
                return Ingredient{}, apperr.Internal("get ingredient", err)
        }
        return item, nil
}

// NameTaken reports whether another ingredient already uses this name
// (case-insensitive).
func (r *Repository) NameTaken(ctx context.Context, name string, excludeID *int) (bool, error) {
        query := `SELECT EXISTS(SELECT 1 FROM ingredients WHERE lower(name) = lower($1)`
        args := []any{name}
        if excludeID != nil {
                query += ` AND id <> $2`
                args = append(args, *excludeID)
        }
        query += `)`

        var taken bool
        if err := r.pool.QueryRow(ctx, query, args...).Scan(&taken); err != nil {
                return false, apperr.Internal("check ingredient name", err)
        }
        return taken, nil
}

// Unit returns the unit row with the given id, or KindNotFound. The service
// uses it to check that the unit exists and is primary.
func (r *Repository) Unit(ctx context.Context, id int) (UnitRef, error) {
        var u UnitRef
        err := r.pool.QueryRow(ctx,
                `SELECT id, name, abbreviation, base_multiplier, unit_type, is_primary
                 FROM units WHERE id = $1`, id).
                Scan(&u.ID, &u.Name, &u.Abbreviation, &u.BaseMultiplier, &u.UnitType, &u.IsPrimary)
        if errors.Is(err, pgx.ErrNoRows) {
                return UnitRef{}, apperr.NotFound("unit not found")
        }
        if err != nil {
                return UnitRef{}, apperr.Internal("get unit", err)
        }
        return u, nil
}

// IncompatibleUnit reports whether changing the ingredient's unit would
// break a reference that stores quantities in that unit: a recipe line
// with a now-incompatible unit, a stock row that would silently change
// meaning, or a supplier presentation that measures the ingredient in a
// different unit type.
func (r *Repository) IncompatibleUnit(ctx context.Context, ingredientID, unitID int) (bool, error) {
        var incompatible bool
        err := r.pool.QueryRow(ctx, `SELECT
                EXISTS(
                        SELECT 1
                        FROM recipe_ingredients ri
                        JOIN units u ON u.id = ri.unit_id
                        WHERE ri.ingredient_id = $1
                          AND u.unit_type <> (SELECT unit_type FROM units WHERE id = $2)
                )
                OR EXISTS(
                        SELECT 1 FROM inventory WHERE ingredient_id = $1
                )
                OR EXISTS(
                        SELECT 1
                        FROM presentations pr
                        JOIN units u ON u.id = pr.unit_id
                        WHERE pr.ingredient_id = $1
                          AND u.unit_type <> (SELECT unit_type FROM units WHERE id = $2)
                )`, ingredientID, unitID).Scan(&incompatible)
        if err != nil {
                return false, apperr.Internal("check ingredient unit compatibility", err)
        }
        return incompatible, nil
}

// Create inserts an ingredient and returns the persisted row.
func (r *Repository) Create(ctx context.Context, in IngredientInput) (Ingredient, error) {
        var id int
        err := r.pool.QueryRow(ctx,
                `INSERT INTO ingredients (name, unit_id) VALUES ($1, $2) RETURNING id`,
                in.Name, in.UnitID).Scan(&id)
        if constraint, ok := db.IsUniqueViolation(err); ok {
                return Ingredient{}, apperr.Conflict(conflictMessage(constraint))
        }
        if db.IsForeignKeyViolation(err) {
                return Ingredient{}, apperr.Invalid("unit not found")
        }
        if err != nil {
                return Ingredient{}, apperr.Internal("create ingredient", err)
        }
        return r.Get(ctx, id)
}

// Update applies the SET clause built from patch (already validated by the
// service) and returns the resulting row.
func (r *Repository) Update(ctx context.Context, id int, patch IngredientPatch) (Ingredient, error) {
        set := make([]string, 0, 2)
        args := make([]any, 0, 3)

        if v := patch.Name; v != nil {
                args = append(args, *v)
                set = append(set, fmt.Sprintf("name = $%d", len(args)))
        }
        if v := patch.UnitID; v != nil {
                args = append(args, *v)
                set = append(set, fmt.Sprintf("unit_id = $%d", len(args)))
        }

        if len(set) == 0 {
                return Ingredient{}, apperr.Invalid("no fields to update")
        }

        args = append(args, id)
        query := fmt.Sprintf(`UPDATE ingredients SET %s WHERE id = $%d RETURNING id`,
                strings.Join(set, ", "), len(args))

        var updatedID int
        err := r.pool.QueryRow(ctx, query, args...).Scan(&updatedID)
        if constraint, ok := db.IsUniqueViolation(err); ok {
                return Ingredient{}, apperr.Conflict(conflictMessage(constraint))
        }
        if db.IsForeignKeyViolation(err) {
                return Ingredient{}, apperr.Invalid("unit not found")
        }
        if errors.Is(err, pgx.ErrNoRows) {
                return Ingredient{}, apperr.NotFound("ingredient not found")
        }
        if err != nil {
                return Ingredient{}, apperr.Internal("update ingredient", err)
        }
        return r.Get(ctx, updatedID)
}

// Delete removes an ingredient unless a recipe, a supplier presentation,
// an inventory stock row or a product line still uses it.
func (r *Repository) Delete(ctx context.Context, id int) error {
        tag, err := r.pool.Exec(ctx, `DELETE FROM ingredients WHERE id = $1`, id)
        if db.IsForeignKeyViolation(err) {
                return apperr.Conflict("ingredient is used by a recipe, a presentation, the inventory or a product")
        }
        if err != nil {
                return apperr.Internal("delete ingredient", err)
        }
        if tag.RowsAffected() == 0 {
                return apperr.NotFound("ingredient not found")
        }
        return nil
}

func scanIngredient(row rowScanner) (Ingredient, error) {
        var item Ingredient
        err := row.Scan(
                &item.ID, &item.Name, &item.UnitID,
                &item.Unit.ID, &item.Unit.Name, &item.Unit.Abbreviation,
                &item.Unit.BaseMultiplier, &item.Unit.UnitType, &item.Unit.IsPrimary,
                &item.UnitCost,
        )
        return item, err
}

func conflictMessage(constraint string) string {
        if constraint == "ingredients_name_lower_key" {
                return "name already exists"
        }
        return "ingredient already exists"
}
