package product

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"

	"cache-aside/internal/platform/apperr"
	"cache-aside/internal/platform/db"
	"cache-aside/internal/platform/price"
)

// columns is the product header. Price is part of it: it is the cached cost
// of the items, refreshed by package price on every write that can change it.
const columns = "id, code, name, price, stock"

// searchLimit caps the rows a name search ("like") may return: a substring
// match can hit many rows, so the result stays bounded. It is interpolated
// into the SQL (never bound as a parameter), so it must stay an untyped
// integer constant.
const searchLimit = 20

// rowScanner is the small part of pgx.Row/pgx.Rows the helpers need.
type rowScanner interface {
	Scan(dest ...any) error
}

// Repository reads and writes the products table and its bundle lines. It is
// the only file of the slice that knows pgx, SQL and PostgreSQL error codes,
// and it never sees net/http.
type Repository struct {
	pool db.PgxPool
}

// NewRepository binds the repository to the shared connection pool.
func NewRepository(pool db.PgxPool) *Repository {
	return &Repository{pool: pool}
}

// List returns the products matching f, ordered by id, each with its cached
// price and its items.
func (r *Repository) List(ctx context.Context, f ListFilter) ([]Product, error) {
	where := make([]string, 0, 3)
	args := make([]any, 0, 3)
	limit := ""

	if f.Code != "" {
		args = append(args, f.Code)
		where = append(where, fmt.Sprintf("code = $%d", len(args)))
	}
	if f.Name != "" {
		args = append(args, f.Name)
		where = append(where, fmt.Sprintf("lower(name) = lower($%d)", len(args)))
	}
	if f.Like != "" {
		// Escape LIKE wildcards so user input matches literally.
		escaped := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(f.Like)
		args = append(args, "%"+escaped+"%")
		where = append(where, fmt.Sprintf("name ILIKE $%d", len(args)))
		limit = fmt.Sprintf(" LIMIT %d", searchLimit)
	}

	query := fmt.Sprintf(`SELECT %s FROM products p`, columns)
	if len(where) > 0 {
		query += " WHERE " + strings.Join(where, " AND ")
	}
	query += ` ORDER BY id` + limit

	rows, err := r.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, apperr.Internal("list products", err)
	}
	defer rows.Close()

	products := make([]Product, 0) // [] instead of null in JSON
	ids := make([]int, 0)
	for rows.Next() {
		var p Product
		if err := rows.Scan(&p.ID, &p.Code, &p.Name, &p.Price, &p.Stock); err != nil {
			return nil, apperr.Internal("scan product", err)
		}
		products = append(products, p)
		ids = append(ids, p.ID)
	}
	if err := rows.Err(); err != nil {
		return nil, apperr.Internal("iterate products", err)
	}

	if len(products) == 0 {
		return products, nil
	}

	items, err := r.itemsByProduct(ctx, ids)
	if err != nil {
		return nil, err
	}
	for i := range products {
		products[i].Items = nonNilItems(items[products[i].ID])
	}
	return products, nil
}

// Get returns one product by id, or a KindNotFound error.
func (r *Repository) Get(ctx context.Context, id int) (Product, error) {
	var p Product
	err := r.pool.QueryRow(ctx,
		fmt.Sprintf(`SELECT %s FROM products p WHERE p.id = $1`, columns), id).
		Scan(&p.ID, &p.Code, &p.Name, &p.Price, &p.Stock)
	if errors.Is(err, pgx.ErrNoRows) {
		return Product{}, apperr.NotFound("product not found")
	}
	if err != nil {
		return Product{}, apperr.Internal("get product", err)
	}

	items, err := r.itemsByProduct(ctx, []int{id})
	if err != nil {
		return Product{}, err
	}
	p.Items = nonNilItems(items[id])
	return p, nil
}

// NameTaken reports whether another product already uses this name
// (case-insensitive), so the service can answer 409. excludeID skips the
// product being updated (a PATCH may keep its own name).
func (r *Repository) NameTaken(ctx context.Context, name string, excludeID *int) (bool, error) {
	query := `SELECT EXISTS(SELECT 1 FROM products WHERE lower(name) = lower($1)`
	args := []any{name}
	if excludeID != nil {
		query += ` AND id <> $2`
		args = append(args, *excludeID)
	}
	query += `)`

	var taken bool
	if err := r.pool.QueryRow(ctx, query, args...).Scan(&taken); err != nil {
		return false, apperr.Internal("check product name", err)
	}
	return taken, nil
}

// ExistingRecipeIDs returns which of the given recipe ids are stored, so the
// service can refuse a bundle that points at a missing recipe.
func (r *Repository) ExistingRecipeIDs(ctx context.Context, ids []int) (map[int]bool, error) {
	return r.existingIDs(ctx, "recipes", ids)
}

