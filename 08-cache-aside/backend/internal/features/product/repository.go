package product

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"cache-aside/internal/platform/apperr"
	"cache-aside/internal/platform/db"
)

// columns is reused by every SELECT/RETURNING to keep scans in sync.
const columns = "id, code, name, price"

// searchLimit caps the rows a name search ("like") may return: a
// substring match can hit many rows, so the result stays bounded. It is
// interpolated into the SQL (never bound as a parameter), so it must stay
// an untyped integer constant.
const searchLimit = 20

// Repository reads and writes the products table. It is the only file of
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

// List returns the products matching f, ordered by id.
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

	query := `SELECT ` + columns + ` FROM products`
	if len(where) > 0 {
		query += " WHERE " + strings.Join(where, " AND ")
	}
	query += " ORDER BY id" + limit

	rows, err := r.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, apperr.Internal("list products", err)
	}
	defer rows.Close()

	products := make([]Product, 0) // [] instead of null in JSON
	for rows.Next() {
		var p Product
		if err := rows.Scan(&p.ID, &p.Code, &p.Name, &p.Price); err != nil {
			return nil, apperr.Internal("scan product", err)
		}
		products = append(products, p)
	}
	if err := rows.Err(); err != nil {
		return nil, apperr.Internal("iterate products", err)
	}
	return products, nil
}

// Get returns one product by id, or a KindNotFound error.
func (r *Repository) Get(ctx context.Context, id int) (Product, error) {
	var p Product
	err := r.pool.QueryRow(ctx,
		`SELECT `+columns+` FROM products WHERE id = $1`, id).
		Scan(&p.ID, &p.Code, &p.Name, &p.Price)
	if errors.Is(err, pgx.ErrNoRows) {
		return Product{}, apperr.NotFound("product not found")
	}
	if err != nil {
		return Product{}, apperr.Internal("get product", err)
	}
	return p, nil
}

// NameTaken reports whether another product already uses this name
// (case-insensitive), so the service can answer 409. excludeID skips the
// product being updated (a PATCH may keep its own name). The check lives
// here because the unique index that used to back it (products_name_lower_key)
// is no longer created by any migration.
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

// Create inserts a product and returns the persisted row (numeric rounding
// included). When Code is empty the database generates it from the
// sequence; when it is present the sequence is then moved past it so the
// next generated code cannot collide.
func (r *Repository) Create(ctx context.Context, in Product) (Product, error) {
	p := in
	explicitCode := in.Code != ""

	insert := `INSERT INTO products (name, price) VALUES ($1, $2)
		 RETURNING ` + columns
	args := []any{in.Name, in.Price}
	if explicitCode {
		insert = `INSERT INTO products (code, name, price) VALUES ($1, $2, $3)
		 RETURNING ` + columns
		args = []any{in.Code, in.Name, in.Price}
	}

	err := r.pool.QueryRow(ctx, insert, args...).
		Scan(&p.ID, &p.Code, &p.Name, &p.Price)
	if constraint, ok := db.IsUniqueViolation(err); ok {
		return Product{}, apperr.Conflict(conflictMessage(constraint))
	}
	if err != nil {
		return Product{}, apperr.Internal("create product", err)
	}
	if explicitCode {
		r.keepSequenceAhead(ctx, p.Code)
	}
	return p, nil
}

// Update applies the SET clause built from patch (already validated by the
// service) and returns the resulting row.
func (r *Repository) Update(ctx context.Context, id int, patch ProductPatch) (Product, error) {
	set := make([]string, 0, 3)
	args := make([]any, 0, 4)

	if v := patch.Name; v != nil {
		args = append(args, *v)
		set = append(set, fmt.Sprintf("name = $%d", len(args)))
	}
	if v := patch.Price; v != nil {
		args = append(args, *v)
		set = append(set, fmt.Sprintf("price = $%d", len(args)))
	}
	if v := patch.Code; v != nil {
		args = append(args, *v)
		set = append(set, fmt.Sprintf("code = $%d", len(args)))
	}

	args = append(args, id)
	query := fmt.Sprintf(`UPDATE products SET %s WHERE id = $%d RETURNING %s`,
		strings.Join(set, ", "), len(args), columns)

	var p Product
	err := r.pool.QueryRow(ctx, query, args...).
		Scan(&p.ID, &p.Code, &p.Name, &p.Price)
	if constraint, ok := db.IsUniqueViolation(err); ok {
		return Product{}, apperr.Conflict(conflictMessage(constraint))
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return Product{}, apperr.NotFound("product not found")
	}
	if err != nil {
		return Product{}, apperr.Internal("update product", err)
	}
	if patch.Code != nil {
		r.keepSequenceAhead(ctx, *patch.Code)
	}
	return p, nil
}

// Delete removes a product. A product still referenced by sale items is a
// KindConflict, an id nobody has is a KindNotFound.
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

// keepSequenceAhead moves the fallback sequence past a manually entered
// code (best effort) so the next generated code cannot collide with it.
func (r *Repository) keepSequenceAhead(ctx context.Context, code string) {
	n, err := strconv.ParseInt(code, 10, 64)
	if err != nil {
		return // too big for int64: the sequence can never reach it
	}
	_, _ = r.pool.Exec(ctx,
		`SELECT setval('products_code_seq', GREATEST((SELECT last_value FROM products_code_seq), $1))`,
		n)
}

// conflictMessage translates a violated unique constraint into the message
// of the 409 answer.
func conflictMessage(constraint string) string {
	if constraint == "products_name_lower_key" {
		return "name already exists"
	}
	return "code already exists"
}
