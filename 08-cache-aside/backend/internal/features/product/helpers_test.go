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

// SQL fragments matched by pgxmock (its default matcher compiles the
// fragment as a regexp over both sides with the whitespace collapsed).
var (
	sqlList            = regexp.QuoteMeta("SELECT id, code, name, price, stock FROM products p ORDER BY id")
	sqlGet             = regexp.QuoteMeta("SELECT id, code, name, price, stock FROM products p WHERE p.id = $1")
	sqlNameTaken       = regexp.QuoteMeta("SELECT EXISTS(SELECT 1 FROM products WHERE lower(name) = lower($1))")
	sqlNameTakenExcept = regexp.QuoteMeta("SELECT EXISTS(SELECT 1 FROM products WHERE lower(name) = lower($1) AND id <> $2)")
	sqlDelete          = regexp.QuoteMeta("DELETE FROM products WHERE id = $1")
	sqlByCode          = regexp.QuoteMeta("WHERE code = $1 ORDER BY id")
	sqlByName          = regexp.QuoteMeta("FROM products p WHERE lower(name) = lower($1) ORDER BY id")
	sqlByLike          = regexp.QuoteMeta("WHERE name ILIKE $1 ORDER BY id LIMIT 20")
	sqlGetCodes        = regexp.QuoteMeta("FROM products p WHERE code = ANY($1::text[])")
	sqlNamesTaken      = regexp.QuoteMeta("JOIN unnest($1::text[]) AS n(v) ON lower(p.name) = lower(n.v)")

	sqlInsertAuto   = regexp.QuoteMeta("INSERT INTO products (name) VALUES ($1) RETURNING id")
	sqlInsertCode   = regexp.QuoteMeta("INSERT INTO products (code, name) VALUES ($1, $2) RETURNING id")
	sqlSetval       = regexp.QuoteMeta("SELECT setval('products_code_seq', GREATEST((SELECT last_value FROM products_code_seq), $1))")
	sqlInsertItems  = regexp.QuoteMeta("INSERT INTO product_items")
	sqlDeleteItems  = regexp.QuoteMeta("DELETE FROM product_items WHERE product_id = $1")
	sqlUpdateName   = regexp.QuoteMeta("UPDATE products SET name = $1 WHERE id = $2 RETURNING id")
	sqlRecalcProds  = regexp.QuoteMeta("WHERE p.id = ANY($1::int[])")
	sqlItems        = regexp.QuoteMeta("pi.product_id, pi.id, pi.line_type")
	sqlUnitTypes    = regexp.QuoteMeta("SELECT id, unit_type FROM units WHERE id = ANY($1::int[])")
	sqlIngUnitTypes = regexp.QuoteMeta("WHERE ing.id = ANY($1::int[])")
	sqlRecipes      = regexp.QuoteMeta("SELECT id FROM recipes WHERE id = ANY($1::int[])")
	sqlIngredients  = regexp.QuoteMeta("SELECT id FROM ingredients WHERE id = ANY($1::int[])")

	errUniqueCode = &pgconn.PgError{Code: "23505", ConstraintName: "products_code_key"}
	errForeignKey = &pgconn.PgError{Code: "23503", ConstraintName: "sales_items_product_id_fkey"}

	productCols = []string{"id", "code", "name", "price", "stock"}
	itemCols    = []string{
		"product_id", "id", "line_type", "recipe_id", "recipe_name",
		"ingredient_id", "ingredient_name", "quantity", "unit_id",
		"unit_abbreviation", "unit_price", "line_total",
	}
)

// idRows answers a RETURNING id (or a one-column existence lookup).
func idRows(id int) *pgxmock.Rows {
	return pgxmock.NewRows([]string{"id"}).AddRow(id)
}

// prod builds a Product without items.
func prod(id int, code, name string, price, stock float64) Product {
	return Product{ID: id, Code: code, Name: name, Price: price, Stock: stock}
}

// keyboard is the product most tests read: in stock, one flour line.
var keyboard = Product{
	ID: 1, Code: "1001", Name: "Keyboard", Price: 50.5, Stock: 3,
	Items: []ProductItem{flourLine},
}

// flourLine is the ingredient line shared by the fixtures (5 g, 0.002/g).
var flourLine = ProductItem{
	ID: 11, LineType: "ingredient", IngredientID: 5, IngredientName: "Flour",
	Quantity: 10, UnitID: 2, UnitAbbreviation: "g",
	UnitPrice: 0.002, LineTotal: 0.02,
}

// productRows builds the header result set with one row per product.
func productRows(products ...Product) *pgxmock.Rows {
	rows := pgxmock.NewRows(productCols)
	for _, p := range products {
		rows.AddRow(p.ID, p.Code, p.Name, p.Price, p.Stock)
	}
	return rows
}

// itemGroup ties the lines of one product to its id.
type itemGroup struct {
	productID int
	items     []ProductItem
}

// itemsRows builds the items result set (the query orders by product id and
// position, so the groups must arrive in that order).
func itemsRows(groups ...itemGroup) *pgxmock.Rows {
	rows := pgxmock.NewRows(itemCols)
	for _, g := range groups {
		for _, it := range g.items {
			rows.AddRow(g.productID, it.ID, it.LineType, it.RecipeID, it.RecipeName,
				it.IngredientID, it.IngredientName, it.Quantity, it.UnitID,
				it.UnitAbbreviation, it.UnitPrice, it.LineTotal)
		}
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

// queueIngredientRefs queues the three lookups validateRefs runs for one
// ingredient line: the unit's type, the ingredient's type and existence.
func queueIngredientRefs(m pgxmock.PgxPoolIface, unitID, ingredientID int, unitType string) {
	m.ExpectQuery(sqlUnitTypes).WithArgs([]int{unitID}).
		WillReturnRows(pgxmock.NewRows([]string{"id", "unit_type"}).AddRow(unitID, unitType))
	m.ExpectQuery(sqlIngUnitTypes).WithArgs([]int{ingredientID}).
		WillReturnRows(pgxmock.NewRows([]string{"id", "unit_type"}).AddRow(ingredientID, unitType))
	m.ExpectQuery(sqlIngredients).WithArgs([]int{ingredientID}).
		WillReturnRows(idRows(ingredientID))
}

// queueRecipeRefs queues the lookups of a recipe line: the unit's type (a
// recipe line is counted, so it must be a UNITS unit) and the recipe itself.
func queueRecipeRefs(m pgxmock.PgxPoolIface, unitID, recipeID int) {
	m.ExpectQuery(sqlUnitTypes).WithArgs([]int{unitID}).
		WillReturnRows(pgxmock.NewRows([]string{"id", "unit_type"}).AddRow(unitID, "UNITS"))
	m.ExpectQuery(sqlRecipes).WithArgs([]int{recipeID}).
		WillReturnRows(idRows(recipeID))
}
