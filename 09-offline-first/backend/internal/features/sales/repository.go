package sales

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"offline-first/internal/platform/apperr"
	"offline-first/internal/platform/db"
	"offline-first/internal/platform/stock"
)

// saleColumns keeps every SELECT of the sales list/export in sync.
// to_char renders the stored UTC timestamp without a timezone suffix, which
// is the format the frontend expects (it appends "Z" and converts to local).
const saleColumns = `s.id, to_char(s.date, 'YYYY-MM-DD"T"HH24:MI:SS'), s.total`

// saleItemColumns is the sale line joined with its product.
const saleItemColumns = `si.id, si.sale_id, si.product_id, si.quantity,
	si.price_at_sale, p.name, p.code`

// Repository reads and writes sales, sale items and sale reports. It is the
// only file of the slice that knows pgx, SQL and PostgreSQL error codes: it
// owns the transactions, the dynamic WHERE clauses and the translation of
// constraint violations into *apperr.Error, and it never sees net/http.
type Repository struct {
	pool *pgxpool.Pool
}

// NewRepository binds the repository to the shared connection pool.
func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{pool: pool}
}

// List answers the sales table in one round trip: the requested page plus
// the count, the total (excluding reported sales, as the original query
// did) and the reported sale ids, all sharing the same filter.
func (r *Repository) List(ctx context.Context, f ListFilter) (SalesListResponse, error) {
	var out SalesListResponse
	cond, args := f.conditions()

	// Aggregates for the whole filtered set (not just the page). The same
	// $n placeholders appear in both subqueries: PostgreSQL binds each
	// parameter once per statement, so args is passed only once.
	countWhere, totalWhere := "", " WHERE sr.sale_id IS NULL"
	if cond != "" {
		countWhere = " WHERE " + cond
		totalWhere += " AND " + cond
	}
	aggSQL := fmt.Sprintf(`SELECT
		(SELECT COUNT(*) FROM sales s%s) AS count,
		(SELECT COALESCE(SUM(s.total), 0) FROM sales s
			LEFT JOIN sale_reports sr ON sr.sale_id = s.id%s) AS total,
		(SELECT COALESCE(array_agg(sr.sale_id), '{}'::bigint[])
			FROM sale_reports sr) AS reported`,
		countWhere, totalWhere)

	var (
		count    int64
		total    float64
		reported []int64
	)
	if err := r.pool.QueryRow(ctx, aggSQL, args...).
		Scan(&count, &total, &reported); err != nil {
		return out, apperr.Internal("aggregate sales", err)
	}

	// The requested page, newest first (id breaks date ties for stable paging).
	where, _ := f.whereClause()
	pageSQL := fmt.Sprintf(`SELECT %s FROM sales s%s
		ORDER BY s.date DESC, s.id DESC LIMIT $%d OFFSET $%d`,
		saleColumns, where, len(args)+1, len(args)+2)
	pageArgs := append(append([]any{}, args...), f.Limit, f.Offset)

	rows, err := r.pool.Query(ctx, pageSQL, pageArgs...)
	if err != nil {
		return out, apperr.Internal("list sales", err)
	}
	defer rows.Close()

	out.Items = make([]Sale, 0) // [] instead of null in JSON
	for rows.Next() {
		var s Sale
		if err := rows.Scan(&s.ID, &s.Date, &s.Total); err != nil {
			return out, apperr.Internal("scan sale", err)
		}
		out.Items = append(out.Items, s)
	}
	if err := rows.Err(); err != nil {
		return out, apperr.Internal("iterate sales", err)
	}

	out.Count = int(count)
	out.Total = total
	out.ReportedIDs = make([]int, 0, len(reported))
	for _, id := range reported {
		out.ReportedIDs = append(out.ReportedIDs, int(id))
	}
	return out, nil
}

// Export returns every sale and every sale item matching f, without
// pagination (used by CSV/Excel export).
func (r *Repository) Export(ctx context.Context, f ListFilter) (SalesExport, error) {
	var out SalesExport
	where, args := f.whereClause()

	sales, err := r.exportSales(ctx, where, args)
	if err != nil {
		return out, err
	}
	items, err := r.exportItems(ctx, where, args)
	if err != nil {
		return out, err
	}
	return SalesExport{Sales: sales, Items: items}, nil
}

