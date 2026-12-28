package product

import (
	"net/http"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/pashagolub/pgxmock/v6"
)

// The tests drive the whole slice (handler → service → repository) over a
// mocked pool, the same way api.NewHandler wires it in production: what is
// asserted is the HTTP answer, because that is the contract the frontend
// sees.

// ---- validate -----------------------------------------------------------

func TestValidate(t *testing.T) {
	cases := []struct {
		p    Product
		want string
	}{
		{Product{Name: "Keyboard"}, ""},               // code is optional
		{Product{Code: "0042", Name: "Keyboard"}, ""}, // leading zeros allowed
		{Product{Code: "A-1", Name: "a"}, "code must contain only digits"},
		{Product{Name: "  "}, "name is required"},
		{Product{Name: "a", Price: -1}, "price must be >= 0"},
		{Product{Name: "a", Stock: -1}, "stock must be >= 0"},
	}
	for _, tc := range cases {
		if got := validate(tc.p); got != tc.want {
			t.Errorf("validate(%+v) = %q, want %q", tc.p, got, tc.want)
		}
	}
}

// ---- keepSequenceAhead --------------------------------------------------

func TestKeepSequenceAhead(t *testing.T) {
	mock := newMock(t)
	mock.ExpectExec(sqlSetval).WithArgs(int64(42)).WillReturnResult(pgxmock.NewResult("SELECT", 1))
	NewRepository(mock).keepSequenceAhead(t.Context(), "042")
}

func TestKeepSequenceAheadIgnoresErrors(t *testing.T) {
	mock := newMock(t)
	mock.ExpectExec(sqlSetval).WithArgs(int64(7)).WillReturnError(errBoom)
	NewRepository(mock).keepSequenceAhead(t.Context(), "7") // best effort: must not panic or fail
}

func TestKeepSequenceAheadHugeCode(t *testing.T) {
	mock := newMock(t) // too big for int64: the sequence is not touched
	NewRepository(mock).keepSequenceAhead(t.Context(), strings.Repeat("9", 30))
}

// ---- List ---------------------------------------------------------------

func TestList(t *testing.T) {
	want := []Product{keyboard, prod(2, "1002", "Mouse", 10, 0)}
	mock := newMock(t)
	mock.ExpectQuery(sqlList).WillReturnRows(productRows(want...))

	var got []Product
	assertJSON(t, do(newTestHandler(mock).List, http.MethodGet, "/api/products", "", ""),
		http.StatusOK, &got)
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestListEmptyIsArray(t *testing.T) {
	mock := newMock(t)
	mock.ExpectQuery(sqlList).WillReturnRows(productRows())

	rec := do(newTestHandler(mock).List, http.MethodGet, "/api/products", "", "")
	if strings.TrimSpace(rec.Body.String()) != "[]" {
		t.Fatalf("body = %q, want []", rec.Body)
	}
}

func TestListErrors(t *testing.T) {
	cases := map[string]func(m pgxmock.PgxPoolIface){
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
			mock := newMock(t)
			expect(mock)
			assertError(t, do(newTestHandler(mock).List, http.MethodGet, "/api/products", "", ""),
				http.StatusInternalServerError, "internal server error")
		})
	}
}

// ---- Get ----------------------------------------------------------------

func TestGet(t *testing.T) {
	mock := newMock(t)
	mock.ExpectQuery(sqlGet).WithArgs(1).WillReturnRows(productRows(keyboard))

	var got Product
	assertJSON(t, do(newTestHandler(mock).Get, http.MethodGet, "/api/products/1", "1", ""),
		http.StatusOK, &got)
	if got != keyboard {
		t.Fatalf("got %+v, want %+v", got, keyboard)
	}
}

func TestGetBadID(t *testing.T) {
	mock := newMock(t) // the database must not be queried
	assertError(t, do(newTestHandler(mock).Get, http.MethodGet, "/api/products/abc", "abc", ""),
		http.StatusBadRequest, "id must be a positive integer")
}

