package sales

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/pashagolub/pgxmock/v6"

	"cache-aside/internal/platform/db"
)

// errBoom stands in for an arbitrary database failure.
var errBoom = errors.New("boom")

func TestMain(m *testing.M) {
	// The services log through the default logger; keep the test output clean.
	slog.SetDefault(slog.New(slog.NewTextHandler(io.Discard, nil)))
	os.Exit(m.Run())
}

// newMock returns a pgxmock pool. When the test ends it checks that every
// queued expectation was met.
func newMock(t *testing.T) pgxmock.PgxPoolIface {
	t.Helper()
	mock, err := pgxmock.NewPool()
	if err != nil {
		t.Fatalf("pgxmock.NewPool: %v", err)
	}
	t.Cleanup(func() {
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Error(err)
		}
	})
	return mock
}

// newTestHandler wires handler → service → repository over the given pool,
// the same way api.NewHandler does in production.
func newTestHandler(pool db.PgxPool) *Handler {
	return NewHandler(NewService(NewRepository(pool)))
}

// do runs handler h with the given method, URL (query string included),
// optional {id} path value and body.
func do(h func(http.ResponseWriter, *http.Request), method, path, id, body string) *httptest.ResponseRecorder {
	var r io.Reader
	if body != "" {
		r = strings.NewReader(body)
	}
	req := httptest.NewRequest(method, path, r)
	if id != "" {
		req.SetPathValue("id", id)
	}
	rec := httptest.NewRecorder()
	h(rec, req)
	return rec
}

// assertJSON checks status, content type and decodes the body into dst.
func assertJSON(t *testing.T, rec *httptest.ResponseRecorder, status int, dst any) {
	t.Helper()
	if rec.Code != status {
		t.Fatalf("status = %d, want %d (body %s)", rec.Code, status, rec.Body)
	}
	if got := rec.Header().Get("Content-Type"); got != "application/json; charset=utf-8" {
		t.Fatalf("content-type = %q", got)
	}
	if err := json.Unmarshal(rec.Body.Bytes(), dst); err != nil {
		t.Fatalf("invalid JSON %q: %v", rec.Body, err)
	}
}

// assertError checks a JSON error response.
func assertError(t *testing.T, rec *httptest.ResponseRecorder, status int, want string) {
	t.Helper()
	var body map[string]string
	assertJSON(t, rec, status, &body)
	if !strings.Contains(body["error"], want) {
		t.Fatalf("error = %q, want it to contain %q", body["error"], want)
	}
}

// SQL fragments matched by pgxmock (its default matcher uses regexp and
// collapses whitespace on both sides). The pool mock answers in queue
// order, so every test queues its expectations in call order.
var (
	sqlSalesAgg    = regexp.QuoteMeta("(SELECT COUNT(*) FROM sales s")
	sqlSalesPage   = regexp.QuoteMeta("FROM sales s ORDER BY s.date DESC, s.id DESC LIMIT $1 OFFSET $2")
	sqlSalesPaged  = regexp.QuoteMeta("LIMIT $3 OFFSET $4")
	sqlExportSales = regexp.QuoteMeta("FROM sales s ORDER BY s.date DESC, s.id DESC")
	sqlExportItems = regexp.QuoteMeta("JOIN products p ON p.id = si.product_id ORDER BY si.sale_id, si.id")
	sqlSaleExists  = regexp.QuoteMeta("SELECT EXISTS(SELECT 1 FROM sales WHERE id = $1)")
	sqlSaleItems   = regexp.QuoteMeta("FROM sales_items si JOIN products p ON p.id = si.product_id WHERE si.sale_id = $1")
	sqlCheckProds  = regexp.QuoteMeta("SELECT id FROM products WHERE id = ANY($1::int[])")
	sqlInsertSale  = regexp.QuoteMeta("INSERT INTO sales (total) VALUES ($1)")
	sqlInsertItem  = regexp.QuoteMeta("INSERT INTO sales_items (sale_id, product_id, quantity, price_at_sale)")
	sqlGetReport   = regexp.QuoteMeta("FROM sale_reports WHERE sale_id = $1")
	sqlInsertRept  = regexp.QuoteMeta("INSERT INTO sale_reports (sale_id, reason) VALUES ($1, $2)")
	sqlDelReport   = regexp.QuoteMeta("DELETE FROM sale_reports WHERE sale_id = $1")
	sqlDelSale     = regexp.QuoteMeta("DELETE FROM sales WHERE id = $1")

	// The stock movement (platform/stock) runs on the transaction of the
	// sale: expand the bundles into the ingredients they consume, lock
	// those rows and apply the signed delta.
	sqlSaleLines = regexp.QuoteMeta("SELECT product_id, quantity FROM sales_items WHERE sale_id = $1")
	sqlDemand    = regexp.QuoteMeta("unnest($1::int[], $2::int[]) AS sold(product_id, qty)")
	sqlLockIng   = regexp.QuoteMeta(
		"FROM ingredients ing JOIN units u ON u.id = ing.unit_id WHERE ing.id = ANY($1::int[]) ORDER BY ing.id FOR UPDATE OF ing")
	sqlChange = regexp.QuoteMeta("UPDATE ingredients SET stock = stock + $2 WHERE id = $1")

	errDupReport = &pgconn.PgError{Code: "23505", ConstraintName: "sale_reports_sale_id_key"}
	saleOne      = Sale{ID: 1, Date: "2026-01-01T10:00:00", Total: 3.5}
	saleTwo      = Sale{ID: 2, Date: "2026-01-02T09:30:00", Total: 10}
	itemOne      = SaleItem{
		ID: 1, SaleID: 1, ProductID: 1, Quantity: 2,
		PriceAtSale: 1.75, Name: "Keyboard", Code: "1001",
	}
	oneItemBody = `{"total":999,"items":[{"product_id":1,"quantity":2,"price":1.5}]}`
)

