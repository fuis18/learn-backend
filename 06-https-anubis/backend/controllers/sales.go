package controllers

import (
	"errors"
	"fmt"
	"log/slog"
	"math"
	"net/http"
	"strconv"
	"strings"

	"https-anubis/db"
	"https-anubis/logger"
	"https-anubis/models"

	"github.com/jackc/pgx/v5"
)

// saleColumns keeps every SELECT of the sales list/export in sync.
// to_char renders the stored UTC timestamp without a timezone suffix, which
// is the format the frontend expects (it appends "Z" and converts to local).
const saleColumns = `s.id, to_char(s.date, 'YYYY-MM-DD"T"HH24:MI:SS'), s.total`

// saleItemColumns is the sale line joined with its product.
const saleItemColumns = `si.id, si.sale_id, si.product_id, si.quantity,
	si.price_at_sale, p.name, p.code`

// ListSales answers GET /api/sales with everything the sales table needs in
// one round trip: the requested page plus count, total (excluding reported
// sales, as the original query did) and the reported sale ids, all sharing
// the same date/time filter. Optional params: limit, offset, from, to,
// timeFrom, timeTo.
func ListSales(w http.ResponseWriter, r *http.Request) {
	filter, msg := parseSalesFilter(r)
	if msg != "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": msg})
		return
	}
	limit, offset, msg := parseLimitOffset(r)
	if msg != "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": msg})
		return
	}

	cond, args := filter.conditions()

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
	err := db.Pool.QueryRow(r.Context(), aggSQL, args...).
		Scan(&count, &total, &reported)
	if err != nil {
		internalError(w, r, "aggregate sales", err)
		return
	}

	// The requested page, newest first (id breaks date ties for stable paging).
	where, _ := filter.whereClause()
	pageSQL := fmt.Sprintf(`SELECT %s FROM sales s%s
		ORDER BY s.date DESC, s.id DESC LIMIT $%d OFFSET $%d`,
		saleColumns, where, len(args)+1, len(args)+2)
	pageArgs := append(append([]any{}, args...), limit, offset)

	rows, err := db.Pool.Query(r.Context(), pageSQL, pageArgs...)
	if err != nil {
		internalError(w, r, "list sales", err)
		return
	}
	defer rows.Close()

	items := make([]models.Sale, 0) // [] instead of null in JSON
	for rows.Next() {
		var s models.Sale
		if err := rows.Scan(&s.ID, &s.Date, &s.Total); err != nil {
			internalError(w, r, "scan sale", err)
			return
		}
		items = append(items, s)
	}
	if err := rows.Err(); err != nil {
		internalError(w, r, "iterate sales", err)
		return
	}

	ids := make([]int, 0, len(reported))
	for _, id := range reported {
		ids = append(ids, int(id))
	}

	writeJSON(w, http.StatusOK, models.SalesListResponse{
		Items:       items,
		Count:       int(count),
		Total:       total,
		ReportedIDs: ids,
	})
}