func TestGetErrors(t *testing.T) {
	cases := []struct {
		name   string
		expect func(m pgxmock.PgxPoolIface)
		status int
		msg    string
	}{
		{"not found", func(m pgxmock.PgxPoolIface) {
			m.ExpectQuery(sqlGet).WithArgs(9).WillReturnError(pgx.ErrNoRows)
		}, http.StatusNotFound, "product not found"},
		{"db error", func(m pgxmock.PgxPoolIface) {
			m.ExpectQuery(sqlGet).WithArgs(9).WillReturnError(errBoom)
		}, http.StatusInternalServerError, "internal server error"},
		{"scan error", func(m pgxmock.PgxPoolIface) {
			// a text id cannot be scanned into an int
			m.ExpectQuery(sqlGet).WithArgs(9).
				WillReturnRows(pgxmock.NewRows(productCols).AddRow("x", "1", "a", 1.0, 1))
		}, http.StatusInternalServerError, "internal server error"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			mock := newMock(t)
			tc.expect(mock)
			assertError(t, do(newTestHandler(mock).Get, http.MethodGet, "/api/products/9", "9", ""),
				tc.status, tc.msg)
		})
	}
}

// ---- Create -------------------------------------------------------------

func TestCreateGeneratedCode(t *testing.T) {
	// Without code the sequence fallback generates it: no setval afterwards.
	mock := newMock(t)
	nameFree(mock, "Keyboard")
	mock.ExpectQuery(sqlInsertAuto).WithArgs("Keyboard", 50.5, 3).WillReturnRows(productRows(keyboard))

	rec := do(newTestHandler(mock).Create, http.MethodPost, "/api/products", "",
		`{"name":"Keyboard","price":50.5,"stock":3}`)
	var got Product
	assertJSON(t, rec, http.StatusCreated, &got)
	if got != keyboard || rec.Header().Get("Location") != "/api/products/1" {
		t.Fatalf("got %+v, location %q", got, rec.Header().Get("Location"))
	}
}

func TestCreateExplicitCode(t *testing.T) {
	want := prod(5, "0042", "Mouse", 10, 1)
	mock := newMock(t)
	nameFree(mock, "Mouse")
	mock.ExpectQuery(sqlInsertCode).WithArgs("0042", "Mouse", 10.0, 1).WillReturnRows(productRows(want))
	mock.ExpectExec(sqlSetval).WithArgs(int64(42)).WillReturnResult(pgxmock.NewResult("SELECT", 1))

	rec := do(newTestHandler(mock).Create, http.MethodPost, "/api/products", "",
		`{"code":"0042","name":"Mouse","price":10,"stock":1}`)
	var got Product
	assertJSON(t, rec, http.StatusCreated, &got)
	if got != want || rec.Header().Get("Location") != "/api/products/5" {
		t.Fatalf("got %+v, location %q", got, rec.Header().Get("Location"))
	}
}

func TestCreateInvalidBody(t *testing.T) {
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
			mock := newMock(t) // the database must not be queried
			assertError(t, do(newTestHandler(mock).Create, http.MethodPost, "/api/products", "", body),
				http.StatusBadRequest, msg)
		})
	}
}

func TestCreateDBErrors(t *testing.T) {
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
			assertError(t,
				do(newTestHandler(mock).Create, http.MethodPost, "/api/products", "",
					`{"code":"1001","name":"a","price":1,"stock":1}`),
				tc.status, tc.msg)
		})
	}
}

// ---- Update (PATCH) -----------------------------------------------------

