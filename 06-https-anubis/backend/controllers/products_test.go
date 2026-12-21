package controllers

import (
	"net/http"
	"net/http/httptest"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/pashagolub/pgxmock/v6"

	"https-anubis/models"
)

// SQL fragments matched by pgxmock (its default matcher uses regexp).
var (
	sqlList       = regexp.QuoteMeta("SELECT id, code, name, price, stock FROM products ORDER BY id")
	sqlGet        = regexp.QuoteMeta("SELECT id, code, name, price, stock FROM products WHERE id = $1")
	sqlInsertAuto = regexp.QuoteMeta("INSERT INTO products (name, price, stock) VALUES ($1, $2, $3)")
	sqlInsertCode = regexp.QuoteMeta("INSERT INTO products (code, name, price, stock) VALUES ($1, $2, $3, $4)")
	sqlSetval     = regexp.QuoteMeta("SELECT setval('products_code_seq', GREATEST((SELECT last_value FROM products_code_seq), $1))")
	sqlDelete     = regexp.QuoteMeta("DELETE FROM products WHERE id = $1")
	sqlPatchStock = regexp.QuoteMeta("UPDATE products SET stock = $1 WHERE id = $2 RETURNING id, code, name, price, stock")
	// Create/PATCH check the name in Go before writing (no unique index backs it).
	sqlNameTaken       = regexp.QuoteMeta("SELECT EXISTS(SELECT 1 FROM products WHERE lower(name) = lower($1))")
	sqlNameTakenExcept = regexp.QuoteMeta("SELECT EXISTS(SELECT 1 FROM products WHERE lower(name) = lower($1) AND id <> $2)")
	errUniqueCode      = &pgconn.PgError{Code: "23505", ConstraintName: "products_code_key"}
	errUniqueName      = &pgconn.PgError{Code: "23505", ConstraintName: "products_name_lower_key"}
	errForeignKey      = &pgconn.PgError{Code: "23503", ConstraintName: "sales_items_product_id_fkey"}
	productCols        = []string{"id", "code", "name", "price", "stock"}
	keyboard           = prod(1, "1001", "Keyboard", 50.5, 3)
)

// nameFree queues the CreateProduct nameTaken check (name free → false).
func nameFree(m pgxmock.PgxPoolIface, name string) {
	m.ExpectQuery(sqlNameTaken).WithArgs(name).
		WillReturnRows(pgxmock.NewRows([]string{"exists"}).AddRow(false))
}

// nameFreeExcept queues the UpdateProduct nameTaken check (skips own id).
func nameFreeExcept(m pgxmock.PgxPoolIface, name string, id int) {
	m.ExpectQuery(sqlNameTakenExcept).WithArgs(name, id).
		WillReturnRows(pgxmock.NewRows([]string{"exists"}).AddRow(false))
}

// prod builds a models.Product.
func prod(id int, code, name string, price float64, stock int) models.Product {
	return models.Product{ID: id, Code: code, Name: name, Price: price, Stock: stock}
}

// productRows builds a result set with one row per product.
func productRows(products ...models.Product) *pgxmock.Rows {
	rows := pgxmock.NewRows(productCols)
	for _, p := range products {
		rows.AddRow(p.ID, p.Code, p.Name, p.Price, p.Stock)
	}
	return rows
}

func TestValidateProduct(t *testing.T) {
	cases := []struct {
		p    models.Product
		want string
	}{
		{models.Product{Name: "Keyboard"}, ""},               // code is optional
		{models.Product{Code: "0042", Name: "Keyboard"}, ""}, // leading zeros allowed
		{models.Product{Code: "A-1", Name: "a"}, "code must contain only digits"},
		{models.Product{Name: "  "}, "name is required"},
		{models.Product{Name: "a", Price: -1}, "price must be >= 0"},
		{models.Product{Name: "a", Stock: -1}, "stock must be >= 0"},
	}
	for _, tc := range cases {
		if got := validateProduct(tc.p); got != tc.want {
			t.Errorf("validateProduct(%+v) = %q, want %q", tc.p, got, tc.want)
		}
	}
}