// GetSaleItems answers GET /api/sales/{id}/items with the sale lines joined
// against products (name and code come from the JOIN), or 404 if the sale
// does not exist.
func GetSaleItems(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "id must be a positive integer"})
		return
	}

	var exists bool
	err = db.Pool.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM sales WHERE id = $1)`, id).
		Scan(&exists)
	if err != nil {
		internalError(w, r, "get sale", err)
		return
	}
	if !exists {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "sale not found"})
		return
	}

	rows, err := db.Pool.Query(r.Context(),
		`SELECT `+saleItemColumns+`
		 FROM sales_items si
		 JOIN products p ON p.id = si.product_id
		 WHERE si.sale_id = $1
		 ORDER BY si.id`, id)
	if err != nil {
		internalError(w, r, "list sale items", err)
		return
	}
	defer rows.Close()

	items := make([]models.SaleItem, 0)
	for rows.Next() {
		var it models.SaleItem
		if err := rows.Scan(&it.ID, &it.SaleID, &it.ProductID, &it.Quantity,
			&it.PriceAtSale, &it.Name, &it.Code); err != nil {
			internalError(w, r, "scan sale item", err)
			return
		}
		items = append(items, it)
	}
	if err := rows.Err(); err != nil {
		internalError(w, r, "iterate sale items", err)
		return
	}

	writeJSON(w, http.StatusOK, items)
}

// CreateSale answers POST /api/sales → 201. The body carries the items; the
// total is recomputed server-side from quantity × price (the client total is
// advisory only), every product must exist, and the sale + items + stock
// update are written in a single transaction. The sold quantity is subtracted
// from products.stock by the backend; a sale asking for more units than a
// product has is rejected with 409 before anything is written.
func CreateSale(w http.ResponseWriter, r *http.Request) {
	var input models.CreateSale
	if err := readJSON(r, &input); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON body: " + err.Error()})
		return
	}
	if len(input.Items) == 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "items must not be empty"})
		return
	}

	var (
		total   float64
		seen    = make(map[int]bool, len(input.Items))
		prodIDs = make([]int32, 0, len(input.Items))
	)
	for i, it := range input.Items {
		if it.ProductID <= 0 {
			writeJSON(w, http.StatusBadRequest,
				map[string]string{"error": fmt.Sprintf("items[%d].product_id must be a positive integer", i)})
			return
		}
		if it.Quantity < 0 {
			writeJSON(w, http.StatusBadRequest,
				map[string]string{"error": fmt.Sprintf("items[%d].quantity must be >= 0", i)})
			return
		}
		if it.Price < 0 {
			writeJSON(w, http.StatusBadRequest,
				map[string]string{"error": fmt.Sprintf("items[%d].price must be >= 0", i)})
			return
		}
		if seen[it.ProductID] {
			writeJSON(w, http.StatusBadRequest,
				map[string]string{"error": "items must not repeat the same product"})
			return
		}
		seen[it.ProductID] = true
		prodIDs = append(prodIDs, int32(it.ProductID))
		total += float64(it.Quantity) * it.Price
	}
	total = math.Round(total*100) / 100 // NUMERIC(12, 2) precision

	// Every referenced product must exist before inserting anything.
	rows, err := db.Pool.Query(r.Context(),
		`SELECT id FROM products WHERE id = ANY($1::int[])`, prodIDs)
	if err != nil {
		internalError(w, r, "check products", err)
		return
	}
	found := make(map[int]bool, len(prodIDs))
	for rows.Next() {
		var pid int
		if err := rows.Scan(&pid); err != nil {
			rows.Close()
			internalError(w, r, "scan product id", err)
			return
		}
		found[pid] = true
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		internalError(w, r, "iterate product ids", err)
		return
	}
	for _, pid := range prodIDs {
		if !found[int(pid)] {
			writeJSON(w, http.StatusBadRequest,
				map[string]string{"error": "product " + strconv.Itoa(int(pid)) + " does not exist"})
			return
		}
	}

	tx, err := db.Pool.Begin(r.Context())
	if err != nil {
		internalError(w, r, "begin sale tx", err)
		return
	}
	// Rollback after Commit answers ErrTxClosed, which is ignored here.
	defer func() { _ = tx.Rollback(r.Context()) }()

	// Lock every referenced product row and read its stock before writing
	// anything: FOR UPDATE stops two concurrent sales from draining the same
	// stock between this check and the UPDATE at the bottom of the loop, and
	// ORDER BY id gives every transaction the same lock order (no deadlocks).
	stockRows, err := tx.Query(r.Context(),
		`SELECT id, name, stock FROM products WHERE id = ANY($1::int[]) ORDER BY id FOR UPDATE`, prodIDs)
	if err != nil {
		internalError(w, r, "lock products", err)
		return
	}
	type productStock struct {
		name  string
		stock int
	}
	stocks := make(map[int]productStock, len(prodIDs))
	for stockRows.Next() {
		var id int
		var ps productStock
		if err := stockRows.Scan(&id, &ps.name, &ps.stock); err != nil {
			stockRows.Close()
			internalError(w, r, "scan product stock", err)
			return
		}
		stocks[id] = ps
	}
	stockRows.Close()
	if err := stockRows.Err(); err != nil {
		internalError(w, r, "iterate product stock", err)
		return
	}

	// Not enough stock rejects the whole sale: report every offending line.
	var problems []string
	for _, it := range input.Items {
		if ps, ok := stocks[it.ProductID]; ok && it.Quantity > ps.stock {
			problems = append(problems, fmt.Sprintf(
				"insufficient stock for product '%s': requested %d, available %d",
				ps.name, it.Quantity, ps.stock))
		}
	}
	if len(problems) > 0 {
		writeJSON(w, http.StatusConflict,
			map[string]string{"error": strings.Join(problems, "; ")})
		return
	}

	var sale models.Sale
	err = tx.QueryRow(r.Context(),
		`INSERT INTO sales (total) VALUES ($1)
		 RETURNING id, to_char(date, 'YYYY-MM-DD"T"HH24:MI:SS'), total`, total).
		Scan(&sale.ID, &sale.Date, &sale.Total)
	if err != nil {
		internalError(w, r, "insert sale", err)
		return
	}

	for _, it := range input.Items {
		if _, err = tx.Exec(r.Context(),
			`INSERT INTO sales_items (sale_id, product_id, quantity, price_at_sale)
			 VALUES ($1, $2, $3, $4)`,
			sale.ID, it.ProductID, it.Quantity, it.Price); err != nil {
			internalError(w, r, "insert sale item", err)
			return
		}

		// The backend subtracts the sold units from the product stock. The
		// `stock >= $2` guard cannot fail thanks to the locked check above, but
		// keeps the invariant explicit at the write site anyway.
		tag, err := tx.Exec(r.Context(),
			`UPDATE products SET stock = stock - $2 WHERE id = $1 AND stock >= $2`,
			it.ProductID, it.Quantity)
		if err != nil {
			internalError(w, r, "subtract product stock", err)
			return
		}
		if tag.RowsAffected() == 0 {
			ps := stocks[it.ProductID]
			writeJSON(w, http.StatusConflict, map[string]string{
				"error": fmt.Sprintf("insufficient stock for product '%s'", ps.name)})
			return
		}
	}

	if err := tx.Commit(r.Context()); err != nil {
		internalError(w, r, "commit sale", err)
		return
	}

	// Audit trail: the sale as committed (server-computed total).
	logger.From(r.Context()).Info("sale created",
		slog.Int("id", sale.ID),
		slog.Int("items", len(input.Items)),
		slog.Float64("total", sale.Total),
	)

	w.Header().Set("Location", "/api/sales/"+strconv.Itoa(sale.ID))
	writeJSON(w, http.StatusCreated, sale)
}

// ExportSales answers GET /api/sales/export with every sale and every sale
// item matching the filter (no pagination), so CSV/Excel export needs a
// single request instead of two.
func ExportSales(w http.ResponseWriter, r *http.Request) {
	filter, msg := parseSalesFilter(r)
	if msg != "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": msg})
		return
	}
	where, args := filter.whereClause()

	saleRows, err := db.Pool.Query(r.Context(),
		`SELECT `+saleColumns+` FROM sales s`+where+` ORDER BY s.date DESC, s.id DESC`,
		args...)
	if err != nil {
		internalError(w, r, "export sales", err)
		return
	}
	sales := make([]models.Sale, 0)
	for saleRows.Next() {
		var s models.Sale
		if err := saleRows.Scan(&s.ID, &s.Date, &s.Total); err != nil {
			saleRows.Close()
			internalError(w, r, "scan export sale", err)
			return
		}
		sales = append(sales, s)
	}
	saleRows.Close()
	if err := saleRows.Err(); err != nil {
		internalError(w, r, "iterate export sales", err)
		return
	}

	itemRows, err := db.Pool.Query(r.Context(),
		`SELECT `+saleItemColumns+`
		 FROM sales_items si
		 JOIN sales s ON s.id = si.sale_id
		 JOIN products p ON p.id = si.product_id`+where+
			` ORDER BY si.sale_id, si.id`, args...)
	if err != nil {
		internalError(w, r, "export sale items", err)
		return
	}
	items := make([]models.SaleItem, 0)
	for itemRows.Next() {
		var it models.SaleItem
		if err := itemRows.Scan(&it.ID, &it.SaleID, &it.ProductID, &it.Quantity,
			&it.PriceAtSale, &it.Name, &it.Code); err != nil {
			itemRows.Close()
			internalError(w, r, "scan export item", err)
			return
		}
		items = append(items, it)
	}
	itemRows.Close()
	if err := itemRows.Err(); err != nil {
		internalError(w, r, "iterate export items", err)
		return
	}

	// Visible only with LOG_LEVEL=debug: how much data the export moved.
	logger.From(r.Context()).Debug("sales exported",
		slog.Int("sales", len(sales)),
		slog.Int("items", len(items)),
	)

	writeJSON(w, http.StatusOK, models.SalesExport{Sales: sales, Items: items})
}

// CreateSaleReport answers POST /api/sales/{id}/report → 201 with the stored
// report. The reason is required; a sale can only be reported once (409).
func CreateSaleReport(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "id must be a positive integer"})
		return
	}

	var input models.CreateSaleReport
	if err := readJSON(r, &input); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON body: " + err.Error()})
		return
	}
	if strings.TrimSpace(input.Reason) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "reason is required"})
		return
	}

	var exists bool
	if err := db.Pool.QueryRow(r.Context(),
		`SELECT EXISTS(SELECT 1 FROM sales WHERE id = $1)`, id).Scan(&exists); err != nil {
		internalError(w, r, "get sale for report", err)
		return
	}
	if !exists {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "sale not found"})
		return
	}

	var report models.SaleReport
	err = db.Pool.QueryRow(r.Context(),
		`INSERT INTO sale_reports (sale_id, reason) VALUES ($1, $2)
		 RETURNING id, sale_id, reason,
			to_char(reported_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS')`,
		id, strings.TrimSpace(input.Reason)).
		Scan(&report.ID, &report.SaleID, &report.Reason, &report.ReportedAt)
	if constraint, ok := isUniqueViolation(err); ok && constraint == "sale_reports_sale_id_key" {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "sale already reported"})
		return
	}
	if err != nil {
		internalError(w, r, "create sale report", err)
		return
	}

	// Audit trail: reporting a sale is the action worth leaving a trace of.
	logger.From(r.Context()).Info("sale reported",
		slog.Int("sale_id", report.SaleID),
		slog.String("reason", report.Reason),
	)

	writeJSON(w, http.StatusCreated, report)
}

