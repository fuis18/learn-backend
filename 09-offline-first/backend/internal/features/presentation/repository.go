package presentation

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
)

// itemColumns and itemFrom are reused by every SELECT/RETURNING to keep
// scans in sync. Reads always join suppliers, ingredients and units so the
// response carries the labels the frontend needs. price_per_base_unit is
// derived: the package price spread over the base units the package
// contains, so the admin can compare offers on equal footing.
const itemColumns = `pr.id, pr.supplier_id, s.id, s.name,
        pr.ingredient_id, ing.id, ing.name,
        pr.package_quantity,
        pr.unit_id, u.id, u.name, u.abbreviation, u.unit_type, u.base_multiplier,
        pr.price,
        pr.price / NULLIF(pr.package_quantity * u.base_multiplier, 0)`

const itemFrom = ` FROM presentations pr
        JOIN suppliers s ON s.id = pr.supplier_id
        JOIN ingredients ing ON ing.id = pr.ingredient_id
        JOIN units u ON u.id = pr.unit_id`

// searchLimit caps the rows a name search ("like") may return: a substring
// match can hit many rows, so the result stays bounded. It is interpolated
// into the SQL (never bound as a parameter), so it must stay an untyped
// integer constant.
const searchLimit = 20

// rowScanner is the small part of pgx.Row/pgx.Rows the helpers need.
type rowScanner interface {
	Scan(dest ...any) error
}

// Repository reads and writes the presentations table. It is the only file
// of the slice that knows pgx, SQL and PostgreSQL error codes, and it never
// sees net/http.
type Repository struct {
	pool *pgxpool.Pool
}

// NewRepository binds the repository to the shared connection pool.
func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{pool: pool}
}

// List returns the presentations matching f, ordered by id. When
// f.IngredientID is set it returns only that ingredient's presentations;
// when f.Like is set it returns only the ones whose ingredient or supplier
// name contains it (case-insensitive), capped at searchLimit rows.
func (r *Repository) List(ctx context.Context, f ListFilter) ([]Presentation, error) {
	query := `SELECT ` + itemColumns + itemFrom
	where := make([]string, 0, 2)
	args := make([]any, 0, 2)
	limit := ""

	if f.IngredientID > 0 {
		args = append(args, f.IngredientID)
		where = append(where, fmt.Sprintf("pr.ingredient_id = $%d", len(args)))
	}
	if f.Like != "" {
		// Escape LIKE wildcards so user input matches literally.
		escaped := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(f.Like)
		args = append(args, "%"+escaped+"%")
		where = append(where, fmt.Sprintf(
			"(ing.name ILIKE $%d OR s.name ILIKE $%d)", len(args), len(args)))
		limit = fmt.Sprintf(" LIMIT %d", searchLimit)
	}
	if len(where) > 0 {
		query += " WHERE " + strings.Join(where, " AND ")
	}
	query += ` ORDER BY pr.id` + limit

	rows, err := r.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, apperr.Internal("list presentations", err)
	}
	defer rows.Close()

	items := make([]Presentation, 0) // [] instead of null in JSON
	for rows.Next() {
		item, err := scanItem(rows)
		if err != nil {
			return nil, apperr.Internal("scan presentation", err)
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, apperr.Internal("iterate presentations", err)
	}
	return items, nil
}

// Get returns one presentation by id, or a KindNotFound error.
func (r *Repository) Get(ctx context.Context, id int) (Presentation, error) {
	item, err := scanItem(r.pool.QueryRow(ctx,
		`SELECT `+itemColumns+itemFrom+` WHERE pr.id = $1`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return Presentation{}, apperr.NotFound("presentation not found")
	}
	if err != nil {
		return Presentation{}, apperr.Internal("get presentation", err)
	}
	return item, nil
}

// SupplierExists reports whether a supplier with that id is stored, so the
// service can answer 400 instead of letting the foreign key fail.
func (r *Repository) SupplierExists(ctx context.Context, id int64) (bool, error) {
	var exists bool
	if err := r.pool.QueryRow(ctx,
		`SELECT EXISTS(SELECT 1 FROM suppliers WHERE id = $1)`, id).Scan(&exists); err != nil {
		return false, apperr.Internal("check supplier", err)
	}
	return exists, nil
}

// IngredientUnit returns the unit and unit_type of an ingredient, or
// KindNotFound.
func (r *Repository) IngredientUnit(ctx context.Context, id int) (int, string, error) {
	var unitID int
	var unitType string
	err := r.pool.QueryRow(ctx,
		`SELECT ing.unit_id, u.unit_type
		 FROM ingredients ing
		 JOIN units u ON u.id = ing.unit_id
		 WHERE ing.id = $1`, id).Scan(&unitID, &unitType)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, "", apperr.NotFound("ingredient not found")
	}
	if err != nil {
		return 0, "", apperr.Internal("get ingredient unit", err)
	}
	return unitID, unitType, nil
}

