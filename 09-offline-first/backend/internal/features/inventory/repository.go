package inventory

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
// scans in sync. Reads always join ingredients and units so the response
// carries the labels the frontend needs; the supplier is LEFT JOINed
// because it is optional (NULL until linked).
const itemColumns = `i.id, i.name, i.price, i.stock,
	i.ingredient_id, ing.id, ing.name, i.package_quantity,
	i.unit_id, u.id, u.name, u.abbreviation, u.unit_type, u.base_multiplier,
	i.supplier_id, s.id, s.name`

const itemFrom = ` FROM inventory i
	JOIN ingredients ing ON ing.id = i.ingredient_id
	JOIN units u ON u.id = i.unit_id
	LEFT JOIN suppliers s ON s.id = i.supplier_id`

// searchLimit caps the rows a name search ("like") may return: a substring
// match can hit many rows, so the result stays bounded. It is interpolated
// into the SQL (never bound as a parameter), so it must stay an untyped
// integer constant.
const searchLimit = 20

// rowScanner is the small part of pgx.Row/pgx.Rows the helpers need.
type rowScanner interface {
	Scan(dest ...any) error
}

// Repository reads and writes the inventory table. It is the only file of
// the slice that knows pgx, SQL and PostgreSQL error codes, and it never
// sees net/http: everything it needs arrives as arguments, everything it
// produces comes back as a value or an *apperr.Error.
type Repository struct {
	pool *pgxpool.Pool
}

// NewRepository binds the repository to the shared connection pool.
func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{pool: pool}
}

// List returns the inventory presentations matching f, ordered by id. When
// f.Like is set it returns only the presentations whose name contains it
// (case-insensitive), capped at searchLimit rows.
func (r *Repository) List(ctx context.Context, f ListFilter) ([]Inventory, error) {
	query := `SELECT ` + itemColumns + itemFrom
	args := make([]any, 0, 1)
	limit := ""

	if f.Like != "" {
		// Escape LIKE wildcards so user input matches literally.
		escaped := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(f.Like)
		args = append(args, "%"+escaped+"%")
		query += fmt.Sprintf(" WHERE i.name ILIKE $%d", len(args))
		limit = fmt.Sprintf(" LIMIT %d", searchLimit)
	}
	query += ` ORDER BY i.id` + limit

	rows, err := r.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, apperr.Internal("list inventory", err)
	}
	defer rows.Close()

	items := make([]Inventory, 0) // [] instead of null in JSON
	for rows.Next() {
		item, err := scanItem(rows)
		if err != nil {
			return nil, apperr.Internal("scan inventory item", err)
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, apperr.Internal("iterate inventory", err)
	}
	return items, nil
}

