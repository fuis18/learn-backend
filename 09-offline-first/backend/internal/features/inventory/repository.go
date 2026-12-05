package inventory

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

// itemColumns and itemFrom are reused by every SELECT/RETURNING to keep
// scans in sync. Reads always join ingredients and the ingredient's unit
// so the response carries the labels the frontend needs: the unit of the
// quantity/unit pair is the ingredient's own unit.
const itemColumns = `i.id, i.name,
        i.ingredient_id, ing.id, ing.name,
        i.quantity,
        ing.unit_id, u.id, u.name, u.abbreviation, u.unit_type, u.base_multiplier`

const itemFrom = ` FROM inventory i
        JOIN ingredients ing ON ing.id = i.ingredient_id
        JOIN units u ON u.id = ing.unit_id`

// searchLimit caps the rows a name search ("like") may return: a substring
// match can hit many rows, so the result stays bounded. It is interpolated
// into the SQL (never bound as a parameter), so it must stay an untyped
// integer constant.
const searchLimit = 20

// rowScanner is the small part of pgx.Row/pgx.Rows the helpers need.
type rowScanner interface {
	Scan(dest ...any) error
}

// Repository reads and writes the inventory (stock) table and answers the
// supplier quote by reading the presentations table. It is the only file of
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

// List returns the stock rows matching f, ordered by id. When f.Like is
// set it returns only the rows whose name contains it (case-insensitive),
// capped at searchLimit rows.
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
// (case-insensitively), so the service can answer 409. excludeID skips the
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

// Create inserts a stock row and returns the persisted row.
func (r *Repository) Create(ctx context.Context, in InventoryInput) (Inventory, error) {
	var id int
	err := r.pool.QueryRow(ctx,
		`INSERT INTO inventory (name, ingredient_id, quantity)
		 VALUES ($1, $2, $3)
		 RETURNING id`,
		in.Name, in.IngredientID, in.Quantity).
		Scan(&id)
	if constraint, ok := db.IsUniqueViolation(err); ok {
		return Inventory{}, apperr.Conflict(conflictMessage(constraint))
	}
	if db.IsForeignKeyViolation(err) {
		return Inventory{}, apperr.Invalid("ingredient not found")
	}
	if err != nil {
		return Inventory{}, apperr.Internal("create inventory item", err)
	}
	return r.Get(ctx, id)
}

// Update applies the SET clause built from patch (already validated by the
// service) and returns the resulting row.
func (r *Repository) Update(ctx context.Context, id int, patch InventoryPatch) (Inventory, error) {
	set := make([]string, 0, 3)
	args := make([]any, 0, 4)

	if v := patch.Name; v != nil {
		args = append(args, *v)
		set = append(set, fmt.Sprintf("name = $%d", len(args)))
	}
	if v := patch.IngredientID; v != nil {
		args = append(args, *v)
		set = append(set, fmt.Sprintf("ingredient_id = $%d", len(args)))
	}
	if v := patch.Quantity; v != nil {
		args = append(args, *v)
		set = append(set, fmt.Sprintf("quantity = $%d", len(args)))
	}

	if len(set) == 0 {
		return Inventory{}, apperr.Invalid("no fields to update")
	}

	args = append(args, id)
	query := fmt.Sprintf(`UPDATE inventory SET %s WHERE id = $%d RETURNING id`,
		strings.Join(set, ", "), len(args))

	var updatedID int
	err := r.pool.QueryRow(ctx, query, args...).Scan(&updatedID)
	if constraint, ok := db.IsUniqueViolation(err); ok {
		return Inventory{}, apperr.Conflict(conflictMessage(constraint))
	}
	if db.IsForeignKeyViolation(err) {
		return Inventory{}, apperr.Invalid("ingredient not found")
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return Inventory{}, apperr.NotFound("inventory item not found")
	}
	if err != nil {
		return Inventory{}, apperr.Internal("update inventory item", err)
	}
	return r.Get(ctx, updatedID)
}

// AddStock adds an amount (already converted to the ingredient's unit by
// the service) to the accumulated stock and returns the updated row.
func (r *Repository) AddStock(ctx context.Context, id int, amount float64) (Inventory, error) {
	var updatedID int
	err := r.pool.QueryRow(ctx,
		`UPDATE inventory SET quantity = quantity + $2 WHERE id = $1 RETURNING id`,
		id, amount).Scan(&updatedID)
	if errors.Is(err, pgx.ErrNoRows) {
		return Inventory{}, apperr.NotFound("inventory item not found")
	}
	if err != nil {
		return Inventory{}, apperr.Internal("add inventory stock", err)
	}
	return r.Get(ctx, updatedID)
}

// Delete removes a stock row.
func (r *Repository) Delete(ctx context.Context, id int) error {
	tag, err := r.pool.Exec(ctx, `DELETE FROM inventory WHERE id = $1`, id)
	if err != nil {
		return apperr.Internal("delete inventory item", err)
	}
	if tag.RowsAffected() == 0 {
		return apperr.NotFound("inventory item not found")
	}
	return nil
}

// Unit returns the full unit row with the given id, or KindNotFound. The
// service uses it to convert stock additions between compatible units.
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

// Ingredient returns the ingredient row (name plus its own unit) or
// KindNotFound. The service uses it to resolve the unit every quantity is
// converted into.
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

// Quote returns every presentation of the ingredient whose unit type
// matches the given one, with the raw data of buying neededBase: the
// packages it would take, the package size in base units and the package
// price. The service turns those rows into scored candidates.
func (r *Repository) Quote(ctx context.Context, ingredientID int, unitType string, neededBase float64) ([]QuoteCandidate, error) {
	rows, err := r.pool.Query(ctx,
		`SELECT
			pr.id, s.id, s.name,
			pr.package_quantity, pu.abbreviation,
			pr.price,
			CEIL($1 / NULLIF(pr.package_quantity * pu.base_multiplier, 0))::integer,
			pr.package_quantity * pu.base_multiplier
		 FROM presentations pr
		 JOIN suppliers s ON s.id = pr.supplier_id
		 JOIN units pu ON pu.id = pr.unit_id
		 WHERE pr.ingredient_id = $2
			AND pu.unit_type = $3
			AND pr.package_quantity > 0
			AND pu.base_multiplier > 0
		 ORDER BY pr.id`, neededBase, ingredientID, unitType)
	if err != nil {
		return nil, apperr.Internal("quote presentations", err)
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
			return nil, apperr.Internal("scan quote presentation", err)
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
		return nil, apperr.Internal("iterate quote presentations", err)
	}
	return candidates, nil
}

func scanItem(row rowScanner) (Inventory, error) {
	var item Inventory
	err := row.Scan(
		&item.ID, &item.Name,
		&item.IngredientID, &item.Ingredient.ID, &item.Ingredient.Name,
		&item.Quantity,
		&item.UnitID, &item.Unit.ID, &item.Unit.Name, &item.Unit.Abbreviation,
		&item.Unit.UnitType, &item.Unit.BaseMultiplier,
	)
	return item, err
}

// conflictMessage translates a violated unique constraint into the message
// of the 409 answer.
func conflictMessage(constraint string) string {
	if constraint == "inventory_name_lower_key" {
		return "name already exists"
	}
	return "inventory item already exists"
}
