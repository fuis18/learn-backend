package product

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"auth/internal/platform/apperr"
	"auth/internal/platform/db"
)

// columns is reused by every SELECT/RETURNING to keep scans in sync.
const columns = "id, code, name, price, stock"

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
	pool db.PgxPool
}

// NewRepository binds the repository to the shared connection pool.
func NewRepository(pool db.PgxPool) *Repository {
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
		if err := rows.Scan(&p.ID, &p.Code, &p.Name, &p.Price, &p.Stock); err != nil {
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
		Scan(&p.ID, &p.Code, &p.Name, &p.Price, &p.Stock)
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

// GetByCodes returns the products whose code is in codes, keyed by code.
// It is one query instead of one lookup per imported row; an empty slice
// means nothing to look up and costs no round trip.
func (r *Repository) GetByCodes(ctx context.Context, codes []string) (map[string]Product, error) {
	if len(codes) == 0 {
		return map[string]Product{}, nil
	}
	rows, err := r.pool.Query(ctx,
		`SELECT `+columns+` FROM products WHERE code = ANY($1::text[])`, codes)
	if err != nil {
		return nil, apperr.Internal("check product codes", err)
	}
	defer rows.Close()

	byCode := make(map[string]Product, len(codes))
	for rows.Next() {
		var p Product
		if err := rows.Scan(&p.ID, &p.Code, &p.Name, &p.Price, &p.Stock); err != nil {
			return nil, apperr.Internal("scan product", err)
		}
		byCode[p.Code] = p
	}
	if err := rows.Err(); err != nil {
		return nil, apperr.Internal("iterate product codes", err)
	}
	return byCode, nil
}

// NamesTaken returns, for every name in names, the id of the product that
// already uses it (case-insensitive). The comparison happens in SQL on
// both sides (lower(p.name) = lower(n.v)) and the map is keyed by the name
// exactly as sent, so the service looks rows up without lowering anything
// itself. A name nobody uses is simply absent from the map.
func (r *Repository) NamesTaken(ctx context.Context, names []string) (map[string]int, error) {
	if len(names) == 0 {
		return map[string]int{}, nil
	}
	rows, err := r.pool.Query(ctx,
		`SELECT p.id, n.v FROM products p
		 JOIN unnest($1::text[]) AS n(v) ON lower(p.name) = lower(n.v)`, names)
	if err != nil {
		return nil, apperr.Internal("check product names", err)
	}
	defer rows.Close()

	taken := make(map[string]int, len(names))
	for rows.Next() {
		var id int
		var name string
		if err := rows.Scan(&id, &name); err != nil {
			return nil, apperr.Internal("scan product name", err)
		}
		taken[name] = id
	}
	if err := rows.Err(); err != nil {
		return nil, apperr.Internal("iterate product names", err)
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

	insert := `INSERT INTO products (name, price, stock) VALUES ($1, $2, $3)
		 RETURNING ` + columns
	args := []any{in.Name, in.Price, in.Stock}
	if explicitCode {
		insert = `INSERT INTO products (code, name, price, stock) VALUES ($1, $2, $3, $4)
		 RETURNING ` + columns
		args = []any{in.Code, in.Name, in.Price, in.Stock}
	}

	err := r.pool.QueryRow(ctx, insert, args...).
		Scan(&p.ID, &p.Code, &p.Name, &p.Price, &p.Stock)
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

// importUpdate is one row of the bulk UPDATE of an import: the target row
// plus the fields the file changes. Stock nil keeps the stored value.
type importUpdate struct {
	ID    int
	Name  string
	Price float64
	Stock *int
}

// BulkImport writes every create and every update of one import in a
// single transaction: a half-imported file must never be visible. The
// rows arrive already validated and diffed by the service, so this method
// only turns them into two statements — one multi-row INSERT per code
// variant and one multi-row UPDATE … FROM VALUES — plus a single
// sequence fix-up, and commits.
func (r *Repository) BulkImport(ctx context.Context, creates []Product, updates []importUpdate) error {
	if len(creates) == 0 && len(updates) == 0 {
		return nil
	}
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return apperr.Internal("begin import tx", err)
	}
	// Rollback after Commit answers ErrTxClosed, which is ignored here.
	defer func() { _ = tx.Rollback(ctx) }()

	withCode := make([]Product, 0, len(creates))
	withoutCode := make([]Product, 0, len(creates))
	for _, p := range creates {
		if p.Code != "" {
			withCode = append(withCode, p)
		} else {
			withoutCode = append(withoutCode, p)
		}
	}

	// Move the fallback sequence past the biggest explicit code first:
	// rows without a code are generated below, and they must not land on
	// a code this same batch is about to insert. The setval runs inside
	// the transaction, so a failed import leaves the sequence alone.
	if max, ok := maxCode(withCode); ok {
		setSequenceAhead(ctx, tx, strconv.FormatInt(max, 10))
	}

	for _, batch := range []struct {
		rows []Product
		code bool
	}{{withCode, true}, {withoutCode, false}} {
		if len(batch.rows) == 0 {
			continue
		}
		query, args := insertValues(batch.rows, batch.code)
		tag, err := tx.Exec(ctx, query, args...)
		if constraint, ok := db.IsUniqueViolation(err); ok {
			return apperr.Conflict(conflictMessage(constraint))
		}
		if err != nil {
			return apperr.Internal("bulk create products", err)
		}
		if int(tag.RowsAffected()) != len(batch.rows) {
			return apperr.Internal("bulk create products",
				fmt.Errorf("inserted %d of %d rows", tag.RowsAffected(), len(batch.rows)))
		}
	}

	if len(updates) > 0 {
		query, args := updateValues(updates)
		tag, err := tx.Exec(ctx, query, args...)
		if err != nil {
			return apperr.Internal("bulk update products", err)
		}
		if int(tag.RowsAffected()) != len(updates) {
			// A row vanished between the lookup and this write.
			return apperr.NotFound("product not found")
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return apperr.Internal("commit import", err)
	}
	return nil
}

// insertValues builds the multi-row INSERT and its arguments: one
// ($1..$4) tuple per row with an explicit code, one ($1..$3) tuple per
// row when the database generates it. The placeholders are numbered
// across tuples, so the statement is a single Exec.
func insertValues(rows []Product, withCode bool) (string, []any) {
	cols, per := "(name, price, stock)", 3
	if withCode {
		cols, per = "(code, name, price, stock)", 4
	}

	var sb strings.Builder
	sb.WriteString("INSERT INTO products " + cols + " VALUES ")
	args := make([]any, 0, len(rows)*per)
	for i, p := range rows {
		if i > 0 {
			sb.WriteString(", ")
		}
		sb.WriteByte('(')
		for j := 0; j < per; j++ {
			if j > 0 {
				sb.WriteString(", ")
			}
			fmt.Fprintf(&sb, "$%d", i*per+j+1)
		}
		sb.WriteByte(')')
		if withCode {
			args = append(args, p.Code, p.Name, p.Price, p.Stock)
		} else {
			args = append(args, p.Name, p.Price, p.Stock)
		}
	}
	return sb.String(), args
}

// updateValues builds the single multi-row UPDATE: every row sets name
// and price, and stock only when the file carried one (COALESCE keeps the
// stored value for the rows that did not). The VALUES list is typed
// explicitly because its columns would otherwise be inferred as text.
func updateValues(rows []importUpdate) (string, []any) {
	var sb strings.Builder
	sb.WriteString(`UPDATE products p SET name = v.name, price = v.price, stock = COALESCE(v.stock, p.stock)
		 FROM (VALUES `)
	args := make([]any, 0, len(rows)*4)
	for i, u := range rows {
		if i > 0 {
			sb.WriteString(", ")
		}
		base := i * 4
		fmt.Fprintf(&sb, "($%d::int, $%d::text, $%d::numeric, $%d::int)",
			base+1, base+2, base+3, base+4)
		// A nil stock travels as SQL NULL so COALESCE keeps the stored
		// value; the pointer itself never reaches the driver.
		var stock any
		if u.Stock != nil {
			stock = *u.Stock
		}
		args = append(args, u.ID, u.Name, u.Price, stock)
	}
	sb.WriteString(`) AS v(id, name, price, stock) WHERE p.id = v.id`)
	return sb.String(), args
}

// maxCode returns the biggest code of rows as an int64. The service has
// already checked that codes are digits only, so only values too big for
// int64 are skipped: the sequence can never reach those anyway.
func maxCode(rows []Product) (int64, bool) {
	var max int64
	found := false
	for _, p := range rows {
		n, err := strconv.ParseInt(p.Code, 10, 64)
		if err != nil {
			continue
		}
		if !found || n > max {
			max, found = n, true
		}
	}
	return max, found
}

// Update applies the SET clause built from patch (already validated by the
// service) and returns the resulting row.
func (r *Repository) Update(ctx context.Context, id int, patch ProductPatch) (Product, error) {
	set := make([]string, 0, 4)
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
	if v := patch.Stock; v != nil {
		args = append(args, *v)
		set = append(set, fmt.Sprintf("stock = $%d", len(args)))
	}

	args = append(args, id)
	query := fmt.Sprintf(`UPDATE products SET %s WHERE id = $%d RETURNING %s`,
		strings.Join(set, ", "), len(args), columns)

	var p Product
	err := r.pool.QueryRow(ctx, query, args...).
		Scan(&p.ID, &p.Code, &p.Name, &p.Price, &p.Stock)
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

// execer is the subset shared by the pool and pgx.Tx that the sequence
// helper needs, so the same code runs on the pool (single Create) and
// inside the import transaction.
type execer interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}

// keepSequenceAhead moves the fallback sequence past a manually entered
// code (best effort) so the next generated code cannot collide with it.
func (r *Repository) keepSequenceAhead(ctx context.Context, code string) {
	setSequenceAhead(ctx, r.pool, code)
}

// setSequenceAhead is keepSequenceAhead on an explicit executor, letting
// BulkImport run it inside its transaction.
func setSequenceAhead(ctx context.Context, e execer, code string) {
	n, err := strconv.ParseInt(code, 10, 64)
	if err != nil {
		return // too big for int64: the sequence can never reach it
	}
	_, _ = e.Exec(ctx,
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