func (r *Repository) exportSales(ctx context.Context, where string, args []any) ([]Sale, error) {
	rows, err := r.pool.Query(ctx,
		`SELECT `+saleColumns+` FROM sales s`+where+` ORDER BY s.date DESC, s.id DESC`,
		args...)
	if err != nil {
		return nil, apperr.Internal("export sales", err)
	}
	defer rows.Close()

	sales := make([]Sale, 0)
	for rows.Next() {
		var s Sale
		if err := rows.Scan(&s.ID, &s.Date, &s.Total); err != nil {
			return nil, apperr.Internal("scan export sale", err)
		}
		sales = append(sales, s)
	}
	if err := rows.Err(); err != nil {
		return nil, apperr.Internal("iterate export sales", err)
	}
	return sales, nil
}

func (r *Repository) exportItems(ctx context.Context, where string, args []any) ([]SaleItem, error) {
	rows, err := r.pool.Query(ctx,
		`SELECT `+saleItemColumns+`
		 FROM sales_items si
		 JOIN sales s ON s.id = si.sale_id
		 JOIN products p ON p.id = si.product_id`+where+
			` ORDER BY si.sale_id, si.id`, args...)
	if err != nil {
		return nil, apperr.Internal("export sale items", err)
	}
	defer rows.Close()

	items := make([]SaleItem, 0)
	for rows.Next() {
		var it SaleItem
		if err := rows.Scan(&it.ID, &it.SaleID, &it.ProductID, &it.Quantity,
			&it.PriceAtSale, &it.Name, &it.Code); err != nil {
			return nil, apperr.Internal("scan export item", err)
		}
		items = append(items, it)
	}
	if err := rows.Err(); err != nil {
		return nil, apperr.Internal("iterate export items", err)
	}
	return items, nil
}

// SaleExists reports whether a sale with that id is stored.
func (r *Repository) SaleExists(ctx context.Context, saleID int) (bool, error) {
	var exists bool
	if err := r.pool.QueryRow(ctx,
		`SELECT EXISTS(SELECT 1 FROM sales WHERE id = $1)`, saleID).Scan(&exists); err != nil {
		return false, apperr.Internal("get sale", err)
	}
	return exists, nil
}

// Items returns the lines of a sale joined with their product.
func (r *Repository) Items(ctx context.Context, saleID int) ([]SaleItem, error) {
	rows, err := r.pool.Query(ctx,
		`SELECT `+saleItemColumns+`
		 FROM sales_items si
		 JOIN products p ON p.id = si.product_id
		 WHERE si.sale_id = $1
		 ORDER BY si.id`, saleID)
	if err != nil {
		return nil, apperr.Internal("list sale items", err)
	}
	defer rows.Close()

	items := make([]SaleItem, 0)
	for rows.Next() {
		var it SaleItem
		if err := rows.Scan(&it.ID, &it.SaleID, &it.ProductID, &it.Quantity,
			&it.PriceAtSale, &it.Name, &it.Code); err != nil {
			return nil, apperr.Internal("scan sale item", err)
		}
		items = append(items, it)
	}
	if err := rows.Err(); err != nil {
		return nil, apperr.Internal("iterate sale items", err)
	}
	return items, nil
}

// ExistingProductIDs returns which of the given ids are stored products,
// so the service can refuse a sale that references an unknown product.
func (r *Repository) ExistingProductIDs(ctx context.Context, ids []int32) (map[int]bool, error) {
	rows, err := r.pool.Query(ctx,
		`SELECT id FROM products WHERE id = ANY($1::int[])`, ids)
	if err != nil {
		return nil, apperr.Internal("check products", err)
	}
	defer rows.Close()

	found := make(map[int]bool, len(ids))
	for rows.Next() {
		var pid int32
		if err := rows.Scan(&pid); err != nil {
			return nil, apperr.Internal("scan product id", err)
		}
		found[int(pid)] = true
	}
	if err := rows.Err(); err != nil {
		return nil, apperr.Internal("iterate product ids", err)
	}
	return found, nil
}

