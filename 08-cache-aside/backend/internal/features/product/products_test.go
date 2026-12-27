package product

import (
	"net/http"
	"reflect"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/pashagolub/pgxmock/v6"
)

// The tests drive the whole slice (handler → service → repository) over a
// mocked pool, the same way api.NewHandler wires it in production: what is
// asserted is the HTTP answer, because that is the contract the frontend
// sees.
//
// A product is a bundle: the header (code, name, cached price, derived
// stock) plus its lines. Stock and price are never accepted as input —
// they are caches refreshed by the database (triggers) and by package
// price, so the bodies below only carry name/code/items.

// oneIngredientLine is the item body every simple product uses: 10 base
// units of ingredient 5 through unit 2 (MASS, like the ingredient).
const oneIngredientLine = `{"lineType":"ingredient","ingredientId":5,"quantity":10,"unitId":2}`

// ---- validate -----------------------------------------------------------

func TestValidateItems(t *testing.T) {
	cases := []struct {
		name  string
		items []ProductItemInput
		want  string
	}{
		{"recipe line", []ProductItemInput{
			{LineType: "recipe", RecipeID: 3, Quantity: 2, UnitID: 1}}, ""},
		{"ingredient line", []ProductItemInput{
			{LineType: "ingredient", IngredientID: 5, Quantity: 10, UnitID: 2}}, ""},
		{"no lines", nil, "a product must contain at least one item"},
		{"unknown line type", []ProductItemInput{
			{LineType: "bundle", IngredientID: 5, Quantity: 1, UnitID: 2}},
			"item lineType must be recipe or ingredient"},
		{"recipe without id", []ProductItemInput{
			{LineType: "recipe", Quantity: 1, UnitID: 1}}, "recipe item requires a recipeId"},
		{"recipe with ingredient id", []ProductItemInput{
			{LineType: "recipe", RecipeID: 3, IngredientID: 5, Quantity: 1, UnitID: 1}},
			"recipe item must not set ingredientId"},
		{"ingredient without id", []ProductItemInput{
			{LineType: "ingredient", Quantity: 1, UnitID: 2}}, "ingredient item requires an ingredientId"},
		{"ingredient with recipe id", []ProductItemInput{
			{LineType: "ingredient", IngredientID: 5, RecipeID: 3, Quantity: 1, UnitID: 2}},
			"ingredient item must not set recipeId"},
		{"zero quantity", []ProductItemInput{
			{LineType: "ingredient", IngredientID: 5, Quantity: 0, UnitID: 2}},
			"item quantity must be > 0"},
		// unitId decides the conversion of the line, so it is mandatory.
		{"missing unit", []ProductItemInput{
			{LineType: "ingredient", IngredientID: 5, Quantity: 1}}, "item unitId is required"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := validateItems(tc.items); got != tc.want {
				t.Errorf("validateItems() = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestValidateInput(t *testing.T) {
	items := []ProductItemInput{{LineType: "ingredient", IngredientID: 5, Quantity: 1, UnitID: 2}}
	cases := []struct {
		name string
		in   ProductInput
		want string
	}{
		{"code optional", ProductInput{Name: "Keyboard", Items: items}, ""},
		{"leading zeros allowed", ProductInput{Code: "0042", Name: "Keyboard", Items: items}, ""},
		{"code digits only", ProductInput{Code: "A-1", Name: "a", Items: items},
			"code must contain only digits"},
		{"blank name", ProductInput{Name: "  ", Items: items}, "name is required"},
		// The code check runs before the name check.
		{"code first", ProductInput{Code: "x", Name: "  "}, "code must contain only digits"},
		{"no items", ProductInput{Name: "a"}, "a product must contain at least one item"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := validateInput(tc.in); got != tc.want {
				t.Errorf("validateInput() = %q, want %q", got, tc.want)
			}
		})
	}
}

// ---- keepSequenceAhead --------------------------------------------------

// beginTx opens a transaction on the mock: keepSequenceAhead needs a
// pgx.Tx, not the pool.
func beginTx(t *testing.T, m pgxmock.PgxPoolIface) pgx.Tx {
	t.Helper()
	m.ExpectBegin()
	tx, err := m.Begin(t.Context())
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	return tx
}

func TestKeepSequenceAhead(t *testing.T) {
	mock := newMock(t)
	// The expectations are queued in call order: BEGIN first, then setval.
	tx := beginTx(t, mock)
	mock.ExpectExec(sqlSetval).WithArgs(int64(42)).WillReturnResult(pgxmock.NewResult("SELECT", 1))
	keepSequenceAhead(t.Context(), tx, "042")
}

func TestKeepSequenceAheadIgnoresErrors(t *testing.T) {
	mock := newMock(t)
	tx := beginTx(t, mock)
	mock.ExpectExec(sqlSetval).WithArgs(int64(7)).WillReturnError(errBoom)
	keepSequenceAhead(t.Context(), tx, "7") // best effort: must not panic
}

func TestKeepSequenceAheadHugeCode(t *testing.T) {
	mock := newMock(t) // too big for int64: the sequence is not touched
	keepSequenceAhead(t.Context(), beginTx(t, mock), strings.Repeat("9", 30))
}

// ---- List ---------------------------------------------------------------

func TestList(t *testing.T) {
	mouse := Product{ID: 2, Code: "1002", Name: "Mouse", Price: 10, Items: []ProductItem{}}
	want := []Product{keyboard, mouse}

	mock := newMock(t)
	mock.ExpectQuery(sqlList).WillReturnRows(productRows(want...))
	// One round trip for every line of the page, grouped by product id.
	mock.ExpectQuery(sqlItems).WithArgs([]int{1, 2}).
		WillReturnRows(itemsRows(itemGroup{1, keyboard.Items}))

	var got []Product
	assertJSON(t, do(newTestHandler(mock).List, http.MethodGet, "/api/products", "", ""),
		http.StatusOK, &got)
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestListEmptyIsArray(t *testing.T) {
	mock := newMock(t) // no rows → no items round trip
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

func TestListItemsError(t *testing.T) {
	// The header read fine; loading the lines did not.
	mock := newMock(t)
	mock.ExpectQuery(sqlList).WillReturnRows(productRows(keyboard))
	mock.ExpectQuery(sqlItems).WithArgs([]int{1}).WillReturnError(errBoom)

	assertError(t, do(newTestHandler(mock).List, http.MethodGet, "/api/products", "", ""),
		http.StatusInternalServerError, "internal server error")
}

// ---- Get ----------------------------------------------------------------

func TestGet(t *testing.T) {
	mock := newMock(t)
	mock.ExpectQuery(sqlGet).WithArgs(1).WillReturnRows(productRows(keyboard))
	mock.ExpectQuery(sqlItems).WithArgs([]int{1}).
		WillReturnRows(itemsRows(itemGroup{1, keyboard.Items}))

	var got Product
	assertJSON(t, do(newTestHandler(mock).Get, http.MethodGet, "/api/products/1", "1", ""),
		http.StatusOK, &got)
	if !reflect.DeepEqual(got, keyboard) {
		t.Fatalf("got %+v, want %+v", got, keyboard)
	}
	// Stock is part of every read: it is the derived availability.
	if got.Stock != 3 {
		t.Fatalf("stock = %v, want 3", got.Stock)
	}
}

func TestGetItemMathFromSQL(t *testing.T) {
	// unit_price and line_total are computed by the repository's SQL: a
	// recipe line is per portion (total_price / serving_size) and an
	// ingredient line multiplies the price per base unit by the line's
	// unit. The mock returns what the database computed; the test pins
	// the scan mapping (12 columns → struct).
	plateLine := ProductItem{
		ID: 12, LineType: "recipe", RecipeID: 3, RecipeName: "Plate",
		Quantity: 5, UnitID: 1, UnitAbbreviation: "u",
		UnitPrice: 2.5, LineTotal: 12.5,
	}
	want := Product{
		ID: 4, Code: "1004", Name: "Plate", Price: 12.5, Stock: 6,
		Items: []ProductItem{plateLine, flourLine},
	}

	mock := newMock(t)
	mock.ExpectQuery(sqlGet).WithArgs(4).WillReturnRows(productRows(want))
	mock.ExpectQuery(sqlItems).WithArgs([]int{4}).
		WillReturnRows(itemsRows(itemGroup{4, want.Items}))

	var got Product
	assertJSON(t, do(newTestHandler(mock).Get, http.MethodGet, "/api/products/4", "4", ""),
		http.StatusOK, &got)
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
	if got.Items[0].UnitPrice != 2.5 || got.Items[0].LineTotal != 12.5 {
		t.Fatalf("recipe line = %+v, want unitPrice 2.5 / lineTotal 12.5", got.Items[0])
	}
	if got.Items[1].UnitPrice != 0.002 || got.Items[1].LineTotal != 0.02 {
		t.Fatalf("ingredient line = %+v, want unitPrice 0.002 / lineTotal 0.02", got.Items[1])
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
		{"items error", func(m pgxmock.PgxPoolIface) {
			m.ExpectQuery(sqlGet).WithArgs(9).WillReturnRows(productRows(keyboard))
			m.ExpectQuery(sqlItems).WithArgs([]int{9}).WillReturnError(errBoom)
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
	queueIngredientRefs(mock, 2, 5, "MASS")
	nameFree(mock, "Keyboard")
	mock.ExpectBegin()
	mock.ExpectQuery(sqlInsertAuto).WithArgs("Keyboard").WillReturnRows(idRows(1))
	mock.ExpectExec(sqlInsertItems).WithArgs(1, "ingredient", nil, 5, 10.0, 2, 0).
		WillReturnResult(pgxmock.NewResult("INSERT", 1))
	// The price cache is filled in the same transaction as the rows.
	mock.ExpectExec(sqlRecalcProds).WithArgs([]int{1}).
		WillReturnResult(pgxmock.NewResult("UPDATE", 1))
	mock.ExpectCommit()
	mock.ExpectQuery(sqlGet).WithArgs(1).WillReturnRows(productRows(keyboard))
	mock.ExpectQuery(sqlItems).WithArgs([]int{1}).
		WillReturnRows(itemsRows(itemGroup{1, keyboard.Items}))

	rec := do(newTestHandler(mock).Create, http.MethodPost, "/api/products", "",
		`{"name":"Keyboard","items":[`+oneIngredientLine+`]}`)
	var got Product
	assertJSON(t, rec, http.StatusCreated, &got)
	if !reflect.DeepEqual(got, keyboard) || rec.Header().Get("Location") != "/api/products/1" {
		t.Fatalf("got %+v, location %q", got, rec.Header().Get("Location"))
	}
}

func TestCreateExplicitCode(t *testing.T) {
	want := Product{ID: 5, Code: "0042", Name: "Mouse", Price: 10, Stock: 1,
		Items: []ProductItem{flourLine}}
	mock := newMock(t)
	queueIngredientRefs(mock, 2, 5, "MASS")
	nameFree(mock, "Mouse")
	mock.ExpectBegin()
	mock.ExpectQuery(sqlInsertCode).WithArgs("0042", "Mouse").WillReturnRows(idRows(5))
	// The sequence moves past the manual code so a later generated code
	// cannot collide with it.
	mock.ExpectExec(sqlSetval).WithArgs(int64(42)).WillReturnResult(pgxmock.NewResult("SELECT", 1))
	mock.ExpectExec(sqlInsertItems).WithArgs(5, "ingredient", nil, 5, 10.0, 2, 0).
		WillReturnResult(pgxmock.NewResult("INSERT", 1))
	mock.ExpectExec(sqlRecalcProds).WithArgs([]int{5}).
		WillReturnResult(pgxmock.NewResult("UPDATE", 1))
	mock.ExpectCommit()
	mock.ExpectQuery(sqlGet).WithArgs(5).WillReturnRows(productRows(want))
	mock.ExpectQuery(sqlItems).WithArgs([]int{5}).
		WillReturnRows(itemsRows(itemGroup{5, want.Items}))

	rec := do(newTestHandler(mock).Create, http.MethodPost, "/api/products", "",
		`{"code":"0042","name":"Mouse","items":[`+oneIngredientLine+`]}`)
	var got Product
	assertJSON(t, rec, http.StatusCreated, &got)
	if !reflect.DeepEqual(got, want) || rec.Header().Get("Location") != "/api/products/5" {
		t.Fatalf("got %+v, location %q", got, rec.Header().Get("Location"))
	}
}

func TestCreateInvalidBody(t *testing.T) {
	cases := map[string]string{
		`{"nme":"x"}`: "unknown field",
		`{"code":"x1","name":"a","items":[` + oneIngredientLine + `]}`: "code must contain only digits",
		`{"name":"","items":[` + oneIngredientLine + `]}`:              "name is required",
		`{"name":"a"}`:              "a product must contain at least one item",
		`{"name":"a","items":[]}`:   "a product must contain at least one item",
		`{"name":"a"} {"name":"b"}`: "single JSON object",
		// Stock is derived (trigger-maintained) and never accepted.
		`{"name":"a","stock":3,"items":[` + oneIngredientLine + `]}`: "unknown field",
	}
	for body, msg := range cases {
		t.Run(msg, func(t *testing.T) {
			mock := newMock(t) // the database must not be queried
			assertError(t, do(newTestHandler(mock).Create, http.MethodPost, "/api/products", "", body),
				http.StatusBadRequest, msg)
		})
	}
}

func TestCreateRefsErrors(t *testing.T) {
	cases := []struct {
		name   string
		body   string
		expect func(m pgxmock.PgxPoolIface)
		msg    string
	}{
		{"unit not found", `{"name":"a","items":[{"lineType":"ingredient","ingredientId":5,"quantity":1,"unitId":9}]}`,
			func(m pgxmock.PgxPoolIface) {
				m.ExpectQuery(sqlUnitTypes).WithArgs([]int{9}).WillReturnRows(pgxmock.NewRows([]string{"id", "unit_type"}))
			}, "unit not found"},
		{"recipe not found", `{"name":"a","items":[{"lineType":"recipe","recipeId":9,"quantity":1,"unitId":1}]}`,
			func(m pgxmock.PgxPoolIface) {
				m.ExpectQuery(sqlUnitTypes).WithArgs([]int{1}).
					WillReturnRows(pgxmock.NewRows([]string{"id", "unit_type"}).AddRow(1, "UNITS"))
				m.ExpectQuery(sqlRecipes).WithArgs([]int{9}).WillReturnRows(pgxmock.NewRows([]string{"id"}))
			}, "recipe not found"},
		{"ingredient not found", `{"name":"a","items":[{"lineType":"ingredient","ingredientId":9,"quantity":1,"unitId":2}]}`,
			func(m pgxmock.PgxPoolIface) {
				m.ExpectQuery(sqlUnitTypes).WithArgs([]int{2}).
					WillReturnRows(pgxmock.NewRows([]string{"id", "unit_type"}).AddRow(2, "MASS"))
				m.ExpectQuery(sqlIngUnitTypes).WithArgs([]int{9}).
					WillReturnRows(pgxmock.NewRows([]string{"id", "unit_type"}))
				m.ExpectQuery(sqlIngredients).WithArgs([]int{9}).WillReturnRows(pgxmock.NewRows([]string{"id"}))
			}, "ingredient not found"},
		// A recipe line counts portions: its unit must be a count unit.
		{"recipe line counted in mass", `{"name":"a","items":[{"lineType":"recipe","recipeId":3,"quantity":1,"unitId":2}]}`,
			func(m pgxmock.PgxPoolIface) {
				m.ExpectQuery(sqlUnitTypes).WithArgs([]int{2}).
					WillReturnRows(pgxmock.NewRows([]string{"id", "unit_type"}).AddRow(2, "MASS"))
				m.ExpectQuery(sqlRecipes).WithArgs([]int{3}).WillReturnRows(idRows(3))
			}, "recipe line unit must be a count unit (UNITS)"},
		// An ingredient line converts through its unit: the types must match.
		{"ingredient line in volume", `{"name":"a","items":[{"lineType":"ingredient","ingredientId":5,"quantity":1,"unitId":6}]}`,
			func(m pgxmock.PgxPoolIface) {
				m.ExpectQuery(sqlUnitTypes).WithArgs([]int{6}).
					WillReturnRows(pgxmock.NewRows([]string{"id", "unit_type"}).AddRow(6, "VOLUME"))
				m.ExpectQuery(sqlIngUnitTypes).WithArgs([]int{5}).
					WillReturnRows(pgxmock.NewRows([]string{"id", "unit_type"}).AddRow(5, "MASS"))
				m.ExpectQuery(sqlIngredients).WithArgs([]int{5}).WillReturnRows(idRows(5))
			}, "ingredient line unit must match the ingredient unit type"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			mock := newMock(t)
			tc.expect(mock)
			assertError(t, do(newTestHandler(mock).Create, http.MethodPost, "/api/products", "", tc.body),
				http.StatusBadRequest, tc.msg)
		})
	}
}

func TestCreateNameTaken(t *testing.T) {
	// Another product owns the name → 409 before the transaction opens.
	mock := newMock(t)
	queueIngredientRefs(mock, 2, 5, "MASS")
	mock.ExpectQuery(sqlNameTaken).WithArgs("Keyboard").
		WillReturnRows(pgxmock.NewRows([]string{"exists"}).AddRow(true))

	assertError(t, do(newTestHandler(mock).Create, http.MethodPost, "/api/products", "",
		`{"name":"Keyboard","items":[`+oneIngredientLine+`]}`),
		http.StatusConflict, "name already exists")
}

func TestCreateDBErrors(t *testing.T) {
	body := `{"code":"1001","name":"a","items":[` + oneIngredientLine + `]}`
	cases := []struct {
		name   string
		expect func(m pgxmock.PgxPoolIface)
		status int
		msg    string
	}{
		{"name check fails", func(m pgxmock.PgxPoolIface) {
			queueIngredientRefs(m, 2, 5, "MASS")
			m.ExpectQuery(sqlNameTaken).WithArgs("a").WillReturnError(errBoom)
		}, http.StatusInternalServerError, "internal server error"},
		{"begin fails", func(m pgxmock.PgxPoolIface) {
			queueIngredientRefs(m, 2, 5, "MASS")
			nameFree(m, "a")
			m.ExpectBegin().WillReturnError(errBoom)
		}, http.StatusInternalServerError, "internal server error"},
		{"duplicate code", func(m pgxmock.PgxPoolIface) {
			queueIngredientRefs(m, 2, 5, "MASS")
			nameFree(m, "a")
			m.ExpectBegin()
			m.ExpectQuery(sqlInsertCode).WithArgs("1001", "a").WillReturnError(errUniqueCode)
			m.ExpectRollback()
		}, http.StatusConflict, "code already exists"},
		{"insert fails", func(m pgxmock.PgxPoolIface) {
			queueIngredientRefs(m, 2, 5, "MASS")
			nameFree(m, "a")
			m.ExpectBegin()
			m.ExpectQuery(sqlInsertCode).WithArgs("1001", "a").WillReturnError(errBoom)
			m.ExpectRollback()
		}, http.StatusInternalServerError, "internal server error"},
		{"item references a missing row", func(m pgxmock.PgxPoolIface) {
			queueIngredientRefs(m, 2, 5, "MASS")
			nameFree(m, "a")
			m.ExpectBegin()
			m.ExpectQuery(sqlInsertCode).WithArgs("1001", "a").WillReturnRows(idRows(1))
			m.ExpectExec(sqlSetval).WithArgs(int64(1001)).WillReturnResult(pgxmock.NewResult("SELECT", 1))
			m.ExpectExec(sqlInsertItems).WithArgs(1, "ingredient", nil, 5, 10.0, 2, 0).
				WillReturnError(errForeignKey)
			m.ExpectRollback()
		}, http.StatusBadRequest, "item references a missing recipe or ingredient"},
		{"recalculate fails", func(m pgxmock.PgxPoolIface) {
			queueIngredientRefs(m, 2, 5, "MASS")
			nameFree(m, "a")
			m.ExpectBegin()
			m.ExpectQuery(sqlInsertCode).WithArgs("1001", "a").WillReturnRows(idRows(1))
			m.ExpectExec(sqlSetval).WithArgs(int64(1001)).WillReturnResult(pgxmock.NewResult("SELECT", 1))
			m.ExpectExec(sqlInsertItems).WithArgs(1, "ingredient", nil, 5, 10.0, 2, 0).
				WillReturnResult(pgxmock.NewResult("INSERT", 1))
			m.ExpectExec(sqlRecalcProds).WithArgs([]int{1}).WillReturnError(errBoom)
			m.ExpectRollback()
		}, http.StatusInternalServerError, "internal server error"},
		{"commit fails", func(m pgxmock.PgxPoolIface) {
			queueIngredientRefs(m, 2, 5, "MASS")
			nameFree(m, "a")
			m.ExpectBegin()
			m.ExpectQuery(sqlInsertCode).WithArgs("1001", "a").WillReturnRows(idRows(1))
			m.ExpectExec(sqlSetval).WithArgs(int64(1001)).WillReturnResult(pgxmock.NewResult("SELECT", 1))
			m.ExpectExec(sqlInsertItems).WithArgs(1, "ingredient", nil, 5, 10.0, 2, 0).
				WillReturnResult(pgxmock.NewResult("INSERT", 1))
			m.ExpectExec(sqlRecalcProds).WithArgs([]int{1}).
				WillReturnResult(pgxmock.NewResult("UPDATE", 1))
			m.ExpectCommit().WillReturnError(errBoom)
			m.ExpectRollback()
		}, http.StatusInternalServerError, "internal server error"},
		{"read back fails", func(m pgxmock.PgxPoolIface) {
			queueIngredientRefs(m, 2, 5, "MASS")
			nameFree(m, "a")
			m.ExpectBegin()
			m.ExpectQuery(sqlInsertCode).WithArgs("1001", "a").WillReturnRows(idRows(1))
			m.ExpectExec(sqlSetval).WithArgs(int64(1001)).WillReturnResult(pgxmock.NewResult("SELECT", 1))
			m.ExpectExec(sqlInsertItems).WithArgs(1, "ingredient", nil, 5, 10.0, 2, 0).
				WillReturnResult(pgxmock.NewResult("INSERT", 1))
			m.ExpectExec(sqlRecalcProds).WithArgs([]int{1}).
				WillReturnResult(pgxmock.NewResult("UPDATE", 1))
			m.ExpectCommit()
			m.ExpectQuery(sqlGet).WithArgs(1).WillReturnError(errBoom)
		}, http.StatusInternalServerError, "internal server error"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			mock := newMock(t)
			tc.expect(mock)
			assertError(t, do(newTestHandler(mock).Create, http.MethodPost, "/api/products", "", body),
				tc.status, tc.msg)
		})
	}
}

// ---- Update (PATCH) -----------------------------------------------------

func TestUpdateReplacesNameAndItems(t *testing.T) {
	want := Product{ID: 3, Code: "0077", Name: "New", Price: 50.5, Stock: 3,
		Items: []ProductItem{flourLine}}
	mock := newMock(t)
	// The name is checked in Go first (excluding the row being patched).
	queueIngredientRefs(mock, 2, 5, "MASS")
	nameFreeExcept(mock, "New", 3)
	mock.ExpectBegin()
	mock.ExpectQuery(sqlUpdateName).WithArgs("New", 3).WillReturnRows(idRows(3))
	// The lines are replaced wholesale, then the price cache follows.
	mock.ExpectExec(sqlDeleteItems).WithArgs(3).WillReturnResult(pgxmock.NewResult("DELETE", 0))
	mock.ExpectExec(sqlInsertItems).WithArgs(3, "ingredient", nil, 5, 10.0, 2, 0).
		WillReturnResult(pgxmock.NewResult("INSERT", 1))
	mock.ExpectExec(sqlRecalcProds).WithArgs([]int{3}).
		WillReturnResult(pgxmock.NewResult("UPDATE", 1))
	mock.ExpectCommit()
	mock.ExpectQuery(sqlGet).WithArgs(3).WillReturnRows(productRows(want))
	mock.ExpectQuery(sqlItems).WithArgs([]int{3}).
		WillReturnRows(itemsRows(itemGroup{3, want.Items}))

	var got Product
	assertJSON(t,
		do(newTestHandler(mock).Update, http.MethodPatch, "/api/products/3", "3",
			`{"name":"New","items":[`+oneIngredientLine+`]}`),
		http.StatusOK, &got)
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestUpdateNameTaken(t *testing.T) {
	// Another product owns the name → 409 without touching the row.
	mock := newMock(t)
	queueIngredientRefs(mock, 2, 5, "MASS")
	mock.ExpectQuery(sqlNameTakenExcept).WithArgs("Keyboard", 5).
		WillReturnRows(pgxmock.NewRows([]string{"exists"}).AddRow(true))

	assertError(t,
		do(newTestHandler(mock).Update, http.MethodPatch, "/api/products/5", "5",
			`{"name":"Keyboard","items":[`+oneIngredientLine+`]}`),
		http.StatusConflict, "name already exists")
}

func TestUpdateInvalidRequest(t *testing.T) {
	cases := []struct{ name, id, body, msg string }{
		{"bad id", "0", `{"name":"x","items":[` + oneIngredientLine + `]}`,
			"id must be a positive integer"},
		{"bad json", "1", `{"color":"red"}`, "invalid JSON body"},
		{"empty name", "1", `{"name":" ","items":[` + oneIngredientLine + `]}`, "name is required"},
		{"no items", "1", `{"name":"a"}`, "a product must contain at least one item"},
		{"bad line", "1",
			`{"name":"a","items":[{"lineType":"ingredient","ingredientId":5,"quantity":1}]}`,
			"item unitId is required"},
		// Stock is derived: the decoder rejects the field outright.
		{"stock is not an input", "1", `{"stock":5}`, "unknown field"},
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
		expect func(m pgxmock.PgxPoolIface)
		status int
		msg    string
	}{
		{"not found", func(m pgxmock.PgxPoolIface) {
			queueIngredientRefs(m, 2, 5, "MASS")
			nameFreeExcept(m, "a", 9)
			m.ExpectBegin()
			m.ExpectQuery(sqlUpdateName).WithArgs("a", 9).WillReturnError(pgx.ErrNoRows)
			m.ExpectRollback()
		}, http.StatusNotFound, "product not found"},
		{"db error", func(m pgxmock.PgxPoolIface) {
			queueIngredientRefs(m, 2, 5, "MASS")
			nameFreeExcept(m, "a", 9)
			m.ExpectBegin()
			m.ExpectQuery(sqlUpdateName).WithArgs("a", 9).WillReturnError(errBoom)
			m.ExpectRollback()
		}, http.StatusInternalServerError, "internal server error"},
		{"replace items fails", func(m pgxmock.PgxPoolIface) {
			queueIngredientRefs(m, 2, 5, "MASS")
			nameFreeExcept(m, "a", 9)
			m.ExpectBegin()
			m.ExpectQuery(sqlUpdateName).WithArgs("a", 9).WillReturnRows(idRows(9))
			m.ExpectExec(sqlDeleteItems).WithArgs(9).WillReturnError(errBoom)
			m.ExpectRollback()
		}, http.StatusInternalServerError, "internal server error"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			mock := newMock(t)
			tc.expect(mock)
			assertError(t,
				do(newTestHandler(mock).Update, http.MethodPatch, "/api/products/9", "9",
					`{"name":"a","items":[`+oneIngredientLine+`]}`),
				tc.status, tc.msg)
		})
	}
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
	mock.ExpectQuery(sqlItems).WithArgs([]int{1}).
		WillReturnRows(itemsRows(itemGroup{1, keyboard.Items}))

	var got []Product
	assertJSON(t, do(newTestHandler(mock).List, http.MethodGet, "/api/products?code=1001", "", ""),
		http.StatusOK, &got)
	if len(got) != 1 || !reflect.DeepEqual(got[0], keyboard) {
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
	mock.ExpectQuery(sqlItems).WithArgs([]int{1}).
		WillReturnRows(itemsRows(itemGroup{1, keyboard.Items}))

	var got []Product
	assertJSON(t, do(newTestHandler(mock).List, http.MethodGet, "/api/products?name=Keyboard", "", ""),
		http.StatusOK, &got)
	if len(got) != 1 || !reflect.DeepEqual(got[0], keyboard) {
		t.Fatalf("got %+v", got)
	}
}

func TestListLikeEscapesAndLimits(t *testing.T) {
	// The term is wrapped in %…% and LIKE wildcards are escaped; capped at 20.
	mock := newMock(t)
	mock.ExpectQuery(sqlByLike).WithArgs(`%key\%\_b%`).WillReturnRows(productRows(keyboard))
	mock.ExpectQuery(sqlItems).WithArgs([]int{1}).
		WillReturnRows(itemsRows(itemGroup{1, keyboard.Items}))

	var got []Product
	// %25 and %5F decode to the literal % and _ of the search term.
	assertJSON(t, do(newTestHandler(mock).List, http.MethodGet, "/api/products?like=key%25%5Fb", "", ""),
		http.StatusOK, &got)
	if len(got) != 1 {
		t.Fatalf("got %+v", got)
	}
}

// ---- Stock (derived, read-only) ----------------------------------------

func TestStockIsNeverAcceptedAsInput(t *testing.T) {
	// Stock comes from the product_stock view via triggers: every body
	// that carries it is rejected by the decoder before any validation.
	cases := []struct {
		name     string
		endpoint string // which handler answers the request
		method   string
		path     string
		id       string
		body     string
	}{
		{"create", "create", http.MethodPost, "/api/products", "",
			`{"name":"a","stock":5,"items":[` + oneIngredientLine + `]}`},
		{"update", "update", http.MethodPatch, "/api/products/1", "1", `{"stock":5}`},
		{"import", "import", http.MethodPost, "/api/products/import", "",
			`{"products":[{"name":"a","stock":5,"items":[` + oneIngredientLine + `]}]}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			mock := newMock(t) // the database must not be queried
			h := newTestHandler(mock)
			var handler func(http.ResponseWriter, *http.Request)
			switch tc.endpoint {
			case "create":
				handler = h.Create
			case "update":
				handler = h.Update
			default:
				handler = h.Import
			}
			assertError(t, do(handler, tc.method, tc.path, tc.id, tc.body),
				http.StatusBadRequest, "unknown field")
		})
	}
}

// ---- Import (POST /api/products/import) ---------------------------------

// importBody wraps raw rows into the request body of the import endpoint.
func importBody(rows ...string) string {
	return `{"products":[` + strings.Join(rows, ",") + `]}`
}

// itemJSON is the line every import row of the fixtures carries; %g is the
// quantity of the row (the import compares lines to decide create/update/skip).
const itemJSON = `{"lineType":"ingredient","ingredientId":5,"quantity":%g,"unitId":2}`

// importLine is itemJSON with the default quantity of the fixtures (10).
const importLine = `{"lineType":"ingredient","ingredientId":5,"quantity":10,"unitId":2}`

func TestImportCreatesUpdatesSkips(t *testing.T) {
	// Four file rows: a new product with a code, an existing product with
	// a changed line, an identical row (skipped) and a new product whose
	// code the database generates.
	body := importBody(
		`{"code":"3001","name":"Gadget","items":[`+strings.Replace(itemJSON, "%g", "10", 1)+`]}`,
		`{"code":"1001","name":"Keyboard","items":[`+strings.Replace(itemJSON, "%g", "20", 1)+`]}`,
		`{"code":"1002","name":"Mouse","items":[`+strings.Replace(itemJSON, "%g", "10", 1)+`]}`,
		`{"name":"Widget","items":[`+strings.Replace(itemJSON, "%g", "10", 1)+`]}`,
	)
	mouse := Product{ID: 2, Code: "1002", Name: "Mouse", Price: 50.5, Stock: 3,
		Items: []ProductItem{flourLine}}

	mock := newMock(t)
	// The refs of every row are validated before anything is written.
	for i := 0; i < 4; i++ {
		queueIngredientRefs(mock, 2, 5, "MASS")
	}
	// Then one lookup for the codes and one for the names.
	mock.ExpectQuery(sqlGetCodes).WithArgs([]string{"3001", "1001", "1002"}).
		WillReturnRows(productRows(keyboard, mouse))
	mock.ExpectQuery(sqlItems).WithArgs([]int{1, 2}).
		WillReturnRows(itemsRows(itemGroup{1, keyboard.Items}, itemGroup{2, mouse.Items}))
	mock.ExpectQuery(sqlNamesTaken).WithArgs([]string{"Gadget", "Keyboard", "Mouse", "Widget"}).
		WillReturnRows(pgxmock.NewRows([]string{"id", "name"}).
			AddRow(1, "Keyboard").AddRow(2, "Mouse"))
	// Everything below happens inside ONE transaction: creates first (the
	// sequence moves for the manual code), then the updates, one price
	// recalculation per group.
	mock.ExpectBegin()
	mock.ExpectQuery(sqlInsertCode).WithArgs("3001", "Gadget").WillReturnRows(idRows(3))
	mock.ExpectExec(sqlSetval).WithArgs(int64(3001)).WillReturnResult(pgxmock.NewResult("SELECT", 1))
	mock.ExpectExec(sqlInsertItems).WithArgs(3, "ingredient", nil, 5, 10.0, 2, 0).
		WillReturnResult(pgxmock.NewResult("INSERT", 1))
	mock.ExpectQuery(sqlInsertAuto).WithArgs("Widget").WillReturnRows(idRows(4))
	mock.ExpectExec(sqlInsertItems).WithArgs(4, "ingredient", nil, 5, 10.0, 2, 0).
		WillReturnResult(pgxmock.NewResult("INSERT", 1))
	mock.ExpectExec(sqlRecalcProds).WithArgs([]int{3, 4}).
		WillReturnResult(pgxmock.NewResult("UPDATE", 2))
	mock.ExpectQuery(sqlUpdateName).WithArgs("Keyboard", 1).WillReturnRows(idRows(1))
	mock.ExpectExec(sqlDeleteItems).WithArgs(1).WillReturnResult(pgxmock.NewResult("DELETE", 1))
	mock.ExpectExec(sqlInsertItems).WithArgs(1, "ingredient", nil, 5, 20.0, 2, 0).
		WillReturnResult(pgxmock.NewResult("INSERT", 1))
	mock.ExpectExec(sqlRecalcProds).WithArgs([]int{1}).
		WillReturnResult(pgxmock.NewResult("UPDATE", 1))
	mock.ExpectCommit()

	var got ImportResult
	assertJSON(t, do(newTestHandler(mock).Import, http.MethodPost, "/api/products/import", "", body),
		http.StatusOK, &got)
	if want := (ImportResult{Imported: 2, Updated: 1, Skipped: 1}); got != want {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestImportInsertsEveryNewRowInOneTransaction(t *testing.T) {
	// Two new rows travel in the same transaction, and their price cache
	// is recalculated with a single statement.
	body := importBody(
		`{"code":"10","name":"Alpha","items":[`+strings.Replace(itemJSON, "%g", "1", 1)+`]}`,
		`{"code":"20","name":"Beta","items":[`+strings.Replace(itemJSON, "%g", "2", 1)+`]}`,
	)

	mock := newMock(t)
	for i := 0; i < 2; i++ {
		queueIngredientRefs(mock, 2, 5, "MASS")
	}
	mock.ExpectQuery(sqlGetCodes).WithArgs([]string{"10", "20"}).WillReturnRows(pgxmock.NewRows(productCols))
	mock.ExpectQuery(sqlNamesTaken).WithArgs([]string{"Alpha", "Beta"}).
		WillReturnRows(pgxmock.NewRows([]string{"id", "name"}))
	mock.ExpectBegin()
	mock.ExpectQuery(sqlInsertCode).WithArgs("10", "Alpha").WillReturnRows(idRows(1))
	mock.ExpectExec(sqlSetval).WithArgs(int64(10)).WillReturnResult(pgxmock.NewResult("SELECT", 1))
	mock.ExpectExec(sqlInsertItems).WithArgs(1, "ingredient", nil, 5, 1.0, 2, 0).
		WillReturnResult(pgxmock.NewResult("INSERT", 1))
	mock.ExpectQuery(sqlInsertCode).WithArgs("20", "Beta").WillReturnRows(idRows(2))
	mock.ExpectExec(sqlSetval).WithArgs(int64(20)).WillReturnResult(pgxmock.NewResult("SELECT", 1))
	mock.ExpectExec(sqlInsertItems).WithArgs(2, "ingredient", nil, 5, 2.0, 2, 0).
		WillReturnResult(pgxmock.NewResult("INSERT", 1))
	mock.ExpectExec(sqlRecalcProds).WithArgs([]int{1, 2}).
		WillReturnResult(pgxmock.NewResult("UPDATE", 2))
	mock.ExpectCommit()

	var got ImportResult
	assertJSON(t, do(newTestHandler(mock).Import, http.MethodPost, "/api/products/import", "", body),
		http.StatusOK, &got)
	if want := (ImportResult{Imported: 2}); got != want {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestImportAllSkippedWritesNothing(t *testing.T) {
	// The file repeats what the database stores: not even a transaction
	// is opened.
	body := importBody(`{"code":"1001","name":"Keyboard","items":[` +
		strings.Replace(itemJSON, "%g", "10", 1) + `]}`)

	mock := newMock(t)
	queueIngredientRefs(mock, 2, 5, "MASS")
	mock.ExpectQuery(sqlGetCodes).WithArgs([]string{"1001"}).WillReturnRows(productRows(keyboard))
	mock.ExpectQuery(sqlItems).WithArgs([]int{1}).
		WillReturnRows(itemsRows(itemGroup{1, keyboard.Items}))
	mock.ExpectQuery(sqlNamesTaken).WithArgs([]string{"Keyboard"}).
		WillReturnRows(pgxmock.NewRows([]string{"id", "name"}).AddRow(1, "Keyboard"))
	// No Begin, no Exec, no Commit expected.

	var got ImportResult
	assertJSON(t, do(newTestHandler(mock).Import, http.MethodPost, "/api/products/import", "", body),
		http.StatusOK, &got)
	if want := (ImportResult{Skipped: 1}); got != want {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestImportRejectsInvalidRows(t *testing.T) {
	// Every rejection happens before a single round trip: the row numbers
	// in the message are the 1-based positions of the file.
	tooMany := `{"products":[` +
		strings.TrimSuffix(strings.Repeat(`{"name":"p"},`, 1001), ",") + `]}`

	cases := map[string]struct{ body, msg string }{
		"empty products":   {`{"products":[]}`, "at least one row"},
		"missing products": {`{}`, "at least one row"},
		"unknown field":    {`{"item":[]}`, "unknown field"},
		"missing name":     {importBody(`{"code":"1","name":"  ","items":[` + importLine + `]}`), "row 1: name is required"},
		"bad code":         {importBody(`{"code":"a1","name":"a","items":[` + importLine + `]}`), "row 1: code must contain only digits"},
		"no items":         {importBody(`{"name":"a"}`), "row 1: a product must contain at least one item"},
		"missing unitId": {importBody(`{"name":"a","items":[{"lineType":"ingredient","ingredientId":5,"quantity":1}]}`),
			"row 1: item unitId is required"},
		"bad quantity": {importBody(`{"name":"a","items":[{"lineType":"ingredient","ingredientId":5,"quantity":0,"unitId":2}]}`),
			"row 1: item quantity must be > 0"},
		"every row at once": {importBody(
			`{"name":"","items":[`+importLine+`]}`,
			`{"name":"b","items":[{"lineType":"ingredient","ingredientId":5,"quantity":1}]}`,
		), "row 1: name is required; row 2: item unitId is required"},
		"dup code in file": {importBody(
			`{"code":"5","name":"a","items":[`+importLine+`]}`,
			`{"code":"5","name":"b","items":[`+importLine+`]}`,
		), "row 2: code 5 already used by row 1"},
		"dup name in file": {importBody(
			`{"name":"Coca","items":[`+importLine+`]}`,
			`{"name":"coca","items":[`+importLine+`]}`,
		), `row 2: name "coca" already used by row 1`},
		"too many rows": {tooMany, "too many rows: 1001 (max 1000)"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			mock := newMock(t) // rejected before any database round trip
			assertError(t,
				do(newTestHandler(mock).Import, http.MethodPost, "/api/products/import", "", tc.body),
				http.StatusBadRequest, tc.msg)
		})
	}
}

func TestImportNameConflicts(t *testing.T) {
	t.Run("name owned by another product", func(t *testing.T) {
		// Without codes the code lookup costs no round trip.
		mock := newMock(t)
		queueIngredientRefs(mock, 2, 5, "MASS")
		mock.ExpectQuery(sqlNamesTaken).WithArgs([]string{"Keyboard"}).
			WillReturnRows(pgxmock.NewRows([]string{"id", "name"}).AddRow(9, "Keyboard"))

		assertError(t,
			do(newTestHandler(mock).Import, http.MethodPost, "/api/products/import", "",
				importBody(`{"name":"Keyboard","items":[`+strings.Replace(itemJSON, "%g", "10", 1)+`]}`)),
			http.StatusConflict, "row 1: name already exists")
	})

	t.Run("name owned by a product of the same batch", func(t *testing.T) {
		// The batch updates that product, so its name never blocks the
		// file: the row is written like any other.
		changed := Product{ID: 1, Code: "1001", Name: "Keyboard", Price: 0, Stock: 3,
			Items: []ProductItem{flourLine}}
		mock := newMock(t)
		queueIngredientRefs(mock, 2, 5, "MASS")
		mock.ExpectQuery(sqlGetCodes).WithArgs([]string{"1001"}).WillReturnRows(productRows(changed))
		mock.ExpectQuery(sqlItems).WithArgs([]int{1}).
			WillReturnRows(itemsRows(itemGroup{1, changed.Items}))
		mock.ExpectQuery(sqlNamesTaken).WithArgs([]string{"Keyboard"}).
			WillReturnRows(pgxmock.NewRows([]string{"id", "name"}).AddRow(1, "Keyboard"))
		mock.ExpectBegin()
		mock.ExpectQuery(sqlUpdateName).WithArgs("Keyboard", 1).WillReturnRows(idRows(1))
		mock.ExpectExec(sqlDeleteItems).WithArgs(1).WillReturnResult(pgxmock.NewResult("DELETE", 1))
		mock.ExpectExec(sqlInsertItems).WithArgs(1, "ingredient", nil, 5, 20.0, 2, 0).
			WillReturnResult(pgxmock.NewResult("INSERT", 1))
		mock.ExpectExec(sqlRecalcProds).WithArgs([]int{1}).
			WillReturnResult(pgxmock.NewResult("UPDATE", 1))
		mock.ExpectCommit()

		var got ImportResult
		assertJSON(t,
			do(newTestHandler(mock).Import, http.MethodPost, "/api/products/import", "",
				importBody(`{"code":"1001","name":"Keyboard","items":[`+
					strings.Replace(itemJSON, "%g", "20", 1)+`]}`)),
			http.StatusOK, &got)
		if want := (ImportResult{Updated: 1}); got != want {
			t.Fatalf("got %+v, want %+v", got, want)
		}
	})
}

func TestImportDBErrors(t *testing.T) {
	oneRow := importBody(`{"code":"777","name":"a","items":[` +
		strings.Replace(itemJSON, "%g", "1", 1) + `]}`)
	changed := importBody(`{"code":"1001","name":"Keyboard","items":[` +
		strings.Replace(itemJSON, "%g", "20", 1) + `]}`)

	cases := []struct {
		name   string
		body   string
		expect func(m pgxmock.PgxPoolIface)
		status int
		msg    string
	}{
		// A failure inside validateRefs is reported with its row number;
		// the repository's internal cause rides along in the message.
		{"refs fail", oneRow, func(m pgxmock.PgxPoolIface) {
			m.ExpectQuery(sqlUnitTypes).WithArgs([]int{2}).WillReturnError(errBoom)
		}, http.StatusBadRequest, "row 1: check units: boom"},
		{"refs missing", oneRow, func(m pgxmock.PgxPoolIface) {
			m.ExpectQuery(sqlUnitTypes).WithArgs([]int{2}).
				WillReturnRows(pgxmock.NewRows([]string{"id", "unit_type"}).AddRow(2, "MASS"))
			m.ExpectQuery(sqlIngUnitTypes).WithArgs([]int{5}).
				WillReturnRows(pgxmock.NewRows([]string{"id", "unit_type"}).AddRow(5, "MASS"))
			m.ExpectQuery(sqlIngredients).WithArgs([]int{5}).WillReturnRows(pgxmock.NewRows([]string{"id"}))
		}, http.StatusBadRequest, "row 1: ingredient not found"},
		{"code lookup fails", oneRow, func(m pgxmock.PgxPoolIface) {
			queueIngredientRefs(m, 2, 5, "MASS")
			m.ExpectQuery(sqlGetCodes).WithArgs([]string{"777"}).WillReturnError(errBoom)
		}, http.StatusInternalServerError, "internal server error"},
		{"name lookup fails", oneRow, func(m pgxmock.PgxPoolIface) {
			queueIngredientRefs(m, 2, 5, "MASS")
			m.ExpectQuery(sqlGetCodes).WithArgs([]string{"777"}).WillReturnRows(pgxmock.NewRows(productCols))
			m.ExpectQuery(sqlNamesTaken).WithArgs([]string{"a"}).WillReturnError(errBoom)
		}, http.StatusInternalServerError, "internal server error"},
		{"begin fails", oneRow, func(m pgxmock.PgxPoolIface) {
			queueIngredientRefs(m, 2, 5, "MASS")
			m.ExpectQuery(sqlGetCodes).WithArgs([]string{"777"}).WillReturnRows(pgxmock.NewRows(productCols))
			m.ExpectQuery(sqlNamesTaken).WithArgs([]string{"a"}).
				WillReturnRows(pgxmock.NewRows([]string{"id", "name"}))
			m.ExpectBegin().WillReturnError(errBoom)
		}, http.StatusInternalServerError, "internal server error"},
		{"duplicate code on insert", oneRow, func(m pgxmock.PgxPoolIface) {
			queueIngredientRefs(m, 2, 5, "MASS")
			m.ExpectQuery(sqlGetCodes).WithArgs([]string{"777"}).WillReturnRows(pgxmock.NewRows(productCols))
			m.ExpectQuery(sqlNamesTaken).WithArgs([]string{"a"}).
				WillReturnRows(pgxmock.NewRows([]string{"id", "name"}))
			m.ExpectBegin()
			m.ExpectQuery(sqlInsertCode).WithArgs("777", "a").WillReturnError(errUniqueCode)
			m.ExpectRollback()
		}, http.StatusConflict, "code already exists"},
		{"insert fails", oneRow, func(m pgxmock.PgxPoolIface) {
			queueIngredientRefs(m, 2, 5, "MASS")
			m.ExpectQuery(sqlGetCodes).WithArgs([]string{"777"}).WillReturnRows(pgxmock.NewRows(productCols))
			m.ExpectQuery(sqlNamesTaken).WithArgs([]string{"a"}).
				WillReturnRows(pgxmock.NewRows([]string{"id", "name"}))
			m.ExpectBegin()
			m.ExpectQuery(sqlInsertCode).WithArgs("777", "a").WillReturnError(errBoom)
			m.ExpectRollback()
		}, http.StatusInternalServerError, "internal server error"},
		{"update lost the row", changed, func(m pgxmock.PgxPoolIface) {
			queueIngredientRefs(m, 2, 5, "MASS")
			m.ExpectQuery(sqlGetCodes).WithArgs([]string{"1001"}).WillReturnRows(productRows(keyboard))
			m.ExpectQuery(sqlItems).WithArgs([]int{1}).
				WillReturnRows(itemsRows(itemGroup{1, keyboard.Items}))
			m.ExpectQuery(sqlNamesTaken).WithArgs([]string{"Keyboard"}).
				WillReturnRows(pgxmock.NewRows([]string{"id", "name"}).AddRow(1, "Keyboard"))
			m.ExpectBegin()
			// The row vanished between the lookup and the update.
			m.ExpectQuery(sqlUpdateName).WithArgs("Keyboard", 1).WillReturnRows(pgxmock.NewRows([]string{"id"}))
			m.ExpectRollback()
		}, http.StatusNotFound, "product not found"},
		{"commit fails", oneRow, func(m pgxmock.PgxPoolIface) {
			queueIngredientRefs(m, 2, 5, "MASS")
			m.ExpectQuery(sqlGetCodes).WithArgs([]string{"777"}).WillReturnRows(pgxmock.NewRows(productCols))
			m.ExpectQuery(sqlNamesTaken).WithArgs([]string{"a"}).
				WillReturnRows(pgxmock.NewRows([]string{"id", "name"}))
			m.ExpectBegin()
			m.ExpectQuery(sqlInsertCode).WithArgs("777", "a").WillReturnRows(idRows(1))
			m.ExpectExec(sqlSetval).WithArgs(int64(777)).WillReturnResult(pgxmock.NewResult("SELECT", 1))
			m.ExpectExec(sqlInsertItems).WithArgs(1, "ingredient", nil, 5, 1.0, 2, 0).
				WillReturnResult(pgxmock.NewResult("INSERT", 1))
			m.ExpectExec(sqlRecalcProds).WithArgs([]int{1}).
				WillReturnResult(pgxmock.NewResult("UPDATE", 1))
			m.ExpectCommit().WillReturnError(errBoom)
			m.ExpectRollback()
		}, http.StatusInternalServerError, "internal server error"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			mock := newMock(t)
			tc.expect(mock)
			assertError(t,
				do(newTestHandler(mock).Import, http.MethodPost, "/api/products/import", "", tc.body),
				tc.status, tc.msg)
		})
	}
}