func TestKeepCodeSequenceAhead(t *testing.T) {
	newMock(t).ExpectExec(sqlSetval).WithArgs(int64(42)).WillReturnResult(pgxmock.NewResult("SELECT", 1))
	keepCodeSequenceAhead(t.Context(), "042")
}

func TestKeepCodeSequenceAheadIgnoresErrors(t *testing.T) {
	newMock(t).ExpectExec(sqlSetval).WithArgs(int64(7)).WillReturnError(errBoom)
	keepCodeSequenceAhead(t.Context(), "7") // best effort: must not panic or fail
}

func TestKeepCodeSequenceAheadHugeCode(t *testing.T) {
	newMock(t) // too big for int64: the sequence is not touched
	keepCodeSequenceAhead(t.Context(), strings.Repeat("9", 30))
}

// ---- ListProducts -------------------------------------------------------

func TestListProducts(t *testing.T) {
	want := []models.Product{keyboard, prod(2, "1002", "Mouse", 10, 0)}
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
			m.ExpectQuery(sqlList).WillReturnRows(pgxmock.NewRows(productCols).AddRow("x", "1", "a", 1.0, 1))
		},
		"iterate": func(m pgxmock.PgxPoolIface) {
			m.ExpectQuery(sqlList).WillReturnRows(productRows(keyboard).CloseError(errBoom))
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
	newMock(t).ExpectQuery(sqlGet).WithArgs(1).WillReturnRows(productRows(keyboard))

	var got models.Product
	assertJSON(t, do(GetProduct, http.MethodGet, "1", ""), http.StatusOK, &got)
	if got != keyboard {
		t.Fatalf("got %+v, want %+v", got, keyboard)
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

func TestCreateProductGeneratedCode(t *testing.T) {
	// Without code the sequence fallback generates it: no setval afterwards.
	mock := newMock(t)
	nameFree(mock, "Keyboard")
	mock.ExpectQuery(sqlInsertAuto).WithArgs("Keyboard", 50.5, 3).WillReturnRows(productRows(keyboard))

	rec := do(CreateProduct, http.MethodPost, "", `{"name":"Keyboard","price":50.5,"stock":3}`)
	var got models.Product
	assertJSON(t, rec, http.StatusCreated, &got)
	if got != keyboard || rec.Header().Get("Location") != "/api/products/1" {
		t.Fatalf("got %+v, location %q", got, rec.Header().Get("Location"))
	}
}

func TestCreateProductExplicitCode(t *testing.T) {
	want := prod(5, "0042", "Mouse", 10, 1)
	mock := newMock(t)
	nameFree(mock, "Mouse")
	mock.ExpectQuery(sqlInsertCode).WithArgs("0042", "Mouse", 10.0, 1).WillReturnRows(productRows(want))
	mock.ExpectExec(sqlSetval).WithArgs(int64(42)).WillReturnResult(pgxmock.NewResult("SELECT", 1))

	rec := do(CreateProduct, http.MethodPost, "", `{"code":"0042","name":"Mouse","price":10,"stock":1}`)
	var got models.Product
	assertJSON(t, rec, http.StatusCreated, &got)
	if got != want || rec.Header().Get("Location") != "/api/products/5" {
		t.Fatalf("got %+v, location %q", got, rec.Header().Get("Location"))
	}
}

func TestCreateProductInvalidBody(t *testing.T) {
	cases := map[string]string{
		`{"nme":"x"}`:               "unknown field",
		`{"code":"x1","name":"a"}`:  "code must contain only digits",
		`{"name":"","price":1}`:     "name is required",
		`{"name":"a","price":-1}`:   "price must be >= 0",
		`{"name":"a","stock":-1}`:   "stock must be >= 0",
		`{"name":"a"} {"name":"b"}`: "single JSON object",
	}
	for body, msg := range cases {
		t.Run(msg, func(t *testing.T) {
			newMock(t) // the database must not be queried
			assertError(t, do(CreateProduct, http.MethodPost, "", body), http.StatusBadRequest, msg)
		})
	}
}

func TestCreateProductDBErrors(t *testing.T) {
	cases := []struct {
		name  string
		setup func(m pgxmock.PgxPoolIface)
		// the insert is only reached when the name check passed
		insert bool
		status int
		msg    string
	}{
		{"name check fails", func(m pgxmock.PgxPoolIface) {
			m.ExpectQuery(sqlNameTaken).WithArgs("a").WillReturnError(errBoom)
		}, false, http.StatusInternalServerError, "internal server error"},
		{"name taken", func(m pgxmock.PgxPoolIface) {
			m.ExpectQuery(sqlNameTaken).WithArgs("a").
				WillReturnRows(pgxmock.NewRows([]string{"exists"}).AddRow(true))
		}, false, http.StatusConflict, "name already exists"},
		{"duplicate name on insert", func(m pgxmock.PgxPoolIface) {
			// race: another request took the name between check and insert
			nameFree(m, "a")
		}, true, http.StatusConflict, "name already exists"},
		{"duplicate code", func(m pgxmock.PgxPoolIface) {
			nameFree(m, "a")
		}, true, http.StatusConflict, "code already exists"},
		{"db error", func(m pgxmock.PgxPoolIface) {
			nameFree(m, "a")
		}, true, http.StatusInternalServerError, "internal server error"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			mock := newMock(t)
			tc.setup(mock)
			if tc.insert {
				// no setval expected: the insert failed
				var err error
				switch tc.msg {
				case "name already exists":
					err = errUniqueName
				case "code already exists":
					err = errUniqueCode
				default:
					err = errBoom
				}
				mock.ExpectQuery(sqlInsertCode).WithArgs("1001", "a", 1.0, 1).WillReturnError(err)
			}
			assertError(t, do(CreateProduct, http.MethodPost, "", `{"code":"1001","name":"a","price":1,"stock":1}`), tc.status, tc.msg)
		})
	}
}

// ---- UpdateProduct (PATCH) ----------------------------------------------

func TestUpdateProductAllFields(t *testing.T) {
	want := prod(3, "0077", "New", 9.5, 4)
	mock := newMock(t)
	// The name is checked in Go first (excluding the row being patched).
	nameFreeExcept(mock, "New", 3)
	// SET order follows the handler: name, price, code, stock.
	mock.ExpectQuery(regexp.QuoteMeta("UPDATE products SET name = $1, price = $2, code = $3, stock = $4 WHERE id = $5")).
		WithArgs("New", 9.5, "0077", 4, 3).
		WillReturnRows(productRows(want))
	mock.ExpectExec(sqlSetval).WithArgs(int64(77)).WillReturnResult(pgxmock.NewResult("SELECT", 1))

	var got models.Product
	assertJSON(t, do(UpdateProduct, http.MethodPatch, "3", `{"code":"0077","name":"New","price":9.5,"stock":4}`), http.StatusOK, &got)
	if got != want {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestUpdateProductNameTaken(t *testing.T) {
	// Another product owns the name → 409 without touching the row.
	newMock(t).ExpectQuery(sqlNameTakenExcept).WithArgs("Keyboard", 5).
		WillReturnRows(pgxmock.NewRows([]string{"exists"}).AddRow(true))

	assertError(t, do(UpdateProduct, http.MethodPatch, "5", `{"name":"Keyboard"}`),
		http.StatusConflict, "name already exists")
}

func TestUpdateProductNameCheckFails(t *testing.T) {
	newMock(t).ExpectQuery(sqlNameTakenExcept).WithArgs("Keyboard", 5).WillReturnError(errBoom)
	assertError(t, do(UpdateProduct, http.MethodPatch, "5", `{"name":"Keyboard"}`),
		http.StatusInternalServerError, "internal server error")
}

func TestUpdateProductSingleField(t *testing.T) {
	// Without code in the patch the sequence is not touched.
	newMock(t).ExpectQuery(sqlPatchStock).WithArgs(10, 1).
		WillReturnRows(productRows(prod(1, "1001", "Keyboard", 50.5, 10)))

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
		{"bad code", "1", `{"code":"12a"}`, "code must contain only digits"},
		{"empty code", "1", `{"code":""}`, "code must contain only digits"},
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
		{"duplicate code", errUniqueCode, http.StatusConflict, "code already exists"},
		{"not found", pgx.ErrNoRows, http.StatusNotFound, "product not found"},
		{"db error", errBoom, http.StatusInternalServerError, "internal server error"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			// no setval expected: the update failed
			newMock(t).ExpectQuery(regexp.QuoteMeta("UPDATE products SET code = $1 WHERE id = $2")).
				WithArgs("5", 1).WillReturnError(tc.err)
			assertError(t, do(UpdateProduct, http.MethodPatch, "1", `{"code":"5"}`), tc.status, tc.msg)
		})
	}
}

func TestUpdateProductDuplicateNameRace(t *testing.T) {
	// The name check passed but the UPDATE still hit a unique constraint.
	mock := newMock(t)
	mock.ExpectQuery(sqlNameTakenExcept).WithArgs("Other", 1).
		WillReturnRows(pgxmock.NewRows([]string{"exists"}).AddRow(false))
	mock.ExpectQuery(regexp.QuoteMeta("UPDATE products SET name = $1 WHERE id = $2")).
		WithArgs("Other", 1).WillReturnError(errUniqueName)

	assertError(t, do(UpdateProduct, http.MethodPatch, "1", `{"name":"Other"}`),
		http.StatusConflict, "name already exists")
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

func TestDeleteProductHasSales(t *testing.T) {
	// A sale still references the product (FK 23503) → 409, nothing deleted.
	newMock(t).ExpectExec(sqlDelete).WithArgs(1).WillReturnError(errForeignKey)
	assertError(t, do(DeleteProduct, http.MethodDelete, "1", ""),
		http.StatusConflict, "product has sales and cannot be deleted")
}

// ---- Lookup parameters (?code= ?name= ?like=) ---------------------------

// doURL runs handler h against an arbitrary URL (query string included).
func doURL(h http.HandlerFunc, method, url string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, url, nil)
	rec := httptest.NewRecorder()
	h(rec, req)
	return rec
}

func TestListProductsByCode(t *testing.T) {
	newMock(t).ExpectQuery(regexp.QuoteMeta("WHERE code = $1")).
		WithArgs("1001").WillReturnRows(productRows(keyboard))

	var got []models.Product
	assertJSON(t, doURL(ListProducts, http.MethodGet, "/api/products?code=1001"),
		http.StatusOK, &got)
	if len(got) != 1 || got[0] != keyboard {
		t.Fatalf("got %+v", got)
	}
}

func TestListProductsByCodeRejectsNonDigits(t *testing.T) {
	newMock(t) // rejected before the database
	assertError(t, doURL(ListProducts, http.MethodGet, "/api/products?code=abc"),
		http.StatusBadRequest, "code must contain only digits")
}

func TestListProductsByName(t *testing.T) {
	newMock(t).ExpectQuery(regexp.QuoteMeta("lower(name) = lower($1)")).
		WithArgs("Keyboard").WillReturnRows(productRows(keyboard))

	var got []models.Product
	assertJSON(t, doURL(ListProducts, http.MethodGet, "/api/products?name=Keyboard"),
		http.StatusOK, &got)
	if len(got) != 1 || got[0] != keyboard {
		t.Fatalf("got %+v", got)
	}
}

func TestListProductsLikeEscapesAndLimits(t *testing.T) {
	// The term is wrapped in %…% and LIKE wildcards are escaped; capped at 20.
	newMock(t).ExpectQuery(regexp.QuoteMeta("name ILIKE $1")).
		WithArgs(`%key\%\_b%`).WillReturnRows(productRows(keyboard))

	var got []models.Product
	// %25 and %5F decode to the literal % and _ of the search term.
	assertJSON(t, doURL(ListProducts, http.MethodGet, "/api/products?like=key%25%5Fb"),
		http.StatusOK, &got)
	if len(got) != 1 {
		t.Fatalf("got %+v", got)
	}
}