func TestUpdateAllFields(t *testing.T) {
	want := prod(3, "0077", "New", 9.5, 4)
	mock := newMock(t)
	// The name is checked in Go first (excluding the row being patched).
	nameFreeExcept(mock, "New", 3)
	// SET order follows the repository: name, price, code, stock.
	mock.ExpectQuery(regexp.QuoteMeta("UPDATE products SET name = $1, price = $2, code = $3, stock = $4 WHERE id = $5")).
		WithArgs("New", 9.5, "0077", 4, 3).
		WillReturnRows(productRows(want))
	mock.ExpectExec(sqlSetval).WithArgs(int64(77)).WillReturnResult(pgxmock.NewResult("SELECT", 1))

	var got Product
	assertJSON(t,
		do(newTestHandler(mock).Update, http.MethodPatch, "/api/products/3", "3",
			`{"code":"0077","name":"New","price":9.5,"stock":4}`),
		http.StatusOK, &got)
	if got != want {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestUpdateNameTaken(t *testing.T) {
	// Another product owns the name → 409 without touching the row.
	mock := newMock(t)
	mock.ExpectQuery(sqlNameTakenExcept).WithArgs("Keyboard", 5).
		WillReturnRows(pgxmock.NewRows([]string{"exists"}).AddRow(true))

	assertError(t,
		do(newTestHandler(mock).Update, http.MethodPatch, "/api/products/5", "5", `{"name":"Keyboard"}`),
		http.StatusConflict, "name already exists")
}

func TestUpdateNameCheckFails(t *testing.T) {
	mock := newMock(t)
	mock.ExpectQuery(sqlNameTakenExcept).WithArgs("Keyboard", 5).WillReturnError(errBoom)
	assertError(t,
		do(newTestHandler(mock).Update, http.MethodPatch, "/api/products/5", "5", `{"name":"Keyboard"}`),
		http.StatusInternalServerError, "internal server error")
}

func TestUpdateSingleField(t *testing.T) {
	// Without code in the patch the sequence is not touched.
	mock := newMock(t)
	mock.ExpectQuery(regexp.QuoteMeta("UPDATE products SET stock = $1 WHERE id = $2")).
		WithArgs(10, 1).
		WillReturnRows(productRows(prod(1, "1001", "Keyboard", 50.5, 10)))

	var got Product
	assertJSON(t,
		do(newTestHandler(mock).Update, http.MethodPatch, "/api/products/1", "1", `{"stock":10}`),
		http.StatusOK, &got)
	if got.Stock != 10 || got.Name != "Keyboard" {
		t.Fatalf("got %+v", got)
	}
}

func TestUpdateInvalidRequest(t *testing.T) {
	cases := []struct{ name, id, body, msg string }{
		{"bad id", "0", `{"stock":1}`, "id must be a positive integer"},
		{"bad json", "1", `{"color":"red"}`, "invalid JSON body"},
		{"empty name", "1", `{"name":" "}`, "name is required"},
		{"negative price", "1", `{"price":-1}`, "price must be >= 0"},
		{"bad code", "1", `{"code":"12a"}`, "code must contain only digits"},
		{"empty code", "1", `{"code":""}`, "code must contain only digits"},
		{"negative stock", "1", `{"stock":-1}`, "stock must be >= 0"},
		{"no fields", "1", `{}`, "no fields to update (send code, name, price and/or stock)"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			mock := newMock(t) // the database must not be queried
			assertError(t,
				do(newTestHandler(mock).Update, http.MethodPatch, "/api/products/"+tc.id, tc.id, tc.body),
				http.StatusBadRequest, tc.msg)
		})
	}
}

func TestUpdateDBErrors(t *testing.T) {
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
			mock := newMock(t)
			mock.ExpectQuery(regexp.QuoteMeta("UPDATE products SET code = $1 WHERE id = $2")).
				WithArgs("5", 1).WillReturnError(tc.err)
			assertError(t,
				do(newTestHandler(mock).Update, http.MethodPatch, "/api/products/1", "1", `{"code":"5"}`),
				tc.status, tc.msg)
		})
	}
}

func TestUpdateDuplicateNameRace(t *testing.T) {
	// The name check passed but the UPDATE still hit a unique constraint.
	mock := newMock(t)
	mock.ExpectQuery(sqlNameTakenExcept).WithArgs("Other", 1).
		WillReturnRows(pgxmock.NewRows([]string{"exists"}).AddRow(false))
	mock.ExpectQuery(regexp.QuoteMeta("UPDATE products SET name = $1 WHERE id = $2")).
		WithArgs("Other", 1).WillReturnError(errUniqueName)

	assertError(t,
		do(newTestHandler(mock).Update, http.MethodPatch, "/api/products/1", "1", `{"name":"Other"}`),
		http.StatusConflict, "name already exists")
}

// ---- Delete -------------------------------------------------------------

func TestDelete(t *testing.T) {
	mock := newMock(t)
	mock.ExpectExec(sqlDelete).WithArgs(1).WillReturnResult(pgxmock.NewResult("DELETE", 1))

	rec := do(newTestHandler(mock).Delete, http.MethodDelete, "/api/products/1", "1", "")
	if rec.Code != http.StatusNoContent || rec.Body.Len() != 0 {
		t.Fatalf("status = %d body = %q", rec.Code, rec.Body)
	}
}

