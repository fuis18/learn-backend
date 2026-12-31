package inventory

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"

	"offline-first/internal/platform/apperr"
	"offline-first/internal/platform/cost"
	"offline-first/internal/platform/db"
	"offline-first/internal/platform/price"
)

// itemColumns and itemFrom are reused by every SELECT/RETURNING to keep
// scans in sync. Reads always join ingredients, suppliers and units so the
// response carries the labels the frontend needs. Name is derived in
// scanItem (a offer has no name of its own) and stock lives on the
// ingredient.
const itemColumns = `i.id, i.price,
	i.ingredient_id, ing.id, ing.name,
	i.supplier_id, s.id, s.name,
	i.package_quantity,
	i.unit_id, u.id, u.name, u.abbreviation, u.unit_type, u.base_multiplier`

const itemFrom = ` FROM inventory i
	JOIN ingredients ing ON ing.id = i.ingredient_id
	JOIN suppliers s ON s.id = i.supplier_id
	JOIN units u ON u.id = i.unit_id`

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
	pool db.PgxPool
}

// NewRepository binds the repository to the shared connection pool.
func NewRepository(pool db.PgxPool) *Repository {
	return &Repository{pool: pool}
}

// List returns the inventory offers matching f, ordered by id. When
// f.SupplierID is set only that supplier's offers come back; when
// f.IngredientID is set only that ingredient's offers come back; when f.Like
// is set it returns only the offers of an ingredient whose name contains
// it (case-insensitive), capped at searchLimit rows.
func (r *Repository) List(ctx context.Context, f ListFilter) ([]Inventory, error) {
	query := `SELECT ` + itemColumns + itemFrom
	args := make([]any, 0, 3)
	where := make([]string, 0, 3)
	limit := ""

	if f.SupplierID != 0 {
		args = append(args, f.SupplierID)
		where = append(where, fmt.Sprintf("i.supplier_id = $%d", len(args)))
	}
	if f.IngredientID != 0 {
		args = append(args, f.IngredientID)
		where = append(where, fmt.Sprintf("i.ingredient_id = $%d", len(args)))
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

// SupplierExists reports whether a supplier with that id is stored, so the
// service can answer 400 before the foreign key does.
func (r *Repository) SupplierExists(ctx context.Context, id int64) (bool, error) {
	var exists bool
	if err := r.pool.QueryRow(ctx,
		`SELECT EXISTS(SELECT 1 FROM suppliers WHERE id = $1)`, id).Scan(&exists); err != nil {
		return false, apperr.Internal("check supplier", err)
	}
	return exists, nil
}

// Create inserts an inventory offer and returns the persisted row.
// Adding a offer can change the ingredient's cheapest price, so the
// recipe and product caches are refreshed in the same transaction.
func (r *Repository) Create(ctx context.Context, in InventoryInput) (Inventory, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return Inventory{}, apperr.Internal("begin inventory create", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var id int
	err = tx.QueryRow(ctx,
		`INSERT INTO inventory
			(price, ingredient_id, supplier_id, package_quantity, unit_id)
		 VALUES ($1, $2, $3, $4, $5)
		 RETURNING id`,
		in.Price, in.IngredientID, in.SupplierID, in.PackageQuantity, in.UnitID).
		Scan(&id)
	if db.IsForeignKeyViolation(err) {
		return Inventory{}, apperr.Invalid("ingredient, supplier or unit not found")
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
// It runs in a transaction because a price, package, supplier or unit change
// alters the ingredient price and therefore every recipe and product that
// uses it: the cached totals are recalculated before the commit.
func (r *Repository) Update(ctx context.Context, id int, patch InventoryPatch) (Inventory, error) {
	set := make([]string, 0, 5)
	args := make([]any, 0, 6)

	if v := patch.Price; v != nil {
		args = append(args, *v)
		set = append(set, fmt.Sprintf("price = $%d", len(args)))
	}
	if v := patch.IngredientID; v != nil {
		args = append(args, *v)
		set = append(set, fmt.Sprintf("ingredient_id = $%d", len(args)))
	}
	if v := patch.SupplierID; v != nil {
		args = append(args, *v)
		set = append(set, fmt.Sprintf("supplier_id = $%d", len(args)))
	}
	if v := patch.PackageQuantity; v != nil {
		args = append(args, *v)
		set = append(set, fmt.Sprintf("package_quantity = $%d", len(args)))
	}
	if v := patch.UnitID; v != nil {
		args = append(args, *v)
		set = append(set, fmt.Sprintf("unit_id = $%d", len(args)))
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
	if db.IsForeignKeyViolation(err) {
		return Inventory{}, apperr.Invalid("ingredient, supplier or unit not found")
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

// Delete removes an inventory offer. Removing the cheapest offer can
// change the ingredient price, so affected recipes and products are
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

// Unit returns the full unit row with the given id, or KindNotFound. The
// service uses it to convert quoted quantities between compatible units.
func (r *Repository) Unit(ctx context.Context, id int) (UnitRef, error) {
	var u UnitRef
	err := r.pool.QueryRow(ctx,
		`SELECT id, name, abbreviation, unit_type, base_multiplier
		 FROM units WHERE id = $1`, id).
		Scan(&u.ID, &u.Name, &u.Abbreviation, &u.UnitType, &u.BaseMultiplier)
	if errors.Is(err, pgx.ErrNoRows) {
		return UnitRef{}, apperr.NotFound("unit not found")
	}
	if err != nil {
		return UnitRef{}, apperr.Internal("get unit", err)
	}
	return u, nil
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

// Ingredient returns the ingredient row (name plus its own unit) or
// KindNotFound. The quote uses it to speak the needed quantity in the
// ingredient's own unit.
func (r *Repository) Ingredient(ctx context.Context, id int) (IngredientRef, UnitRef, error) {
	var ref IngredientRef
	var u UnitRef
	err := r.pool.QueryRow(ctx,
		`SELECT ing.id, ing.name,
			u.id, u.name, u.abbreviation, u.unit_type, u.base_multiplier
		 FROM ingredients ing
		 JOIN units u ON u.id = ing.unit_id
		 WHERE ing.id = $1`, id).
		Scan(&ref.ID, &ref.Name,
			&u.ID, &u.Name, &u.Abbreviation, &u.UnitType, &u.BaseMultiplier)
	if errors.Is(err, pgx.ErrNoRows) {
		return IngredientRef{}, UnitRef{}, apperr.NotFound("ingredient not found")
	}
	if err != nil {
		return IngredientRef{}, UnitRef{}, apperr.Internal("get ingredient", err)
	}
	return ref, u, nil
}

// Quote returns every offer of the ingredient whose unit type matches the
// given one, with the raw data of buying neededBase: the packages it would
// take, the package size in base units and the package price. The service
// turns those rows into scored candidates.
func (r *Repository) Quote(ctx context.Context, ingredientID int, unitType string, neededBase float64) ([]QuoteCandidate, error) {
	rows, err := r.pool.Query(ctx,
		`SELECT
			i.id, s.id, s.name,
			i.package_quantity, pu.abbreviation,
			i.price,
			CEIL($1 / NULLIF(i.package_quantity * pu.base_multiplier, 0))::integer,
			i.package_quantity * pu.base_multiplier
		 FROM inventory i
		 JOIN suppliers s ON s.id = i.supplier_id
		 JOIN units pu ON pu.id = i.unit_id
		 WHERE i.ingredient_id = $2
			AND pu.unit_type = $3
			AND i.package_quantity > 0
			AND pu.base_multiplier > 0
		 ORDER BY i.id`, neededBase, ingredientID, unitType)
	if err != nil {
		return nil, apperr.Internal("quote inventory", err)
	}
	defer rows.Close()

	candidates := make([]QuoteCandidate, 0)
	for rows.Next() {
		var c QuoteCandidate
		var packages int
		var packageBase float64
		if err := rows.Scan(
			&c.ID, &c.Supplier.ID, &c.Supplier.Name,
			&c.PackageQuantity, &c.Unit, &c.Price,
			&packages, &packageBase,
		); err != nil {
			return nil, apperr.Internal("scan quote candidate", err)
		}
		c.Packages = packages
		c.Amount = packageBase * float64(packages)
		c.Total = float64(packages) * c.Price
		c.Leftover = c.Amount - neededBase
		c.LeftoverValue = c.Leftover * c.Price / c.PackageQuantity
		c.Score = c.Total + c.LeftoverValue
		candidates = append(candidates, c)
	}
	if err := rows.Err(); err != nil {
		return nil, apperr.Internal("iterate quote candidates", err)
	}
	return candidates, nil
}

// recalculateForIngredients refreshes the recipes and the products whose
// cached cost depends on any of the given ingredients. cost and price expand
// the recipe seeds to their ancestors on their own, so a product that points
// at a parent recipe is refreshed too.
func recalculateForIngredients(ctx context.Context, tx pgx.Tx, ingredientIDs []int) error {
	seeds, err := recipeSeedsByIngredients(ctx, tx, ingredientIDs)
	if err != nil {
		return err
	}
	if err := cost.RecalculateFromSeeds(ctx, tx, seeds); err != nil {
		return apperr.Internal("recalculate recipe totals", err)
	}
	if err := price.Recalculate(ctx, tx, ingredientIDs, seeds); err != nil {
		return apperr.Internal("recalculate product prices", err)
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
		return nil, apperr.Internal("iterate recipes using ingredient", err)
	}
	return ids, nil
}

func scanItem(row rowScanner) (Inventory, error) {
	var item Inventory
	err := row.Scan(
		&item.ID, &item.Price,
		&item.IngredientID, &item.Ingredient.ID, &item.Ingredient.Name,
		&item.SupplierID, &item.Supplier.ID, &item.Supplier.Name,
		&item.PackageQuantity,
		&item.UnitID, &item.Unit.ID, &item.Unit.Name, &item.Unit.Abbreviation,
		&item.Unit.UnitType, &item.Unit.BaseMultiplier,
	)
	if err != nil {
		return Inventory{}, err
	}
	// The offer has no name of its own: the label the UI and the
	// exports show is derived from the ingredient and the package.
	item.Name = offerName(item.Ingredient.Name, item.PackageQuantity, item.Unit.Abbreviation)
	return item, nil
}

// offerName renders "Rice — 5 kg" from the ingredient, the package
// amount and the package unit. The amount drops the trailing zeros the
// storage scale adds, so 5.0000 reads as 5.
func offerName(ingredient string, quantity float64, abbreviation string) string {
	amount := strconv.FormatFloat(quantity, 'f', -1, 64)
	return ingredient + " — " + amount + " " + abbreviation
}
