package controllers

import (
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/pashagolub/pgxmock/v6"

	"podman-postgres/db"
	"podman-postgres/models"
)

var errBoom = errors.New("boom")

// SQL fragments matched by pgxmock (its default matcher uses regexp).
var (
	sqlList    = regexp.QuoteMeta("SELECT id, name, price, stock FROM products ORDER BY id")
	sqlGet     = regexp.QuoteMeta("SELECT id, name, price, stock FROM products WHERE id = $1")
	sqlInsert  = regexp.QuoteMeta("INSERT INTO products (name, price, stock) VALUES ($1, $2, $3)")
	sqlReplace = regexp.QuoteMeta("UPDATE products SET name = $2, price = $3, stock = $4")
	sqlDelete  = regexp.QuoteMeta("DELETE FROM products WHERE id = $1")
)

var productCols = []string{"id", "name", "price", "stock"}

func TestMain(m *testing.M) {
	log.SetOutput(io.Discard)
	if err := LoadTemplates("../views/index.html"); err != nil {
		log.Fatal(err)
	}
	os.Exit(m.Run())
}

// newMock installs a pgxmock pool as db.Pool. When the test ends it checks
// that every expectation was met and restores the previous pool.
func newMock(t *testing.T) pgxmock.PgxPoolIface {
	t.Helper()
	mock, err := pgxmock.NewPool()
	if err != nil {
		t.Fatalf("pgxmock.NewPool: %v", err)
	}
	prev := db.Pool
	db.Pool = mock
	t.Cleanup(func() {
		db.Pool = prev
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Error(err)
		}
	})
	return mock
}

// productRows builds a result set with one row per product.
func productRows(products ...models.Product) *pgxmock.Rows {
	rows := pgxmock.NewRows(productCols)
	for _, p := range products {
		rows.AddRow(p.ID, p.Name, p.Price, p.Stock)
	}
	return rows
}

// prod builds a models.Product.
func prod(id int, name string, price float64, stock int) models.Product {
	return models.Product{ID: id, Name: name, Price: price, Stock: stock}
}

// do runs handler h with the given method, {id} path value and body.
func do(h http.HandlerFunc, method, id, body string) *httptest.ResponseRecorder {
	var r io.Reader
	if body != "" {
		r = strings.NewReader(body)
	}
	req := httptest.NewRequest(method, "/api/products/"+id, r)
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

// ---- helpers ------------------------------------------------------------

func TestReadJSON(t *testing.T) {
	var p models.Product
	if err := readJSON(&http.Request{}, &p); err == nil || err.Error() != "empty body" {
		t.Fatalf("nil body: err = %v", err)
	}

	r := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"name":"a"} {"name":"b"}`))
	if err := readJSON(r, &p); err == nil || !strings.Contains(err.Error(), "single JSON object") {
		t.Fatalf("trailing data: err = %v", err)
	}

	r = httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"name":"ok","price":1,"stock":2}`))
	if err := readJSON(r, &p); err != nil || p.Name != "ok" {
		t.Fatalf("valid body: err = %v, p = %+v", err, p)
	}
}

func TestParseID(t *testing.T) {
	for in, ok := range map[string]bool{"1": true, "42": true, "0": false, "-3": false, "abc": false, "": false} {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.SetPathValue("id", in)
		_, err := parseID(req)
		if (err == nil) != ok {
			t.Errorf("parseID(%q) err = %v, want ok=%v", in, err, ok)
		}
	}
}

func TestValidateProduct(t *testing.T) {
	cases := map[string]models.Product{
		"":                   {Name: "Keyboard"},
		"name is required":   {Name: "  "},
		"price must be >= 0": {Name: "a", Price: -1},
		"stock must be >= 0": {Name: "a", Stock: -1},
	}
	for want, p := range cases {
		if got := validateProduct(p); got != want {
			t.Errorf("validateProduct(%+v) = %q, want %q", p, got, want)
		}
	}
}

// ---- Health -------------------------------------------------------------

func TestHealthUp(t *testing.T) {
	newMock(t).ExpectPing()
	var body healthResponse
	assertJSON(t, do(Health, http.MethodGet, "", ""), http.StatusOK, &body)
	if body.Status != "ok" || body.Checks["postgres"].Status != "up" {
		t.Fatalf("body = %+v", body)
	}
}

func TestHealthDown(t *testing.T) {
	newMock(t).ExpectPing().WillReturnError(errBoom)
	var body healthResponse
	assertJSON(t, do(Health, http.MethodGet, "", ""), http.StatusServiceUnavailable, &body)
	if body.Status != "down" || body.Checks["postgres"].Status != "down" {
		t.Fatalf("body = %+v", body)
	}
}

// ---- ListProducts -------------------------------------------------------

