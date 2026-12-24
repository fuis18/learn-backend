package product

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

	"auth/internal/platform/db"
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
// collapses whitespace on both sides).
var (
	sqlList            = regexp.QuoteMeta("SELECT id, code, name, price, stock FROM products ORDER BY id")
	sqlGet             = regexp.QuoteMeta("SELECT id, code, name, price, stock FROM products WHERE id = $1")
	sqlInsertAuto      = regexp.QuoteMeta("INSERT INTO products (name, price, stock) VALUES ($1, $2, $3)")
	sqlInsertCode      = regexp.QuoteMeta("INSERT INTO products (code, name, price, stock) VALUES ($1, $2, $3, $4)")
	sqlSetval          = regexp.QuoteMeta("SELECT setval('products_code_seq', GREATEST((SELECT last_value FROM products_code_seq), $1))")
	sqlDelete          = regexp.QuoteMeta("DELETE FROM products WHERE id = $1")
	sqlNameTaken       = regexp.QuoteMeta("SELECT EXISTS(SELECT 1 FROM products WHERE lower(name) = lower($1))")
	sqlNameTakenExcept = regexp.QuoteMeta("SELECT EXISTS(SELECT 1 FROM products WHERE lower(name) = lower($1) AND id <> $2)")
	sqlByCode          = regexp.QuoteMeta("WHERE code = $1 ORDER BY id")
	sqlByName          = regexp.QuoteMeta("FROM products WHERE lower(name) = lower($1) ORDER BY id")
	sqlByLike          = regexp.QuoteMeta("WHERE name ILIKE $1 ORDER BY id LIMIT 20")
	sqlGetCodes        = regexp.QuoteMeta("SELECT id, code, name, price, stock FROM products WHERE code = ANY($1::text[])")
	sqlNamesTaken      = regexp.QuoteMeta("SELECT p.id, n.v FROM products p JOIN unnest($1::text[]) AS n(v) ON lower(p.name) = lower(n.v)")
	sqlInsertOneCode   = regexp.QuoteMeta("INSERT INTO products (code, name, price, stock) VALUES ($1, $2, $3, $4)")
	sqlInsertOne       = regexp.QuoteMeta("INSERT INTO products (name, price, stock) VALUES ($1, $2, $3)")
	sqlInsertTwoCodes  = regexp.QuoteMeta("INSERT INTO products (code, name, price, stock) VALUES ($1, $2, $3, $4), ($5, $6, $7, $8)")
	sqlUpdateOne       = regexp.QuoteMeta("UPDATE products p SET name = v.name, price = v.price, " +
		"stock = COALESCE(v.stock, p.stock) FROM (VALUES ($1::int, $2::text, $3::numeric, $4::int)) " +
		"AS v(id, name, price, stock) WHERE p.id = v.id")

	errUniqueCode = &pgconn.PgError{Code: "23505", ConstraintName: "products_code_key"}
	errUniqueName = &pgconn.PgError{Code: "23505", ConstraintName: "products_name_lower_key"}
	errForeignKey = &pgconn.PgError{Code: "23503", ConstraintName: "sales_items_product_id_fkey"}

	productCols = []string{"id", "code", "name", "price", "stock"}
	keyboard    = prod(1, "1001", "Keyboard", 50.5, 3)
)

// prod builds a Product.
func prod(id int, code, name string, price float64, stock int) Product {
	return Product{ID: id, Code: code, Name: name, Price: price, Stock: stock}
}

// productRows builds a result set with one row per product.
func productRows(products ...Product) *pgxmock.Rows {
	rows := pgxmock.NewRows(productCols)
	for _, p := range products {
		rows.AddRow(p.ID, p.Code, p.Name, p.Price, p.Stock)
	}
	return rows
}

// nameFree queues the Create nameTaken check (name free → false).
func nameFree(m pgxmock.PgxPoolIface, name string) {
	m.ExpectQuery(sqlNameTaken).WithArgs(name).
		WillReturnRows(pgxmock.NewRows([]string{"exists"}).AddRow(false))
}

// nameFreeExcept queues the Update nameTaken check (skips own id).
func nameFreeExcept(m pgxmock.PgxPoolIface, name string, id int) {
	m.ExpectQuery(sqlNameTakenExcept).WithArgs(name, id).
		WillReturnRows(pgxmock.NewRows([]string{"exists"}).AddRow(false))
}