// Create writes the sale header and its lines in a single transaction: a
// partial sale must never be visible. The same transaction spends the
// ingredients the bundles consume, so a sale that cannot be paid for in
// stock is rejected as a whole.
func (r *Repository) Create(ctx context.Context, total float64, items []CreateSaleItem) (Sale, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return Sale{}, apperr.Internal("begin sale tx", err)
	}
	// Rollback after Commit answers ErrTxClosed, which is ignored here.
	defer func() { _ = tx.Rollback(ctx) }()

	var sale Sale
	if err := tx.QueryRow(ctx,
		`INSERT INTO sales (total) VALUES ($1)
		 RETURNING id, to_char(date, 'YYYY-MM-DD"T"HH24:MI:SS'), total`, total).
		Scan(&sale.ID, &sale.Date, &sale.Total); err != nil {
		return Sale{}, apperr.Internal("insert sale", err)
	}

	for _, it := range items {
		if _, err := tx.Exec(ctx,
			`INSERT INTO sales_items (sale_id, product_id, quantity, price_at_sale)
			 VALUES ($1, $2, $3, $4)`,
			sale.ID, it.ProductID, it.Quantity, it.Price); err != nil {
			return Sale{}, apperr.Internal("insert sale item", err)
		}
	}

	if err := stock.Reserve(ctx, tx, stockLines(items)); err != nil {
		return Sale{}, err
	}

	if err := tx.Commit(ctx); err != nil {
		return Sale{}, apperr.Internal("commit sale", err)
	}
	return sale, nil
}

// CreateReport flags a sale as reported (status starts as 'pending'). A
// sale can only be reported once: the UNIQUE index on sale_id comes back
// as a KindConflict.
func (r *Repository) CreateReport(ctx context.Context, saleID int, reason string) (SaleReport, error) {
	var report SaleReport
	err := r.pool.QueryRow(ctx,
		`INSERT INTO sale_reports (sale_id, reason) VALUES ($1, $2)
		 RETURNING id, sale_id, reason, status,
			to_char(reported_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS')`,
		saleID, reason).
		Scan(&report.ID, &report.SaleID, &report.Reason, &report.Status, &report.ReportedAt)
	if constraint, ok := db.IsUniqueViolation(err); ok && constraint == "sale_reports_sale_id_key" {
		return SaleReport{}, apperr.Conflict("sale already reported")
	}
	if err != nil {
		return SaleReport{}, apperr.Internal("create sale report", err)
	}
	return report, nil
}

// DeleteReport removes the report of a sale (the user cancels their own
// report, mirroring what the admin queue does). No report is a KindNotFound:
// there is nothing to cancel.
func (r *Repository) DeleteReport(ctx context.Context, saleID int) error {
	tag, err := r.pool.Exec(ctx, `DELETE FROM sale_reports WHERE sale_id = $1`, saleID)
	if err != nil {
		return apperr.Internal("delete sale report", err)
	}
	if tag.RowsAffected() == 0 {
		return apperr.NotFound("report not found")
	}
	return nil
}

// GetReport returns the stored report of a sale, or KindNotFound when the
// sale has none. The sale itself is not checked: "show me the report of X"
// answers the same whether X exists or not — there is no report either way.
func (r *Repository) GetReport(ctx context.Context, saleID int) (SaleReport, error) {
	var report SaleReport
	err := r.pool.QueryRow(ctx,
		`SELECT id, sale_id, reason, status,
			to_char(reported_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS')
		 FROM sale_reports WHERE sale_id = $1`, saleID).
		Scan(&report.ID, &report.SaleID, &report.Reason, &report.Status, &report.ReportedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return SaleReport{}, apperr.NotFound("report not found")
	}
	if err != nil {
		return SaleReport{}, apperr.Internal("get sale report", err)
	}
	return report, nil
}