func TestListProducts(t *testing.T) {
	want := []models.Product{prod(1, "Keyboard", 50.5, 3), prod(2, "Mouse", 10, 0)}
	newMock(t).ExpectQuery(sqlList).WillReturnRows(productRows(want...))

	var got []models.Product
	assertJSON(t, do(ListProducts, http.MethodGet, "", ""), http.StatusOK, &got)
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestListProductsEmptyIsArray(t *testing.T) {
	newMock(t).ExpectQuery(sqlList).WillReturnRows(productRows())
	rec := do(ListProducts, http.MethodGet, "", "")
	if strings.TrimSpace(rec.Body.String()) != "[]" {
		t.Fatalf("body = %q, want []", rec.Body)
	}
}

func TestListProductsErrors(t *testing.T) {
	cases := map[string]func(pgxmock.PgxPoolIface){
		"query": func(m pgxmock.PgxPoolIface) {
			m.ExpectQuery(sqlList).WillReturnError(errBoom)
		},
		"scan": func(m pgxmock.PgxPoolIface) {
			// a text id cannot be scanned into an int
			m.ExpectQuery(sqlList).WillReturnRows(pgxmock.NewRows(productCols).AddRow("x", "a", 1.0, 1))
		},
		"iter": func(m pgxmock.PgxPoolIface) {
			m.ExpectQuery(sqlList).WillReturnRows(productRows(prod(1, "a", 1, 1)).CloseError(errBoom))
		},
	}
	for name, expect := range cases {
		t.Run(name, func(t *testing.T) {
			expect(newMock(t))
			assertError(t, do(ListProducts, http.MethodGet, "", ""), http.StatusInternalServerError, "internal server error")
		})
	}
}

// ---- GetProduct ---------------------------------------------------------

func TestGetProduct(t *testing.T) {
	want := prod(7, "Keyboard", 50.5, 3)
	newMock(t).ExpectQuery(sqlGet).WithArgs(7).WillReturnRows(productRows(want))

	var got models.Product
	assertJSON(t, do(GetProduct, http.MethodGet, "7", ""), http.StatusOK, &got)
	if got != want {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestGetProductBadID(t *testing.T) {
	newMock(t) // the database must not be queried
	assertError(t, do(GetProduct, http.MethodGet, "abc", ""), http.StatusBadRequest, "id must be a positive integer")
}

func TestGetProductErrors(t *testing.T) {
	cases := []struct {
		name   string
		err    error
		status int
		msg    string
	}{
		{"not found", pgx.ErrNoRows, http.StatusNotFound, "product not found"},
		{"db error", errBoom, http.StatusInternalServerError, "internal server error"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			newMock(t).ExpectQuery(sqlGet).WithArgs(9).WillReturnError(tc.err)
			assertError(t, do(GetProduct, http.MethodGet, "9", ""), tc.status, tc.msg)
		})
	}
}

// ---- CreateProduct ------------------------------------------------------

func TestCreateProduct(t *testing.T) {
	newMock(t).ExpectQuery(sqlInsert).WithArgs("Keyboard", 50.5, 3).
		WillReturnRows(productRows(prod(1, "Keyboard", 50.5, 3)))

	rec := do(CreateProduct, http.MethodPost, "", `{"name":"Keyboard","price":50.5,"stock":3}`)
	var got models.Product
	assertJSON(t, rec, http.StatusCreated, &got)
	if got.ID != 1 || rec.Header().Get("Location") != "/api/products/1" {
		t.Fatalf("got %+v, location %q", got, rec.Header().Get("Location"))
	}
}

func TestCreateProductInvalidBody(t *testing.T) {
	cases := map[string]string{
		`{"nme":"x"}`:             "unknown field",
		`{"name":"","price":1}`:   "name is required",
		`{"name":"a","stock":-1}`: "stock must be >= 0",
	}
	for body, msg := range cases {
		t.Run(msg, func(t *testing.T) {
			newMock(t) // the database must not be queried
			assertError(t, do(CreateProduct, http.MethodPost, "", body), http.StatusBadRequest, msg)
		})
	}
}

func TestCreateProductDBError(t *testing.T) {
	newMock(t).ExpectQuery(sqlInsert).WithArgs("a", 1.0, 1).WillReturnError(errBoom)
	assertError(t, do(CreateProduct, http.MethodPost, "", `{"name":"a","price":1,"stock":1}`),
		http.StatusInternalServerError, "internal server error")
}

// ---- ReplaceProduct -----------------------------------------------------

func TestReplaceProduct(t *testing.T) {
	want := prod(1, "Keyboard RGB", 80, 5)
	newMock(t).ExpectQuery(sqlReplace).WithArgs(1, "Keyboard RGB", 80.0, 5).WillReturnRows(productRows(want))

	var got models.Product
	assertJSON(t, do(ReplaceProduct, http.MethodPut, "1", `{"name":"Keyboard RGB","price":80,"stock":5}`), http.StatusOK, &got)
	if got != want {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestReplaceProductInvalidRequest(t *testing.T) {
	cases := []struct{ name, id, body, msg string }{
		{"bad id", "x", `{"name":"a"}`, "id must be a positive integer"},
		{"bad json", "1", `{`, "invalid JSON body"},
		{"invalid", "1", `{"name":"a","price":-1}`, "price must be >= 0"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			newMock(t) // the database must not be queried
			assertError(t, do(ReplaceProduct, http.MethodPut, tc.id, tc.body), http.StatusBadRequest, tc.msg)
		})
	}
}

func TestReplaceProductDBErrors(t *testing.T) {
	cases := []struct {
		name   string
		err    error
		status int
		msg    string
	}{
		{"not found", pgx.ErrNoRows, http.StatusNotFound, "product not found"},
		{"db error", errBoom, http.StatusInternalServerError, "internal server error"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			newMock(t).ExpectQuery(sqlReplace).WithArgs(1, "a", 1.0, 1).WillReturnError(tc.err)
			assertError(t, do(ReplaceProduct, http.MethodPut, "1", `{"name":"a","price":1,"stock":1}`), tc.status, tc.msg)
		})
	}
}

// ---- UpdateProduct (PATCH) ----------------------------------------------

func TestUpdateProductAllFields(t *testing.T) {
	want := prod(3, "New", 9.5, 4)
	newMock(t).
		ExpectQuery(regexp.QuoteMeta("UPDATE products SET name = $1, price = $2, stock = $3 WHERE id = $4")).
		WithArgs("New", 9.5, 4, 3).
		WillReturnRows(productRows(want))

	var got models.Product
	assertJSON(t, do(UpdateProduct, http.MethodPatch, "3", `{"name":"New","price":9.5,"stock":4}`), http.StatusOK, &got)
	if got != want {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestUpdateProductSingleField(t *testing.T) {
	newMock(t).
		ExpectQuery(regexp.QuoteMeta("UPDATE products SET stock = $1 WHERE id = $2")).
		WithArgs(10, 1).
		WillReturnRows(productRows(prod(1, "Keyboard", 50.5, 10)))

	var got models.Product
	assertJSON(t, do(UpdateProduct, http.MethodPatch, "1", `{"stock":10}`), http.StatusOK, &got)
	if got.Stock != 10 || got.Name != "Keyboard" {
		t.Fatalf("got %+v", got)
	}
}

func TestUpdateProductInvalidRequest(t *testing.T) {
	cases := []struct{ name, id, body, msg string }{
		{"bad id", "0", `{"stock":1}`, "id must be a positive integer"},
		{"bad json", "1", `{"color":"red"}`, "invalid JSON body"},
		{"empty name", "1", `{"name":" "}`, "name is required"},
		{"negative price", "1", `{"price":-1}`, "price must be >= 0"},
		{"negative stock", "1", `{"stock":-1}`, "stock must be >= 0"},
		{"no fields", "1", `{}`, "no fields to update"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			newMock(t) // the database must not be queried
			assertError(t, do(UpdateProduct, http.MethodPatch, tc.id, tc.body), http.StatusBadRequest, tc.msg)
		})
	}
}

func TestUpdateProductDBErrors(t *testing.T) {
	cases := []struct {
		name   string
		err    error
		status int
		msg    string
	}{
		{"not found", pgx.ErrNoRows, http.StatusNotFound, "product not found"},
		{"db error", errBoom, http.StatusInternalServerError, "internal server error"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			newMock(t).ExpectQuery(regexp.QuoteMeta("UPDATE products SET stock = $1 WHERE id = $2")).
				WithArgs(1, 1).WillReturnError(tc.err)
			assertError(t, do(UpdateProduct, http.MethodPatch, "1", `{"stock":1}`), tc.status, tc.msg)
		})
	}
}

// ---- DeleteProduct ------------------------------------------------------

func TestDeleteProduct(t *testing.T) {
	newMock(t).ExpectExec(sqlDelete).WithArgs(1).WillReturnResult(pgxmock.NewResult("DELETE", 1))

	rec := do(DeleteProduct, http.MethodDelete, "1", "")
	if rec.Code != http.StatusNoContent || rec.Body.Len() != 0 {
		t.Fatalf("status = %d body = %q", rec.Code, rec.Body)
	}
}

func TestDeleteProductBadID(t *testing.T) {
	newMock(t) // the database must not be queried
	assertError(t, do(DeleteProduct, http.MethodDelete, "abc", ""), http.StatusBadRequest, "id must be a positive integer")
}

func TestDeleteProductDBError(t *testing.T) {
	newMock(t).ExpectExec(sqlDelete).WithArgs(1).WillReturnError(errBoom)
	assertError(t, do(DeleteProduct, http.MethodDelete, "1", ""), http.StatusInternalServerError, "internal server error")
}

func TestDeleteProductNotFound(t *testing.T) {
	newMock(t).ExpectExec(sqlDelete).WithArgs(1).WillReturnResult(pgxmock.NewResult("DELETE", 0))
	assertError(t, do(DeleteProduct, http.MethodDelete, "1", ""), http.StatusNotFound, "product not found")
}