// ExistingIngredientIDs returns which of the given ingredient ids are stored.
func (r *Repository) ExistingIngredientIDs(ctx context.Context, ids []int) (map[int]bool, error) {
	return r.existingIDs(ctx, "ingredients", ids)
}

// UnitTypes returns the unit_type for each of the given unit ids.
func (r *Repository) UnitTypes(ctx context.Context, ids []int) (map[int]string, error) {
	out := make(map[int]string, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := r.pool.Query(ctx, `SELECT id, unit_type FROM units WHERE id = ANY($1::int[])`, ids)
	if err != nil {
		return nil, apperr.Internal("check units", err)
	}
	defer rows.Close()
	for rows.Next() {
		var id int
		var t string
		if err := rows.Scan(&id, &t); err != nil {
			return nil, apperr.Internal("scan unit", err)
		}
		out[id] = t
	}
	return out, rows.Err()
}

// IngredientUnitTypes returns the ingredient's unit type (via its base unit).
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
			return nil, apperr.Internal("scan ingredient unit", err)
		}
		out[id] = t
	}
	return out, rows.Err()
}

func (r *Repository) existingIDs(ctx context.Context, table string, ids []int) (map[int]bool, error) {
	existing := make(map[int]bool, len(ids))
	if len(ids) == 0 {
		return existing, nil
	}

	rows, err := r.pool.Query(ctx,
		fmt.Sprintf(`SELECT id FROM %s WHERE id = ANY($1::int[])`, table), ids)
	if err != nil {
		return nil, apperr.Internal("check "+table, err)
	}
	defer rows.Close()
	for rows.Next() {
		var id int
		if err := rows.Scan(&id); err != nil {
			return nil, apperr.Internal("scan "+table+" id", err)
		}
		existing[id] = true
	}
	if err := rows.Err(); err != nil {
		return nil, apperr.Internal("iterate "+table+" ids", err)
	}
	return existing, nil
}