// saleRows builds a result set with one row per sale.
func saleRows(sales ...Sale) *pgxmock.Rows {
	rows := pgxmock.NewRows([]string{"id", "date", "total"})
	for _, s := range sales {
		rows.AddRow(s.ID, s.Date, s.Total)
	}
	return rows
}

// itemRows builds a result set with one row per sale item.
func itemRows(items ...SaleItem) *pgxmock.Rows {
	rows := pgxmock.NewRows([]string{
		"id", "sale_id", "product_id", "quantity", "price_at_sale", "name", "code",
	})
	for _, it := range items {
		rows.AddRow(it.ID, it.SaleID, it.ProductID, it.Quantity, it.PriceAtSale, it.Name, it.Code)
	}
	return rows
}

// existsRows builds a single true/false EXISTS result.
func existsRows(v bool) *pgxmock.Rows {
	return pgxmock.NewRows([]string{"exists"}).AddRow(v)
}

// queueCreatePreamble queues: product exists check → BEGIN. Everything the
// transaction writes comes after it, in the order the repository runs it.
func queueCreatePreamble(m pgxmock.PgxPoolIface, ids ...int32) {
	prods := pgxmock.NewRows([]string{"id"})
	for _, id := range ids {
		prods.AddRow(int(id))
	}
	m.ExpectQuery(sqlCheckProds).WithArgs(ids).WillReturnRows(prods)
	m.ExpectBegin()
}

// queueSaleHeader queues the INSERT of the sale header (id/date/total as
// the database returns them).
func queueSaleHeader(m pgxmock.PgxPoolIface, id int, total float64) {
	m.ExpectQuery(sqlInsertSale).WithArgs(total).
		WillReturnRows(pgxmock.NewRows([]string{"id", "date", "total"}).
			AddRow(id, "2026-01-01T10:00:00", total))
}

// queueDemand queues the expansion of the sold bundles into the ingredients
// they consume (one row per ingredient, in base units).
func queueDemand(m pgxmock.PgxPoolIface, productID, qty, ingredientID int, amount float64) {
	m.ExpectQuery(sqlDemand).WithArgs([]int{productID}, []int{qty}).
		WillReturnRows(pgxmock.NewRows([]string{"ingredient_id", "amount"}).
			AddRow(ingredientID, amount))
}

// queueLock queues the row lock of the demanded ingredients: id, name,
// stock and the unit the shortage message reports.
func queueLock(m pgxmock.PgxPoolIface, ingredientID int, available float64) {
	m.ExpectQuery(sqlLockIng).WithArgs([]int{ingredientID}).
		WillReturnRows(pgxmock.NewRows([]string{"id", "name", "stock", "abbreviation"}).
			AddRow(ingredientID, "Flour", available, "g"))
}

// queueChange queues the signed movement of one ingredient's stock.
func queueChange(m pgxmock.PgxPoolIface, ingredientID int, delta float64) {
	m.ExpectExec(sqlChange).WithArgs(ingredientID, delta).
		WillReturnResult(pgxmock.NewResult("UPDATE", 1))
}

// queueReserve queues the whole reserve of one sale line: expand, lock and
// subtract. available is what the lock reads (the reserve fails below it).
func queueReserve(m pgxmock.PgxPoolIface, productID, qty, ingredientID int, amount, available float64) {
	queueDemand(m, productID, qty, ingredientID, amount)
	queueLock(m, ingredientID, available)
	queueChange(m, ingredientID, -amount)
}

// queueRelease queues the mirror movement of a deleted sale: the same
// expansion and lock, with the amounts added back.
func queueRelease(m pgxmock.PgxPoolIface, productID, qty, ingredientID int, amount, available float64) {
	queueDemand(m, productID, qty, ingredientID, amount)
	queueLock(m, ingredientID, available)
	queueChange(m, ingredientID, amount)
}
