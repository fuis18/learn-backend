package ingredient

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"

	"offline-first/internal/platform/apperr"
	"offline-first/internal/platform/cost"
	"offline-first/internal/platform/db"
	"offline-first/internal/platform/price"
)

// importCreate is one new ingredient with the presentations nested in its
// import row. importExisting targets an existing ingredient and only adds
// its presentations.
type importCreate struct {
	Input         IngredientInput
	Presentations []ImportPresentation
}

type importExisting struct {
	ID            int
	Presentations []ImportPresentation
}

// ingredientColumns is reused by every SELECT/RETURNING. The unit cost comes
// from the ingredient_unit_prices view and is converted from the base unit
// of the unit type to the ingredient's own unit.
const ingredientColumns = `ing.id, ing.name, ing.stock, ing.unit_id,
        u.id, u.name, u.abbreviation, u.base_multiplier, u.unit_type, u.is_primary,
        COALESCE(p.price_per_base_unit, 0) * u.base_multiplier`

const ingredientFrom = ` FROM ingredients ing
        JOIN units u ON u.id = ing.unit_id
        LEFT JOIN ingredient_unit_prices p
          ON p.ingredient_id = ing.id AND p.unit_type = u.unit_type`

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
	pool db.PgxPool
}

// NewRepository binds the repository to the shared connection pool.
func NewRepository(pool db.PgxPool) *Repository {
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
// uses it to check that the unit exists and is primary, and to convert a
// stock addition into the ingredient's own unit.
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

// IncompatibleUnit reports whether changing the ingredient's unit would break
// an inventory offer, a recipe line or a product line that uses it.
func (r *Repository) IncompatibleUnit(ctx context.Context, ingredientID, unitID int) (bool, error) {
	var incompatible bool
	err := r.pool.QueryRow(ctx, `SELECT
                EXISTS(
                        SELECT 1
                        FROM inventory i
                        JOIN units u ON u.id = i.unit_id
                        WHERE i.ingredient_id = $1
                          AND u.unit_type <> (SELECT unit_type FROM units WHERE id = $2)
                )
                OR EXISTS(
                        SELECT 1
                        FROM recipe_ingredients ri
                        JOIN units u ON u.id = ri.unit_id
                        WHERE ri.ingredient_id = $1
                          AND u.unit_type <> (SELECT unit_type FROM units WHERE id = $2)
                )
                OR EXISTS(
                        -- A product line has no unit of its own: its quantity
                        -- is the ingredient's base unit, so changing the unit
                        -- type would silently change what that number means.
                        SELECT 1
                        FROM product_items pi
                        JOIN ingredients ing ON ing.id = pi.ingredient_id
                        JOIN units u ON u.id = ing.unit_id
                        WHERE pi.ingredient_id = $1
                          AND pi.line_type = 'ingredient'
                          AND u.unit_type <> (SELECT unit_type FROM units WHERE id = $2)
                )`, ingredientID, unitID).Scan(&incompatible)
	if err != nil {
		return false, apperr.Internal("check ingredient unit compatibility", err)
	}
	return incompatible, nil
}

// rowQuerier is the part of the pool and of a transaction that inserts a
// single row, so Create and BulkImport share one INSERT.
type rowQuerier interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

func insertIngredient(ctx context.Context, q rowQuerier, in IngredientInput) (int, error) {
	var id int
	err := q.QueryRow(ctx,
		`INSERT INTO ingredients (name, stock, unit_id) VALUES ($1, $2, $3) RETURNING id`,
		in.Name, in.Stock, in.UnitID).Scan(&id)
	if constraint, ok := db.IsUniqueViolation(err); ok {
		return 0, apperr.Conflict(conflictMessage(constraint))
	}
	if db.IsForeignKeyViolation(err) {
		return 0, apperr.Invalid("unit not found")
	}
	if err != nil {
		return 0, apperr.Internal("create ingredient", err)
	}
	return id, nil
}

// Create inserts an ingredient and returns the persisted row.
func (r *Repository) Create(ctx context.Context, in IngredientInput) (Ingredient, error) {
	id, err := insertIngredient(ctx, r.pool, in)
	if err != nil {
		return Ingredient{}, err
	}
	return r.Get(ctx, id)
}

// Update applies the SET clause built from patch (already validated by the
// service) and returns the resulting row.
func (r *Repository) Update(ctx context.Context, id int, patch IngredientPatch) (Ingredient, error) {
	set := make([]string, 0, 3)
	args := make([]any, 0, 4)

	if v := patch.Name; v != nil {
		args = append(args, *v)
		set = append(set, fmt.Sprintf("name = $%d", len(args)))
	}
	if v := patch.Stock; v != nil {
		args = append(args, *v)
		set = append(set, fmt.Sprintf("stock = $%d", len(args)))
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

// NamesTaken returns the id of ingredients using any of the given names.
func (r *Repository) NamesTaken(ctx context.Context, names []string) (map[string]int, error) {
	out := make(map[string]int, len(names))
	if len(names) == 0 {
		return out, nil
	}
	rows, err := r.pool.Query(ctx, `
		SELECT ing.id, n.v
		FROM ingredients ing
		JOIN unnest($1::text[]) AS n(v) ON lower(ing.name) = lower(n.v)
	`, names)
	if err != nil {
		return nil, apperr.Internal("check ingredient names", err)
	}
	defer rows.Close()
	for rows.Next() {
		var id int
		var name string
		if err := rows.Scan(&id, &name); err != nil {
			return nil, apperr.Internal("scan ingredient name", err)
		}
		out[name] = id
	}
	return out, rows.Err()
}

// Units returns the unit rows with the given ids, keyed by id.
func (r *Repository) Units(ctx context.Context, ids []int) (map[int]UnitRef, error) {
	out := make(map[int]UnitRef, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := r.pool.Query(ctx,
		`SELECT id, name, abbreviation, base_multiplier, unit_type, is_primary
		 FROM units WHERE id = ANY($1::int[])`, ids)
	if err != nil {
		return nil, apperr.Internal("check units", err)
	}
	defer rows.Close()
	for rows.Next() {
		var u UnitRef
		if err := rows.Scan(&u.ID, &u.Name, &u.Abbreviation, &u.BaseMultiplier, &u.UnitType, &u.IsPrimary); err != nil {
			return nil, apperr.Internal("scan unit", err)
		}
		out[u.ID] = u
	}
	return out, rows.Err()
}

// IngredientUnitTypes returns the unit_type of the given ingredients.
func (r *Repository) IngredientUnitTypes(ctx context.Context, ids []int) (map[int]string, error) {
	out := make(map[int]string, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := r.pool.Query(ctx, `
		SELECT ing.id, u.unit_type
		FROM ingredients ing
		JOIN units u ON u.id = ing.unit_id
		WHERE ing.id = ANY($1::int[])`, ids)
	if err != nil {
		return nil, apperr.Internal("check ingredient units", err)
	}
	defer rows.Close()
	for rows.Next() {
		var id int
		var t string
		if err := rows.Scan(&id, &t); err != nil {
			return nil, apperr.Internal("scan ingredient unit type", err)
		}
		out[id] = t
	}
	return out, rows.Err()
}

// AddStock adds an amount (already converted to the ingredient's unit by
// the service) to the accumulated stock and returns the updated row. This is
// what buying a package does: the offer stays in inventory, what physically
// arrives lands here.
func (r *Repository) AddStock(ctx context.Context, id int, amount float64) (Ingredient, error) {
	var updatedID int
	err := r.pool.QueryRow(ctx,
		`UPDATE ingredients SET stock = stock + $2 WHERE id = $1 RETURNING id`,
		id, amount).Scan(&updatedID)
	if errors.Is(err, pgx.ErrNoRows) {
		return Ingredient{}, apperr.NotFound("ingredient not found")
	}
	if err != nil {
		return Ingredient{}, apperr.Internal("add ingredient stock", err)
	}
	return r.Get(ctx, updatedID)
}

// BulkImport creates the ingredients and the presentations in a single
// transaction. Adding a presentation can change an ingredient's cheapest
// price, so the recipe and product caches are refreshed before the commit.
func (r *Repository) BulkImport(ctx context.Context, creates []importCreate, existing []importExisting) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return apperr.Internal("begin ingredient import", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	touched := make([]int, 0, len(creates)+len(existing))
	for _, c := range creates {
		id, err := insertIngredient(ctx, tx, c.Input)
		if err != nil {
			return err
		}
		for _, p := range c.Presentations {
			if err := insertPresentation(ctx, tx, id, p); err != nil {
				return err
			}
			touched = appendUnique(touched, id)
		}
	}
	for _, e := range existing {
		for _, p := range e.Presentations {
			if err := insertPresentation(ctx, tx, e.ID, p); err != nil {
				return err
			}
			touched = appendUnique(touched, e.ID)
		}
	}

	if len(touched) > 0 {
		if err := recalculateForIngredients(ctx, tx, touched); err != nil {
			return err
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return apperr.Internal("commit ingredient import", err)
	}
	return nil
}

func insertPresentation(ctx context.Context, tx pgx.Tx, ingredientID int, p ImportPresentation) error {
	_, err := tx.Exec(ctx,
		`INSERT INTO inventory (price, ingredient_id, package_quantity, unit_id)
		 VALUES ($1, $2, $3, $4)`,
		p.Price, ingredientID, p.PackageQuantity, p.UnitID)
	if db.IsForeignKeyViolation(err) {
		return apperr.Invalid("ingredient or unit not found")
	}
	if err != nil {
		return apperr.Internal("create inventory item", err)
	}
	return nil
}

// recalculateForIngredients refreshes the cached recipe totals and product
// prices that depend on any of the given ingredients.
func recalculateForIngredients(ctx context.Context, tx pgx.Tx, ingredientIDs []int) error {
	rows, err := tx.Query(ctx,
		`SELECT DISTINCT recipe_id
		 FROM recipe_ingredients
		 WHERE ingredient_id = ANY($1::int[])`, ingredientIDs)
	if err != nil {
		return apperr.Internal("find recipes using ingredients", err)
	}
	defer rows.Close()
	seeds := make([]int, 0)
	for rows.Next() {
		var id int
		if err := rows.Scan(&id); err != nil {
			return apperr.Internal("scan recipe using ingredient", err)
		}
		seeds = append(seeds, id)
	}
	if err := rows.Err(); err != nil {
		return apperr.Internal("iterate recipes using ingredients", err)
	}
	if err := cost.RecalculateFromSeeds(ctx, tx, seeds); err != nil {
		return apperr.Internal("recalculate recipe totals", err)
	}
	if err := price.Recalculate(ctx, tx, ingredientIDs, seeds); err != nil {
		return apperr.Internal("recalculate product prices", err)
	}
	return nil
}

// Delete removes an ingredient unless inventory, a recipe or a product still
// uses it.
func (r *Repository) Delete(ctx context.Context, id int) error {
	tag, err := r.pool.Exec(ctx, `DELETE FROM ingredients WHERE id = $1`, id)
	if db.IsForeignKeyViolation(err) {
		return apperr.Conflict("ingredient is used by inventory, a recipe or a product")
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
		&item.ID, &item.Name, &item.Stock, &item.UnitID,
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