// GetSaleReport answers GET /api/sales/{id}/report with the report of the
// sale, or 404 when it has none (the frontend maps that to null).
func GetSaleReport(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "id must be a positive integer"})
		return
	}

	var report models.SaleReport
	err = db.Pool.QueryRow(r.Context(),
		`SELECT id, sale_id, reason,
			to_char(reported_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS')
		 FROM sale_reports WHERE sale_id = $1`, id).
		Scan(&report.ID, &report.SaleID, &report.Reason, &report.ReportedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "report not found"})
		return
	}
	if err != nil {
		internalError(w, r, "get sale report", err)
		return
	}

	writeJSON(w, http.StatusOK, report)
}

// CancelSaleReport answers DELETE /api/sales/{id}/report → 204, or 404 when
// the sale has no report to remove.
func CancelSaleReport(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "id must be a positive integer"})
		return
	}

	tag, err := db.Pool.Exec(r.Context(), `DELETE FROM sale_reports WHERE sale_id = $1`, id)
	if err != nil {
		internalError(w, r, "delete sale report", err)
		return
	}
	if tag.RowsAffected() == 0 {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "report not found"})
		return
	}

	// Audit trail: un-reporting puts the sale back into the total.
	logger.From(r.Context()).Info("sale report cancelled", slog.Int("sale_id", id))

	w.WriteHeader(http.StatusNoContent)
}

// DeleteSale answers DELETE /api/sales/{id} → 204. Items and reports go away
// with it (both foreign keys cascade).
func DeleteSale(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "id must be a positive integer"})
		return
	}

	tag, err := db.Pool.Exec(r.Context(), `DELETE FROM sales WHERE id = $1`, id)
	if err != nil {
		internalError(w, r, "delete sale", err)
		return
	}
	if tag.RowsAffected() == 0 {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "sale not found"})
		return
	}

	// Audit trail: the row is gone, only the id is left to log.
	logger.From(r.Context()).Info("sale deleted", slog.Int("id", id))

	w.WriteHeader(http.StatusNoContent)
}