// Delete removes a sale. Its items and report go away with it (both foreign
// keys cascade) and the ingredients it consumed come back: the movement is
// recomputed from the catalog as it is now, inside the same transaction.
func (r *Repository) Delete(ctx context.Context, saleID int) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return apperr.Internal("begin sale delete", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	lines, err := saleStockLines(ctx, tx, saleID)
	if err != nil {
		return err
	}
	if err := stock.Release(ctx, tx, lines); err != nil {
		return err
	}

	tag, err := tx.Exec(ctx, `DELETE FROM sales WHERE id = $1`, saleID)
	if err != nil {
		return apperr.Internal("delete sale", err)
	}
	if tag.RowsAffected() == 0 {
		return apperr.NotFound("sale not found")
	}

	if err := tx.Commit(ctx); err != nil {
		return apperr.Internal("commit sale delete", err)
	}
	return nil
}

// saleStockLines reads the product lines of a sale before it is deleted
// (the cascade removes them with the sale). An unknown sale has no lines,
// so the delete can still answer KindNotFound.
func saleStockLines(ctx context.Context, tx pgx.Tx, saleID int) ([]stock.Line, error) {
	rows, err := tx.Query(ctx,
		`SELECT product_id, quantity FROM sales_items WHERE sale_id = $1`, saleID)
	if err != nil {
		return nil, apperr.Internal("read sale items", err)
	}
	defer rows.Close()

	lines := make([]stock.Line, 0)
	for rows.Next() {
		var line stock.Line
		if err := rows.Scan(&line.ProductID, &line.Quantity); err != nil {
			return nil, apperr.Internal("scan sale item", err)
		}
		lines = append(lines, line)
	}
	if err := rows.Err(); err != nil {
		return nil, apperr.Internal("iterate sale items", err)
	}
	return lines, nil
}

// stockLines maps the validated sale lines onto the movement the stock
// package expects: one product and how many bundles of it were sold.
func stockLines(items []CreateSaleItem) []stock.Line {
	lines := make([]stock.Line, 0, len(items))
	for _, it := range items {
		lines = append(lines, stock.Line{ProductID: it.ProductID, Quantity: it.Quantity})
	}
	return lines
}

// conditions builds the WHERE conditions for sales queries (every sales
// query aliases the table as s). It returns the conditions joined with AND
// ("" when no filter applies) and their arguments, so list, count, total and
// export all filter identically. Callers prepend " WHERE "/" AND ".
//
// sales.date is stored in UTC (the container runs with TZ=UTC) while
// from/to/timeFrom/timeTo arrive in local (Lima) time, so the timezone shift
// happens in SQL: the backend image is FROM scratch and has no tzdata, but
// PostgreSQL always does.
func (f ListFilter) conditions() (string, []any) {
	var (
		conds []string
		args  []any
	)
	if f.From != "" {
		// Lima day [from, to] → UTC half-open range [from 00:00, to+1 00:00).
		// NOTE: cast to timestamp (not date) before AT TIME ZONE: on a date,
		// PostgreSQL returns a naive timestamp shifted by the zone instead of
		// a timestamptz, which would misplace the range by hours.
		args = append(args, f.From, f.To)
		conds = append(conds, fmt.Sprintf(
			`s.date >= ($%d::timestamp AT TIME ZONE 'America/Lima') AT TIME ZONE 'UTC'
			AND s.date < (($%d::date + 1)::timestamp AT TIME ZONE 'America/Lima') AT TIME ZONE 'UTC'`,
			len(args)-1, len(args)))
	}
	if f.TimeFrom != "" {
		args = append(args, f.TimeFrom, f.TimeTo)
		conds = append(conds, fmt.Sprintf(
			`(s.date AT TIME ZONE 'UTC' AT TIME ZONE 'America/Lima')::time
				BETWEEN $%d::time AND $%d::time`,
			len(args)-1, len(args)))
	}
	return strings.Join(conds, " AND "), args
}

// whereClause wraps conditions() with " WHERE " (or "" when unfiltered).
func (f ListFilter) whereClause() (string, []any) {
	cond, args := f.conditions()
	if cond == "" {
		return "", args
	}
	return " WHERE " + cond, args
}