// UnitType returns the unit_type of a unit, or KindNotFound.
func (r *Repository) UnitType(ctx context.Context, id int) (string, error) {
	var unitType string
	err := r.pool.QueryRow(ctx,
		`SELECT unit_type FROM units WHERE id = $1`, id).Scan(&unitType)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", apperr.NotFound("unit not found")
	}
	if err != nil {
		return "", apperr.Internal("get unit type", err)
	}
	return unitType, nil
}

// Create inserts a presentation, recalculates the recipes whose costs depend
// on the ingredient (a new offer can change the chosen presentation) and
// returns the persisted row — all in one transaction.
func (r *Repository) Create(ctx context.Context, in PresentationInput) (Presentation, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return Presentation{}, apperr.Internal("begin presentation create", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var id int
	err = tx.QueryRow(ctx,
		`INSERT INTO presentations
			(supplier_id, ingredient_id, unit_id, package_quantity, price)
		 VALUES ($1, $2, $3, $4, $5)
		 RETURNING id`,
		in.SupplierID, in.IngredientID, in.UnitID, in.PackageQuantity, in.Price).
		Scan(&id)
	if db.IsForeignKeyViolation(err) {
		return Presentation{}, apperr.Invalid("supplier, ingredient or unit not found")
	}
	if err != nil {
		return Presentation{}, apperr.Internal("create presentation", err)
	}

	if err := recalculateForIngredients(ctx, tx, []int{in.IngredientID}); err != nil {
		return Presentation{}, err
	}

	item, err := scanItem(tx.QueryRow(ctx,
		`SELECT `+itemColumns+itemFrom+` WHERE pr.id = $1`, id))
	if err != nil {
		return Presentation{}, apperr.Internal("read created presentation", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return Presentation{}, apperr.Internal("commit presentation create", err)
	}
	return item, nil
}

// Update applies the SET clause built from patch (already validated by the
// service) and returns the resulting row. A price, size, unit or
// ingredient change can change which presentation recipe lines choose, so
// the affected recipes are recalculated before the commit.
func (r *Repository) Update(ctx context.Context, id int, patch PresentationPatch) (Presentation, error) {
	set := make([]string, 0, 5)
	args := make([]any, 0, 6)

	if v := patch.SupplierID; v != nil {
		args = append(args, *v)
		set = append(set, fmt.Sprintf("supplier_id = $%d", len(args)))
	}
	if v := patch.IngredientID; v != nil {
		args = append(args, *v)
		set = append(set, fmt.Sprintf("ingredient_id = $%d", len(args)))
	}
	if v := patch.PackageQuantity; v != nil {
		args = append(args, *v)
		set = append(set, fmt.Sprintf("package_quantity = $%d", len(args)))
	}
	if v := patch.UnitID; v != nil {
		args = append(args, *v)
		set = append(set, fmt.Sprintf("unit_id = $%d", len(args)))
	}
	if v := patch.Price; v != nil {
		args = append(args, *v)
		set = append(set, fmt.Sprintf("price = $%d", len(args)))
	}

	if len(set) == 0 {
		return Presentation{}, apperr.Invalid("no fields to update")
	}

	args = append(args, id)

	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return Presentation{}, apperr.Internal("begin presentation update", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var previousIngredientID int
	err = tx.QueryRow(ctx,
		`SELECT ingredient_id FROM presentations WHERE id = $1`, id).
		Scan(&previousIngredientID)
	if errors.Is(err, pgx.ErrNoRows) {
		return Presentation{}, apperr.NotFound("presentation not found")
	}
	if err != nil {
		return Presentation{}, apperr.Internal("read presentation ingredient", err)
	}

	query := fmt.Sprintf(`UPDATE presentations SET %s WHERE id = $%d
		RETURNING id, ingredient_id`, strings.Join(set, ", "), len(args))

	var updatedID, ingredientID int
	err = tx.QueryRow(ctx, query, args...).Scan(&updatedID, &ingredientID)
	if db.IsForeignKeyViolation(err) {
		return Presentation{}, apperr.Invalid("supplier, ingredient or unit not found")
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return Presentation{}, apperr.NotFound("presentation not found")
	}
	if err != nil {
		return Presentation{}, apperr.Internal("update presentation", err)
	}

	item, err := scanItem(tx.QueryRow(ctx,
		`SELECT `+itemColumns+itemFrom+` WHERE pr.id = $1`, updatedID))
	if err != nil {
		return Presentation{}, apperr.Internal("read updated presentation", err)
	}

	if patch.Price != nil || patch.PackageQuantity != nil ||
		patch.UnitID != nil || patch.IngredientID != nil {
		affected := []int{previousIngredientID}
		if ingredientID != previousIngredientID {
			affected = append(affected, ingredientID)
		}
		if err := recalculateForIngredients(ctx, tx, affected); err != nil {
			return Presentation{}, err
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return Presentation{}, apperr.Internal("commit presentation update", err)
	}
	return item, nil
}

// Delete removes a presentation. Removing an offer can change which
// presentation recipe lines choose, so affected recipes are recalculated
// before the commit.
func (r *Repository) Delete(ctx context.Context, id int) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return apperr.Internal("begin presentation delete", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var ingredientID int
	err = tx.QueryRow(ctx,
		`SELECT ingredient_id FROM presentations WHERE id = $1`, id).
		Scan(&ingredientID)
	if errors.Is(err, pgx.ErrNoRows) {
		return apperr.NotFound("presentation not found")
	}
	if err != nil {
		return apperr.Internal("read presentation ingredient", err)
	}

	if _, err := tx.Exec(ctx, `DELETE FROM presentations WHERE id = $1`, id); err != nil {
		return apperr.Internal("delete presentation", err)
	}

	if err := recalculateForIngredients(ctx, tx, []int{ingredientID}); err != nil {
		return err
	}

	if err := tx.Commit(ctx); err != nil {
		return apperr.Internal("commit presentation delete", err)
	}
	return nil
}

// recalculateForIngredients refreshes the recipes that use any of the given
// ingredients. cost.RecalculateFromSeeds expands them to their ancestors.
func recalculateForIngredients(ctx context.Context, tx pgx.Tx, ingredientIDs []int) error {
	seeds, err := recipeSeedsByIngredients(ctx, tx, ingredientIDs)
	if err != nil {
		return err
	}
	if err := cost.RecalculateFromSeeds(ctx, tx, seeds); err != nil {
		return apperr.Internal("recalculate recipe totals", err)
	}
	return nil
}

// recipeSeedsByIngredients returns the recipes whose direct cost depends on
// any of the given ingredients.
func recipeSeedsByIngredients(ctx context.Context, tx pgx.Tx, ingredientIDs []int) ([]int, error) {
	rows, err := tx.Query(ctx,
		`SELECT DISTINCT recipe_id
		 FROM recipe_ingredients
		 WHERE ingredient_id = ANY($1::int[])`, ingredientIDs)
	if err != nil {
		return nil, apperr.Internal("find recipes using ingredients", err)
	}
	defer rows.Close()

	ids := make([]int, 0)
	for rows.Next() {
		var id int
		if err := rows.Scan(&id); err != nil {
			return nil, apperr.Internal("scan recipe using ingredient", err)
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		return nil, apperr.Internal("iterate recipes using ingredients", err)
	}
	return ids, nil
}

func scanItem(row rowScanner) (Presentation, error) {
	var item Presentation
	err := row.Scan(
		&item.ID, &item.SupplierID, &item.Supplier.ID, &item.Supplier.Name,
		&item.IngredientID, &item.Ingredient.ID, &item.Ingredient.Name,
		&item.PackageQuantity,
		&item.UnitID, &item.Unit.ID, &item.Unit.Name, &item.Unit.Abbreviation,
		&item.Unit.UnitType, &item.Unit.BaseMultiplier,
		&item.Price, &item.PricePerBaseUnit,
	)
	return item, err
}