// Create inserts a product, its items and the code sequence side-effect in a
// single transaction, then reads the row back.
func (r *Repository) Create(ctx context.Context, in ProductInput) (Product, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return Product{}, apperr.Internal("begin product create", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	id, err := insertProduct(ctx, tx, in)
	if err != nil {
		return Product{}, err
	}
	if err := insertItems(ctx, tx, id, in.Items); err != nil {
		return Product{}, err
	}
	// The price cache is filled in the same transaction as the rows it
	// summarizes: no read ever aggregates the items.
	if err := price.RecalculateProducts(ctx, tx, []int{id}); err != nil {
		return Product{}, apperr.Internal("recalculate product price", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return Product{}, apperr.Internal("commit product create", err)
	}
	return r.Get(ctx, id)
}

// Update replaces the product name and its items in one transaction. Code is
// immutable: it is generated once and never changed.
func (r *Repository) Update(ctx context.Context, id int, in ProductUpdate) (Product, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return Product{}, apperr.Internal("begin product update", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var updatedID int
	err = tx.QueryRow(ctx,
		`UPDATE products SET name = $1 WHERE id = $2 RETURNING id`,
		in.Name, id).Scan(&updatedID)
	if constraint, ok := db.IsUniqueViolation(err); ok {
		return Product{}, apperr.Conflict(conflictMessage(constraint))
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return Product{}, apperr.NotFound("product not found")
	}
	if err != nil {
		return Product{}, apperr.Internal("update product", err)
	}

	if _, err := tx.Exec(ctx,
		`DELETE FROM product_items WHERE product_id = $1`, id); err != nil {
		return Product{}, apperr.Internal("replace product items", err)
	}
	if err := insertItems(ctx, tx, id, in.Items); err != nil {
		return Product{}, err
	}
	if err := price.RecalculateProducts(ctx, tx, []int{id}); err != nil {
		return Product{}, apperr.Internal("recalculate product price", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return Product{}, apperr.Internal("commit product update", err)
	}
	return r.Get(ctx, id)
}

// Delete removes a product. Its items go away with it (the foreign key
// cascades). A product still referenced by a sale is a KindConflict.
func (r *Repository) Delete(ctx context.Context, id int) error {
	tag, err := r.pool.Exec(ctx, `DELETE FROM products WHERE id = $1`, id)
	if db.IsForeignKeyViolation(err) {
		return apperr.Conflict("product has sales and cannot be deleted")
	}
	if err != nil {
		return apperr.Internal("delete product", err)
	}
	if tag.RowsAffected() == 0 {
		return apperr.NotFound("product not found")
	}
	return nil
}

// itemsByProduct loads every item of the given products in one query and
// groups them by product id. UnitPrice and LineTotal are computed in SQL so
// the service never recomputes them.
func (r *Repository) itemsByProduct(ctx context.Context, productIDs []int) (map[int][]ProductItem, error) {
	rows, err := r.pool.Query(ctx,
		`SELECT
			pi.product_id, pi.id, pi.line_type,
			COALESCE(pi.recipe_id, 0), COALESCE(r.name, ''),
			COALESCE(pi.ingredient_id, 0), COALESCE(ing.name, ''),
			pi.quantity,
			pi.unit_id, COALESCE(lu.abbreviation, ''),
			CASE
				WHEN pi.line_type = 'recipe' THEN COALESCE(r.total_price, 0) / NULLIF(r.serving_size, 0)
				WHEN pi.line_type = 'ingredient' THEN
					CASE WHEN lu.unit_type = iu.unit_type
					THEN COALESCE(iup.price_per_base_unit, 0) * lu.base_multiplier
					ELSE 0 END
			END AS unit_price,
			CASE
				WHEN pi.line_type = 'recipe' THEN COALESCE(r.total_price, 0) / NULLIF(r.serving_size, 0) * pi.quantity
				WHEN pi.line_type = 'ingredient' THEN
					CASE WHEN lu.unit_type = iu.unit_type
					THEN COALESCE(iup.price_per_base_unit, 0) * lu.base_multiplier * pi.quantity
					ELSE 0 END
			END AS line_total
		 FROM product_items pi
		 LEFT JOIN recipes r ON r.id = pi.recipe_id
		 LEFT JOIN units lu ON lu.id = pi.unit_id
		 LEFT JOIN ingredients ing ON ing.id = pi.ingredient_id
		 LEFT JOIN units iu ON iu.id = ing.unit_id
		 LEFT JOIN ingredient_unit_prices iup
		   ON iup.ingredient_id = ing.id AND iup.unit_type = iu.unit_type
		 WHERE pi.product_id = ANY($1::int[])
		 ORDER BY pi.product_id, pi.position`, productIDs)
	if err != nil {
		return nil, apperr.Internal("list product items", err)
	}
	defer rows.Close()

	grouped := make(map[int][]ProductItem)
	for rows.Next() {
		var productID int
		var item ProductItem
		if err := rows.Scan(
			&productID, &item.ID, &item.LineType,
			&item.RecipeID, &item.RecipeName,
			&item.IngredientID, &item.IngredientName,
			&item.Quantity, &item.UnitID, &item.UnitAbbreviation,
			&item.UnitPrice, &item.LineTotal,
		); err != nil {
			return nil, apperr.Internal("scan product item", err)
		}
		grouped[productID] = append(grouped[productID], item)
	}
	if err := rows.Err(); err != nil {
		return nil, apperr.Internal("iterate product items", err)
	}
	return grouped, nil
}

// insertProduct inserts the header row. When Code is empty the database
// generates it from the sequence; when present the sequence is moved past it
// so the next generated code cannot collide.
func insertProduct(ctx context.Context, tx pgx.Tx, in ProductInput) (int, error) {
	var id int
	var err error
	if in.Code != "" {
		err = tx.QueryRow(ctx,
			`INSERT INTO products (code, name) VALUES ($1, $2) RETURNING id`,
			in.Code, in.Name).Scan(&id)
	} else {
		err = tx.QueryRow(ctx,
			`INSERT INTO products (name) VALUES ($1) RETURNING id`,
			in.Name).Scan(&id)
	}
	if constraint, ok := db.IsUniqueViolation(err); ok {
		return 0, apperr.Conflict(conflictMessage(constraint))
	}
	if err != nil {
		return 0, apperr.Internal("create product", err)
	}
	if in.Code != "" {
		keepSequenceAhead(ctx, tx, in.Code)
	}
	return id, nil
}

// insertItems inserts every line of a bundle. Foreign key violations become
// 400 (the service pre-validates, but the database is the last line of
// defense).
func insertItems(ctx context.Context, tx pgx.Tx, productID int, items []ProductItemInput) error {
	for position, item := range items {
		var recipeID, ingredientID any
		if item.LineType == "recipe" {
			recipeID = item.RecipeID
		} else {
			ingredientID = item.IngredientID
		}

		_, err := tx.Exec(ctx,
			`INSERT INTO product_items
				(product_id, line_type, recipe_id, ingredient_id, quantity, unit_id, position)
			 VALUES ($1, $2, $3, $4, $5, $6, $7)`,
			productID, item.LineType, recipeID, ingredientID, item.Quantity, item.UnitID, position)
		if db.IsForeignKeyViolation(err) {
			return apperr.Invalid("item references a missing recipe or ingredient")
		}
		if err != nil {
			return apperr.Internal("insert product item", err)
		}
	}
	return nil
}

// keepSequenceAhead moves the fallback sequence past a manually entered code
// (best effort) so the next generated code cannot collide with it.
func keepSequenceAhead(ctx context.Context, tx pgx.Tx, code string) {
	n, err := strconv.ParseInt(code, 10, 64)
	if err != nil {
		return // too big for int64: the sequence can never reach it
	}
	_, _ = tx.Exec(ctx,
		`SELECT setval('products_code_seq', GREATEST((SELECT last_value FROM products_code_seq), $1))`,
		n)
}

// GetByCodes returns the products whose code is in codes, keyed by code.
func (r *Repository) GetByCodes(ctx context.Context, codes []string) (map[string]Product, error) {
	out := make(map[string]Product, len(codes))
	if len(codes) == 0 {
		return out, nil
	}
	rows, err := r.pool.Query(ctx,
		fmt.Sprintf(`SELECT %s FROM products p WHERE code = ANY($1::text[])`, columns), codes)
	if err != nil {
		return nil, apperr.Internal("list products by code", err)
	}
	defer rows.Close()
	ids := []int{}
	for rows.Next() {
		var p Product
		if err := rows.Scan(&p.ID, &p.Code, &p.Name, &p.Price, &p.Stock); err != nil {
			return nil, apperr.Internal("scan product", err)
		}
		out[p.Code] = p
		ids = append(ids, p.ID)
	}
	if err := rows.Err(); err != nil {
		return nil, apperr.Internal("iterate products by code", err)
	}
	if len(ids) > 0 {
		items, err := r.itemsByProduct(ctx, ids)
		if err != nil {
			return nil, err
		}
		for c, p := range out {
			p.Items = nonNilItems(items[p.ID])
			out[c] = p
		}
	}
	return out, nil
}

// NamesTaken returns the id of products using any of the given names.
func (r *Repository) NamesTaken(ctx context.Context, names []string) (map[string]int, error) {
	out := make(map[string]int, len(names))
	if len(names) == 0 {
		return out, nil
	}
	rows, err := r.pool.Query(ctx, `
		SELECT p.id, n.v
		FROM products p
		JOIN unnest($1::text[]) AS n(v) ON lower(p.name) = lower(n.v)
	`, names)
	if err != nil {
		return nil, apperr.Internal("check product names", err)
	}
	defer rows.Close()
	for rows.Next() {
		var id int
		var name string
		if err := rows.Scan(&id, &name); err != nil {
			return nil, apperr.Internal("scan product name", err)
		}
		out[name] = id
	}
	return out, rows.Err()
}

type importUpdate struct {
	ID    int
	Name  string
	Items []ProductItemInput
}

// BulkImport creates and updates products in a single transaction. Stock and
// price are derived (price recalculated, stock refreshed by trigger).
func (r *Repository) BulkImport(ctx context.Context, creates []ProductInput, updates []importUpdate) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return apperr.Internal("begin product import", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	createdIDs := make([]int, 0, len(creates))
	for _, in := range creates {
		id, err := insertProduct(ctx, tx, in)
		if err != nil {
			return err
		}
		if err := insertItems(ctx, tx, id, in.Items); err != nil {
			return err
		}
		createdIDs = append(createdIDs, id)
	}
	if err := price.RecalculateProducts(ctx, tx, createdIDs); err != nil {
		return apperr.Internal("recalculate product price", err)
	}

	updatedIDs := make([]int, 0, len(updates))
	for _, u := range updates {
		var updatedID int
		err := tx.QueryRow(ctx, `UPDATE products SET name = $1 WHERE id = $2 RETURNING id`, u.Name, u.ID).Scan(&updatedID)
		if constraint, ok := db.IsUniqueViolation(err); ok {
			return apperr.Conflict(conflictMessage(constraint))
		}
		if errors.Is(err, pgx.ErrNoRows) {
			return apperr.NotFound("product not found")
		}
		if err != nil {
			return apperr.Internal("update product", err)
		}
		if _, err := tx.Exec(ctx, `DELETE FROM product_items WHERE product_id = $1`, u.ID); err != nil {
			return apperr.Internal("replace product items", err)
		}
		if err := insertItems(ctx, tx, u.ID, u.Items); err != nil {
			return err
		}
		updatedIDs = append(updatedIDs, u.ID)
	}
	if err := price.RecalculateProducts(ctx, tx, updatedIDs); err != nil {
		return apperr.Internal("recalculate product price", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return apperr.Internal("commit product import", err)
	}
	return nil
}
func nonNilItems(in []ProductItem) []ProductItem {
	if in == nil {
		return []ProductItem{}
	}
	return in
}

// conflictMessage translates a violated unique constraint into the message of
// the 409 answer.
func conflictMessage(constraint string) string {
	if constraint == "products_code_key" {
		return "code already exists"
	}
	return "product already exists"
}