// Get returns one inventory item by id, or a KindNotFound error.
func (r *Repository) Get(ctx context.Context, id int) (Inventory, error) {
	item, err := scanItem(r.pool.QueryRow(ctx,
		`SELECT `+itemColumns+itemFrom+` WHERE i.id = $1`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return Inventory{}, apperr.NotFound("inventory item not found")
	}
	if err != nil {
		return Inventory{}, apperr.Internal("get inventory item", err)
	}
	return item, nil
}

// NameTaken reports whether another inventory item already uses this name
// (case-insensitive), so the service can answer 409. excludeID skips the
// item being updated (a PATCH may keep its own name).
func (r *Repository) NameTaken(ctx context.Context, name string, excludeID *int) (bool, error) {
	query := `SELECT EXISTS(SELECT 1 FROM inventory WHERE lower(name) = lower($1)`
	args := []any{name}
	if excludeID != nil {
		query += ` AND id <> $2`
		args = append(args, *excludeID)
	}
	query += `)`

	var taken bool
	if err := r.pool.QueryRow(ctx, query, args...).Scan(&taken); err != nil {
		return false, apperr.Internal("check inventory name", err)
	}
	return taken, nil
}

// Create inserts an inventory presentation and returns the persisted row.
// Adding a presentation can change the ingredient's cheapest price, so the
// recipe cache is refreshed in the same transaction.
func (r *Repository) Create(ctx context.Context, in InventoryInput) (Inventory, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return Inventory{}, apperr.Internal("begin inventory create", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var id int
	err = tx.QueryRow(ctx,
		`INSERT INTO inventory
			(name, price, stock, ingredient_id, package_quantity, unit_id, supplier_id)
		 VALUES ($1, $2, $3, $4, $5, $6, $7)
		 RETURNING id`,
		in.Name, in.Price, in.Stock, in.IngredientID, in.PackageQuantity, in.UnitID,
		nullableSupplierID(in.SupplierID)).
		Scan(&id)
	if constraint, ok := db.IsUniqueViolation(err); ok {
		return Inventory{}, apperr.Conflict(conflictMessage(constraint))
	}
	if db.IsForeignKeyViolation(err) {
		return Inventory{}, apperr.Invalid("ingredient, unit or supplier not found")
	}
	if err != nil {
		return Inventory{}, apperr.Internal("create inventory item", err)
	}

	if err := recalculateForIngredients(ctx, tx, []int{in.IngredientID}); err != nil {
		return Inventory{}, err
	}

	item, err := scanItem(tx.QueryRow(ctx,
		`SELECT `+itemColumns+itemFrom+` WHERE i.id = $1`, id))
	if err != nil {
		return Inventory{}, apperr.Internal("read created inventory item", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return Inventory{}, apperr.Internal("commit inventory create", err)
	}
	return item, nil
}

// Update applies the SET clause built from patch (already validated by the
// service) and returns the resulting row.
//
// It runs in a transaction because a price, package or unit change alters the
// ingredient price and therefore every recipe that uses it: the cached recipe
// totals are recalculated before the commit.
func (r *Repository) Update(ctx context.Context, id int, patch InventoryPatch) (Inventory, error) {
	set := make([]string, 0, 7)
	args := make([]any, 0, 8)

	if v := patch.Name; v != nil {
		args = append(args, *v)
		set = append(set, fmt.Sprintf("name = $%d", len(args)))
	}
	if v := patch.Price; v != nil {
		args = append(args, *v)
		set = append(set, fmt.Sprintf("price = $%d", len(args)))
	}
	if v := patch.Stock; v != nil {
		args = append(args, *v)
		set = append(set, fmt.Sprintf("stock = $%d", len(args)))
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
	if v := patch.SupplierID; v != nil {
		// 0 clears the link; >0 sets it (validated to exist by the service).
		if *v == 0 {
			args = append(args, nil)
		} else {
			args = append(args, *v)
		}
		set = append(set, fmt.Sprintf("supplier_id = $%d", len(args)))
	}

	if len(set) == 0 {
		return Inventory{}, apperr.Invalid("no fields to update")
	}

	args = append(args, id)

	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return Inventory{}, apperr.Internal("begin inventory update", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var previousIngredientID int
	err = tx.QueryRow(ctx,
		`SELECT ingredient_id FROM inventory WHERE id = $1`, id).
		Scan(&previousIngredientID)
	if errors.Is(err, pgx.ErrNoRows) {
		return Inventory{}, apperr.NotFound("inventory item not found")
	}
	if err != nil {
		return Inventory{}, apperr.Internal("read inventory ingredient", err)
	}

	query := fmt.Sprintf(`UPDATE inventory SET %s WHERE id = $%d
		RETURNING id, ingredient_id`, strings.Join(set, ", "), len(args))

	var updatedID, ingredientID int
	err = tx.QueryRow(ctx, query, args...).Scan(&updatedID, &ingredientID)
	if constraint, ok := db.IsUniqueViolation(err); ok {
		return Inventory{}, apperr.Conflict(conflictMessage(constraint))
	}
	if db.IsForeignKeyViolation(err) {
		return Inventory{}, apperr.Invalid("ingredient, unit or supplier not found")
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return Inventory{}, apperr.NotFound("inventory item not found")
	}
	if err != nil {
		return Inventory{}, apperr.Internal("update inventory item", err)
	}

	item, err := scanItem(tx.QueryRow(ctx,
		`SELECT `+itemColumns+itemFrom+` WHERE i.id = $1`, updatedID))
	if err != nil {
		return Inventory{}, apperr.Internal("read updated inventory item", err)
	}

	if patch.Price != nil || patch.PackageQuantity != nil ||
		patch.UnitID != nil || patch.IngredientID != nil {
		affected := []int{previousIngredientID}
		if ingredientID != previousIngredientID {
			affected = append(affected, ingredientID)
		}
		if err := recalculateForIngredients(ctx, tx, affected); err != nil {
			return Inventory{}, err
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return Inventory{}, apperr.Internal("commit inventory update", err)
	}
	return item, nil
}

// Delete removes an inventory presentation. Removing the cheapest
// presentation can change the ingredient price, so affected recipes are
// recalculated before the commit.
func (r *Repository) Delete(ctx context.Context, id int) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return apperr.Internal("begin inventory delete", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var ingredientID int
	err = tx.QueryRow(ctx,
		`SELECT ingredient_id FROM inventory WHERE id = $1`, id).
		Scan(&ingredientID)
	if errors.Is(err, pgx.ErrNoRows) {
		return apperr.NotFound("inventory item not found")
	}
	if err != nil {
		return apperr.Internal("read inventory ingredient", err)
	}

	if _, err := tx.Exec(ctx, `DELETE FROM inventory WHERE id = $1`, id); err != nil {
		return apperr.Internal("delete inventory item", err)
	}

	if err := recalculateForIngredients(ctx, tx, []int{ingredientID}); err != nil {
		return err
	}

	if err := tx.Commit(ctx); err != nil {
		return apperr.Internal("commit inventory delete", err)
	}
	return nil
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

// IngredientUnit returns the default unit and unit_type of an ingredient.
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

// nullableSupplierID turns a missing/zero supplier reference into SQL NULL
// (no link) so the INSERT binds a typed parameter.
func nullableSupplierID(id *int64) any {
	if id == nil || *id == 0 {
		return nil
	}
	return *id
}

func scanItem(row rowScanner) (Inventory, error) {
	var item Inventory
	var supplierID, joinedID *int64
	var joinedName *string
	err := row.Scan(
		&item.ID, &item.Name, &item.Price, &item.Stock,
		&item.IngredientID, &item.Ingredient.ID, &item.Ingredient.Name,
		&item.PackageQuantity,
		&item.UnitID, &item.Unit.ID, &item.Unit.Name, &item.Unit.Abbreviation,
		&item.Unit.UnitType, &item.Unit.BaseMultiplier,
		&supplierID, &joinedID, &joinedName,
	)
	if err != nil {
		return item, err
	}
	item.SupplierID = supplierID
	if supplierID != nil && joinedID != nil && joinedName != nil {
		item.Supplier = &SupplierRef{ID: *joinedID, Name: *joinedName}
	}
	return item, nil
}

// conflictMessage translates a violated unique constraint into the message
// of the 409 answer.
func conflictMessage(constraint string) string {
	if constraint == "inventory_name_lower_key" {
		return "name already exists"
	}
	return "inventory item already exists"
}