func TestDeleteBadID(t *testing.T) {
	mock := newMock(t) // the database must not be queried
	assertError(t, do(newTestHandler(mock).Delete, http.MethodDelete, "/api/products/abc", "abc", ""),
		http.StatusBadRequest, "id must be a positive integer")
}

func TestDeleteDBError(t *testing.T) {
	mock := newMock(t)
	mock.ExpectExec(sqlDelete).WithArgs(1).WillReturnError(errBoom)
	assertError(t, do(newTestHandler(mock).Delete, http.MethodDelete, "/api/products/1", "1", ""),
		http.StatusInternalServerError, "internal server error")
}

func TestDeleteNotFound(t *testing.T) {
	mock := newMock(t)
	mock.ExpectExec(sqlDelete).WithArgs(1).WillReturnResult(pgxmock.NewResult("DELETE", 0))
	assertError(t, do(newTestHandler(mock).Delete, http.MethodDelete, "/api/products/1", "1", ""),
		http.StatusNotFound, "product not found")
}

func TestDeleteHasSales(t *testing.T) {
	// A sale still references the product (FK 23503) → 409, nothing deleted.
	mock := newMock(t)
	mock.ExpectExec(sqlDelete).WithArgs(1).WillReturnError(errForeignKey)
	assertError(t, do(newTestHandler(mock).Delete, http.MethodDelete, "/api/products/1", "1", ""),
		http.StatusConflict, "product has sales and cannot be deleted")
}

// ---- Lookup parameters (?code= ?name= ?like=) ---------------------------

func TestListByCode(t *testing.T) {
	mock := newMock(t)
	mock.ExpectQuery(sqlByCode).WithArgs("1001").WillReturnRows(productRows(keyboard))

	var got []Product
	assertJSON(t, do(newTestHandler(mock).List, http.MethodGet, "/api/products?code=1001", "", ""),
		http.StatusOK, &got)
	if len(got) != 1 || got[0] != keyboard {
		t.Fatalf("got %+v", got)
	}
}

func TestListByCodeRejectsNonDigits(t *testing.T) {
	mock := newMock(t) // rejected in the service, before the database
	assertError(t, do(newTestHandler(mock).List, http.MethodGet, "/api/products?code=abc", "", ""),
		http.StatusBadRequest, "code must contain only digits")
}

func TestListByName(t *testing.T) {
	mock := newMock(t)
	mock.ExpectQuery(sqlByName).WithArgs("Keyboard").WillReturnRows(productRows(keyboard))

	var got []Product
	assertJSON(t, do(newTestHandler(mock).List, http.MethodGet, "/api/products?name=Keyboard", "", ""),
		http.StatusOK, &got)
	if len(got) != 1 || got[0] != keyboard {
		t.Fatalf("got %+v", got)
	}
}

func TestListLikeEscapesAndLimits(t *testing.T) {
	// The term is wrapped in %…% and LIKE wildcards are escaped; capped at 20.
	mock := newMock(t)
	mock.ExpectQuery(sqlByLike).WithArgs(`%key\%\_b%`).WillReturnRows(productRows(keyboard))

	var got []Product
	// %25 and %5F decode to the literal % and _ of the search term.
	assertJSON(t, do(newTestHandler(mock).List, http.MethodGet, "/api/products?like=key%25%5Fb", "", ""),
		http.StatusOK, &got)
	if len(got) != 1 {
		t.Fatalf("got %+v", got)
	}
}

// ---- Import (POST /api/products with {"values": [...]}) -----------------

// importBody wraps raw rows into the request body of the import endpoint.
func importBody(rows ...string) string {
	return `{"values":[` + strings.Join(rows, ",") + `]}`
}

