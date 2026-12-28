package product

import (
	"net/http"
	"strings"
	"testing"

	"github.com/pashagolub/pgxmock/v6"
)

// ---- Import and the list cache -------------------------------------------

// An import rewrites the catalog, so it must drop the cached lists the way
// Create/Update/Delete do: otherwise the listing served right after an
// import keeps the rows the file just replaced until the TTL expires.
//
// The test seeds the cache with one product, imports a second one and then
// reads again: the repository answers with both products, so a stale cache
// (which would still hold the one-product page) fails both the assertion
// below and the queued expectations.
func TestImportClearsTheListCache(t *testing.T) {
	mouse := Product{ID: 2, Code: "1002", Name: "Mouse", Price: 10, Items: []ProductItem{}}

	mock := newMock(t)
	// First read: one product, filled into the cache for the next caller.
	mock.ExpectQuery(sqlList).WillReturnRows(productRows(keyboard))
	mock.ExpectQuery(sqlItems).WithArgs([]int{1}).
		WillReturnRows(itemsRows(itemGroup{1, keyboard.Items}))

	// The import adds a product: refs first, then the code/name lookups,
	// then the transaction (insert, sequence, lines, price recalculation).
	queueIngredientRefs(mock, 2, 5, "MASS")
	mock.ExpectQuery(sqlGetCodes).WithArgs([]string{"3001"}).
		WillReturnRows(pgxmock.NewRows(productCols))
	mock.ExpectQuery(sqlNamesTaken).WithArgs([]string{"Gadget"}).
		WillReturnRows(pgxmock.NewRows([]string{"id", "name"}))
	mock.ExpectBegin()
	mock.ExpectQuery(sqlInsertCode).WithArgs("3001", "Gadget").WillReturnRows(idRows(3))
	mock.ExpectExec(sqlSetval).WithArgs(int64(3001)).WillReturnResult(pgxmock.NewResult("SELECT", 1))
	mock.ExpectExec(sqlInsertItems).WithArgs(3, "ingredient", nil, 5, 10.0, 2, 0).
		WillReturnResult(pgxmock.NewResult("INSERT", 1))
	mock.ExpectExec(sqlRecalcProds).WithArgs([]int{3}).
		WillReturnResult(pgxmock.NewResult("UPDATE", 1))
	mock.ExpectCommit()

	// Second read: the repository answers again with both products. Had
	// the import left the cache in place, this List would return the stale
	// one-product page instead and these expectations would stay unmet.
	mock.ExpectQuery(sqlList).WillReturnRows(productRows(keyboard, mouse))
	mock.ExpectQuery(sqlItems).WithArgs([]int{1, 2}).
		WillReturnRows(itemsRows(itemGroup{1, keyboard.Items}))

	h := newTestHandler(mock)

	var before []Product
	assertJSON(t, do(h.List, http.MethodGet, "/api/products", "", ""),
		http.StatusOK, &before)
	if len(before) != 1 {
		t.Fatalf("first List returned %d products, want 1", len(before))
	}

	var got ImportResult
	assertJSON(t, do(h.Create, http.MethodPost, "/api/products", "", importBody(
		`{"code":"3001","name":"Gadget","items":[`+strings.Replace(itemJSON, "%g", "10", 1)+`]}`,
	)), http.StatusOK, &got)
	if want := (ImportResult{Imported: 1}); got != want {
		t.Fatalf("import = %+v, want %+v", got, want)
	}

	var after []Product
	assertJSON(t, do(h.List, http.MethodGet, "/api/products", "", ""),
		http.StatusOK, &after)
	if len(after) != 2 {
		t.Fatalf("List after Import returned %d products, want 2 (Import must drop the cached list)", len(after))
	}
}