func TestImportCreatesUpdatesSkips(t *testing.T) {
	// Four file rows: a new product with a code, an existing product with
	// a new price, an identical row (skipped) and a new product whose
	// code the database generates.
	body := importBody(
		`{"code":"3001","name":"Gadget","price":5,"stock":2}`,
		`{"code":"1001","name":"Keyboard","price":60,"stock":3}`,
		`{"code":"1002","name":"Mouse","price":10,"stock":0}`,
		`{"name":"Widget","price":7}`,
	)
	mouse := prod(2, "1002", "Mouse", 10, 0)

	mock := newMock(t)
	// The two lookups run before any write: one for the codes, one for
	// the names, both in a single query.
	mock.ExpectQuery(sqlGetCodes).WithArgs([]string{"3001", "1001", "1002"}).
		WillReturnRows(productRows(keyboard, mouse))
	mock.ExpectQuery(sqlNamesTaken).WithArgs([]string{"Gadget", "Keyboard", "Mouse", "Widget"}).
		WillReturnRows(pgxmock.NewRows([]string{"id", "name"}).
			AddRow(1, "Keyboard").AddRow(2, "Mouse"))
	// Everything below happens inside one transaction: the sequence
	// moves first, so the row without a code cannot collide with the
	// codes this batch inserts.
	mock.ExpectBegin()
	mock.ExpectExec(sqlSetval).WithArgs(int64(3001)).
		WillReturnResult(pgxmock.NewResult("SELECT", 1))
	mock.ExpectExec(sqlInsertOneCode).WithArgs("3001", "Gadget", 5.0, 2).
		WillReturnResult(pgxmock.NewResult("INSERT", 1))
	mock.ExpectExec(sqlInsertOne).WithArgs("Widget", 7.0, 0).
		WillReturnResult(pgxmock.NewResult("INSERT", 1))
	mock.ExpectExec(sqlUpdateOne).WithArgs(1, "Keyboard", 60.0, 3).
		WillReturnResult(pgxmock.NewResult("UPDATE", 1))
	mock.ExpectCommit()

	var got ImportResult
	assertJSON(t, do(newTestHandler(mock).Create, http.MethodPost, "/api/products", "", body),
		http.StatusOK, &got)
	if want := (ImportResult{Imported: 2, Updated: 1, Skipped: 1}); got != want {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestImportInsertsEveryNewRowInOneStatement(t *testing.T) {
	// Two new rows travel as one multi-row INSERT, not one Exec each.
	body := importBody(
		`{"code":"10","name":"Alpha","price":1,"stock":1}`,
		`{"code":"20","name":"Beta","price":2,"stock":2}`,
	)

	mock := newMock(t)
	mock.ExpectQuery(sqlGetCodes).WithArgs([]string{"10", "20"}).WillReturnRows(productRows())
	mock.ExpectQuery(sqlNamesTaken).WithArgs([]string{"Alpha", "Beta"}).
		WillReturnRows(pgxmock.NewRows([]string{"id", "name"}))
	mock.ExpectBegin()
	// The sequence jumps past the biggest explicit code, once, before any
	// row is written.
	mock.ExpectExec(sqlSetval).WithArgs(int64(20)).
		WillReturnResult(pgxmock.NewResult("SELECT", 1))
	mock.ExpectExec(sqlInsertTwoCodes).WithArgs("10", "Alpha", 1.0, 1, "20", "Beta", 2.0, 2).
		WillReturnResult(pgxmock.NewResult("INSERT", 2))
	mock.ExpectCommit()

	var got ImportResult
	assertJSON(t, do(newTestHandler(mock).Create, http.MethodPost, "/api/products", "", body),
		http.StatusOK, &got)
	if want := (ImportResult{Imported: 2}); got != want {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestImportAllSkippedWritesNothing(t *testing.T) {
	// The file repeats what the database stores (no stock column: it is
	// not compared and not touched): not even a transaction is opened.
	body := importBody(`{"code":"1001","name":"Keyboard","price":50.5}`)

	mock := newMock(t)
	mock.ExpectQuery(sqlGetCodes).WithArgs([]string{"1001"}).WillReturnRows(productRows(keyboard))
	mock.ExpectQuery(sqlNamesTaken).WithArgs([]string{"Keyboard"}).
		WillReturnRows(pgxmock.NewRows([]string{"id", "name"}).AddRow(1, "Keyboard"))
	// No Begin, no Exec, no Commit expected.

	var got ImportResult
	assertJSON(t, do(newTestHandler(mock).Create, http.MethodPost, "/api/products", "", body),
		http.StatusOK, &got)
	if want := (ImportResult{Skipped: 1}); got != want {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestImportRejectsInvalidRows(t *testing.T) {
	tooMany := `{"values":[` +
		strings.TrimSuffix(strings.Repeat(`{"name":"p","price":1},`, 1001), ",") + `]}`

	cases := map[string]struct{ body, msg string }{
		"empty values":   {`{"values":[]}`, "at least one row"},
		"null values":    {`{"values":null}`, "at least one row"},
		"missing values": {`{}`, "name is required"},
		"unknown field":  {`{"item":[]}`, "unknown field"},
		"missing name":   {importBody(`{"code":"1","name":"  ","price":1}`), "row 1: name is required"},
		"bad code":       {importBody(`{"code":"a1","name":"a","price":1}`), "row 1: code must contain only digits"},
		"negative price": {importBody(`{"name":"a","price":-1}`), "row 1: price must be >= 0"},
		"negative stock": {importBody(`{"name":"a","price":1,"stock":-2}`), "row 1: stock must be >= 0"},
		"every row at once": {importBody(
			`{"name":"","price":1}`,
			`{"name":"b","price":-1}`,
		), "row 1: name is required; row 2: price must be >= 0"},
		"dup code in file": {importBody(
			`{"code":"5","name":"a","price":1}`,
			`{"code":"5","name":"b","price":1}`,
		), "row 2: code 5 already used by row 1"},
		"too many rows": {tooMany, "too many rows: 1001 (max 1000)"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			mock := newMock(t) // rejected before any database round trip
			assertError(t,
				do(newTestHandler(mock).Create, http.MethodPost, "/api/products", "", tc.body),
				http.StatusBadRequest, tc.msg)
		})
	}
}

func TestImportNameConflicts(t *testing.T) {
	t.Run("same name twice in the file", func(t *testing.T) {
		// Without codes the code lookup costs no round trip.
		mock := newMock(t)
		mock.ExpectQuery(sqlNamesTaken).WithArgs([]string{"Coca", "coca"}).
			WillReturnRows(pgxmock.NewRows([]string{"id", "name"}))

		assertError(t,
			do(newTestHandler(mock).Create, http.MethodPost, "/api/products", "",
				importBody(`{"name":"Coca","price":1}`, `{"name":"coca","price":2}`)),
			http.StatusConflict, `row 2: name "coca" already used by row 1`)
	})

	t.Run("name owned by another product", func(t *testing.T) {
		mock := newMock(t)
		mock.ExpectQuery(sqlNamesTaken).WithArgs([]string{"Keyboard"}).
			WillReturnRows(pgxmock.NewRows([]string{"id", "name"}).AddRow(9, "Keyboard"))

		assertError(t,
			do(newTestHandler(mock).Create, http.MethodPost, "/api/products", "",
				importBody(`{"name":"Keyboard","price":1}`)),
			http.StatusConflict, "row 1: name already exists")
	})

	t.Run("name owned by a product of the same batch", func(t *testing.T) {
		// The batch updates that product, so its name never blocks the
		// file: the row is written like any other.
		mock := newMock(t)
		mock.ExpectQuery(sqlGetCodes).WithArgs([]string{"1001"}).WillReturnRows(productRows(keyboard))
		mock.ExpectQuery(sqlNamesTaken).WithArgs([]string{"Keyboard"}).
			WillReturnRows(pgxmock.NewRows([]string{"id", "name"}).AddRow(1, "Keyboard"))
		mock.ExpectBegin()
		mock.ExpectExec(sqlUpdateOne).WithArgs(1, "Keyboard", 99.0, nil).
			WillReturnResult(pgxmock.NewResult("UPDATE", 1))
		mock.ExpectCommit()

		var got ImportResult
		assertJSON(t,
			do(newTestHandler(mock).Create, http.MethodPost, "/api/products", "",
				importBody(`{"code":"1001","name":"Keyboard","price":99}`)),
			http.StatusOK, &got)
		if want := (ImportResult{Updated: 1}); got != want {
			t.Fatalf("got %+v, want %+v", got, want)
		}
	})
}

func TestImportDBErrors(t *testing.T) {
	cases := []struct {
		name   string
		body   string
		setup  func(m pgxmock.PgxPoolIface)
		status int
		msg    string
	}{
		{"code lookup fails", importBody(`{"code":"777","name":"a","price":1}`),
			func(m pgxmock.PgxPoolIface) {
				m.ExpectQuery(sqlGetCodes).WithArgs([]string{"777"}).WillReturnError(errBoom)
			}, http.StatusInternalServerError, "internal server error"},
		{"name lookup fails", importBody(`{"code":"777","name":"a","price":1}`),
			func(m pgxmock.PgxPoolIface) {
				m.ExpectQuery(sqlGetCodes).WithArgs([]string{"777"}).WillReturnRows(productRows())
				m.ExpectQuery(sqlNamesTaken).WithArgs([]string{"a"}).WillReturnError(errBoom)
			}, http.StatusInternalServerError, "internal server error"},
		{"begin fails", importBody(`{"code":"777","name":"a","price":1}`),
			func(m pgxmock.PgxPoolIface) {
				m.ExpectQuery(sqlGetCodes).WithArgs([]string{"777"}).WillReturnRows(productRows())
				m.ExpectQuery(sqlNamesTaken).WithArgs([]string{"a"}).
					WillReturnRows(pgxmock.NewRows([]string{"id", "name"}))
				m.ExpectBegin().WillReturnError(errBoom)
			}, http.StatusInternalServerError, "internal server error"},
		{"duplicate code on insert", importBody(`{"code":"777","name":"a","price":1}`),
			func(m pgxmock.PgxPoolIface) {
				m.ExpectQuery(sqlGetCodes).WithArgs([]string{"777"}).WillReturnRows(productRows())
				m.ExpectQuery(sqlNamesTaken).WithArgs([]string{"a"}).
					WillReturnRows(pgxmock.NewRows([]string{"id", "name"}))
				m.ExpectBegin()
				m.ExpectExec(sqlSetval).WithArgs(int64(777)).
					WillReturnResult(pgxmock.NewResult("SELECT", 1))
				m.ExpectExec(sqlInsertOneCode).WithArgs("777", "a", 1.0, 0).
					WillReturnError(errUniqueCode)
				m.ExpectRollback()
			}, http.StatusConflict, "code already exists"},
		{"insert fails", importBody(`{"code":"777","name":"a","price":1}`),
			func(m pgxmock.PgxPoolIface) {
				m.ExpectQuery(sqlGetCodes).WithArgs([]string{"777"}).WillReturnRows(productRows())
				m.ExpectQuery(sqlNamesTaken).WithArgs([]string{"a"}).
					WillReturnRows(pgxmock.NewRows([]string{"id", "name"}))
				m.ExpectBegin()
				m.ExpectExec(sqlSetval).WithArgs(int64(777)).
					WillReturnResult(pgxmock.NewResult("SELECT", 1))
				m.ExpectExec(sqlInsertOneCode).WithArgs("777", "a", 1.0, 0).
					WillReturnError(errBoom)
				m.ExpectRollback()
			}, http.StatusInternalServerError, "internal server error"},
		{"update lost the row", importBody(`{"code":"1001","name":"Keyboard","price":99}`),
			func(m pgxmock.PgxPoolIface) {
				m.ExpectQuery(sqlGetCodes).WithArgs([]string{"1001"}).WillReturnRows(productRows(keyboard))
				m.ExpectQuery(sqlNamesTaken).WithArgs([]string{"Keyboard"}).
					WillReturnRows(pgxmock.NewRows([]string{"id", "name"}).AddRow(1, "Keyboard"))
				m.ExpectBegin()
				m.ExpectExec(sqlUpdateOne).WithArgs(1, "Keyboard", 99.0, nil).
					WillReturnResult(pgxmock.NewResult("UPDATE", 0))
				m.ExpectRollback()
			}, http.StatusNotFound, "product not found"},
		{"commit fails", importBody(`{"code":"777","name":"a","price":1}`),
			func(m pgxmock.PgxPoolIface) {
				m.ExpectQuery(sqlGetCodes).WithArgs([]string{"777"}).WillReturnRows(productRows())
				m.ExpectQuery(sqlNamesTaken).WithArgs([]string{"a"}).
					WillReturnRows(pgxmock.NewRows([]string{"id", "name"}))
				m.ExpectBegin()
				m.ExpectExec(sqlSetval).WithArgs(int64(777)).
					WillReturnResult(pgxmock.NewResult("SELECT", 1))
				m.ExpectExec(sqlInsertOneCode).WithArgs("777", "a", 1.0, 0).
					WillReturnResult(pgxmock.NewResult("INSERT", 1))
				m.ExpectCommit().WillReturnError(errBoom)
			}, http.StatusInternalServerError, "internal server error"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			mock := newMock(t)
			tc.setup(mock)
			assertError(t,
				do(newTestHandler(mock).Create, http.MethodPost, "/api/products", "", tc.body),
				tc.status, tc.msg)
		})
	}
}
