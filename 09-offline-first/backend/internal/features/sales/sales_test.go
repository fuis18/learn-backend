package sales

import (
	"net/http"
	"reflect"
	"regexp"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/pashagolub/pgxmock/v6"
)

// The tests drive the whole slice (handler → service → repository) over
// a mocked pool, the same way api.NewHandler wires it in production: what
// is asserted is the HTTP answer, because that is the contract the
// frontend sees.
//
// A sale moves money and ingredient stock in the same transaction, so
// Create and Delete hand the service a prepared transaction: the lookups
// run on the pool, everything the transaction writes runs on it, and the
// stock package (demand → lock → change) is mocked at its SQL.

// sqlPageAny matches the page query of a filtered listing: the filter
// arguments shift the LIMIT/OFFSET placeholders, so the fragment stops
// before them and the test asserts the arguments instead.
var sqlPageAny = regexp.QuoteMeta("ORDER BY s.date DESC, s.id DESC LIMIT")

// reportOne is the stored report most report tests use.
var reportOne = SaleReport{
	ID: 3, SaleID: 1, Reason: "wrong price", Status: "pending", ReportedAt: "2026-01-02T10:00:00",
}

// aggRows builds the aggregate row List reads before the page: how many
// sales match the filter, their sum and the reported sale ids.
func aggRows(count int64, total float64, reported []int64) *pgxmock.Rows {
	return pgxmock.NewRows([]string{"count", "total", "reported"}).
		AddRow(count, total, reported)
}

// reportRows builds a sale_reports row as the repository reads it.
func reportRows(r SaleReport) *pgxmock.Rows {
	return pgxmock.NewRows([]string{"id", "sale_id", "reason", "status", "reported_at"}).
		AddRow(r.ID, r.SaleID, r.Reason, r.Status, r.ReportedAt)
}

// ---- List ---------------------------------------------------------------

func TestList(t *testing.T) {
	// One round trip for the aggregates and one for the page: the lines of
	// a sale are loaded by GET /api/sales/{id}/items, not by the listing.
	mock := newMock(t)
	mock.ExpectQuery(sqlSalesAgg).WillReturnRows(aggRows(2, 13.5, []int64{1}))
	mock.ExpectQuery(sqlSalesPage).WithArgs(10, 0).
		WillReturnRows(saleRows(saleOne, saleTwo))

	var got SalesListResponse
	assertJSON(t, do(newTestHandler(mock).List, http.MethodGet, "/api/sales", "", ""),
		http.StatusOK, &got)
	if len(got.Items) != 2 || got.Count != 2 || got.Total != 13.5 {
		t.Fatalf("got %+v, want 2 sales, count 2 and total 13.5", got)
	}
	if !reflect.DeepEqual(got.ReportedIDs, []int{1}) {
		t.Fatalf("reportedIds = %+v, want [1]", got.ReportedIDs)
	}
}

func TestListEmptyIsArray(t *testing.T) {
	mock := newMock(t)
	mock.ExpectQuery(sqlSalesAgg).WillReturnRows(aggRows(0, 0, []int64{}))
	mock.ExpectQuery(sqlSalesPage).WithArgs(10, 0).WillReturnRows(saleRows())

	var got SalesListResponse
	assertJSON(t, do(newTestHandler(mock).List, http.MethodGet, "/api/sales", "", ""),
		http.StatusOK, &got)
	if got.Items == nil || len(got.Items) != 0 {
		t.Fatalf("items = %+v, want an empty array", got.Items)
	}
	if got.ReportedIDs == nil {
		t.Fatal("reportedIds = null, want an empty array")
	}
}

func TestListPagination(t *testing.T) {
	cases := []struct {
		name         string
		query        string
		limit, ofset int
	}{
		{"defaults", "", 10, 0},
		{"explicit page", "?limit=3&offset=20", 3, 20},
		{"limit floor", "?limit=1", 1, 0},
		{"limit cap", "?limit=100&offset=5", 100, 5},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			mock := newMock(t)
			mock.ExpectQuery(sqlSalesAgg).WillReturnRows(aggRows(0, 0, []int64{}))
			mock.ExpectQuery(sqlSalesPage).WithArgs(tc.limit, tc.ofset).
				WillReturnRows(saleRows())

			var got SalesListResponse
			assertJSON(t, do(newTestHandler(mock).List, http.MethodGet, "/api/sales"+tc.query, "", ""),
				http.StatusOK, &got)
		})
	}
}

func TestListInvalidPage(t *testing.T) {
	// Bad pagination never reaches the database: it is answered with 400.
	cases := []struct{ query, msg string }{
		{"?limit=0", "limit must be an integer between 1 and 100"},
		{"?limit=101", "limit must be an integer between 1 and 100"},
		{"?limit=abc", "limit must be an integer between 1 and 100"},
		{"?offset=-1", "offset must be a non-negative integer"},
		{"?offset=x", "offset must be a non-negative integer"},
	}
	for _, tc := range cases {
		t.Run(tc.query, func(t *testing.T) {
			mock := newMock(t) // no expectation: nothing may be queried
			assertError(t, do(newTestHandler(mock).List, http.MethodGet, "/api/sales"+tc.query, "", ""),
				http.StatusBadRequest, tc.msg)
		})
	}
}

func TestListFilters(t *testing.T) {
	// The validated window is passed to both queries: the aggregates first
	// (with the filter args only) and then the page (filter args followed
	// by limit and offset).
	cases := []struct {
		name, query string
		args        []any
	}{
		{"from and to", "?from=2026-01-15&to=2026-01-16",
			[]any{"2026-01-15", "2026-01-16"}},
		{"time window", "?timeFrom=09:00&timeTo=18:00",
			[]any{"09:00", "18:00"}},
		{"both windows", "?from=2026-01-01&to=2026-01-31&timeFrom=09:00&timeTo=18:00",
			[]any{"2026-01-01", "2026-01-31", "09:00", "18:00"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			mock := newMock(t)
			mock.ExpectQuery(sqlSalesAgg).WithArgs(tc.args...).
				WillReturnRows(aggRows(0, 0, []int64{}))
			pageArgs := append(append([]any{}, tc.args...), 10, 0)
			mock.ExpectQuery(sqlPageAny).WithArgs(pageArgs...).
				WillReturnRows(saleRows())

			var got SalesListResponse
			assertJSON(t, do(newTestHandler(mock).List, http.MethodGet, "/api/sales"+tc.query, "", ""),
				http.StatusOK, &got)
		})
	}
}

func TestListBadFilters(t *testing.T) {
	// Bad filters never reach the database: they are answered with 400.
	cases := []struct{ name, query, msg string }{
		{"from without to", "?from=2026-01-15", "from and to must be sent together"},
		{"bad date format", "?from=2026/01/15&to=2026-01-16",
			"from must be a date in YYYY-MM-DD format"},
		{"not a calendar date", "?from=2026-13-45&to=2026-13-46",
			"from must be a valid calendar date"},
		{"from after to", "?from=2026-01-16&to=2026-01-15",
			"from must not be after to"},
		{"timeFrom without timeTo", "?timeFrom=09:00",
			"timeFrom and timeTo must be sent together"},
		{"bad time format", "?timeFrom=9:00&timeTo=18:00",
			"timeFrom must be a time in HH:MM format"},
		{"timeFrom after timeTo", "?timeFrom=18:00&timeTo=09:00",
			"timeFrom must not be after timeTo"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			mock := newMock(t) // no expectation: nothing may be queried
			assertError(t, do(newTestHandler(mock).List, http.MethodGet, "/api/sales"+tc.query, "", ""),
				http.StatusBadRequest, tc.msg)
		})
	}
}

func TestListErrors(t *testing.T) {
	// The aggregate fails → 500.
	mock := newMock(t)
	mock.ExpectQuery(sqlSalesAgg).WillReturnError(errBoom)
	assertError(t, do(newTestHandler(mock).List, http.MethodGet, "/api/sales", "", ""),
		http.StatusInternalServerError, "internal server error")

	// The page fails after the aggregate answered → 500.
	mock = newMock(t)
	mock.ExpectQuery(sqlSalesAgg).WillReturnRows(aggRows(1, 5, []int64{}))
	mock.ExpectQuery(sqlSalesPage).WithArgs(10, 0).WillReturnError(errBoom)
	assertError(t, do(newTestHandler(mock).List, http.MethodGet, "/api/sales", "", ""),
		http.StatusInternalServerError, "internal server error")
}

// ---- Export (GET /api/sales/export) -------------------------------------

func TestExport(t *testing.T) {
	// Every sale and every line matching the filter, without pagination.
	mock := newMock(t)
	mock.ExpectQuery(sqlExportSales).WillReturnRows(saleRows(saleOne, saleTwo))
	mock.ExpectQuery(sqlExportItems).WillReturnRows(itemRows(itemOne))

	var got SalesExport
	assertJSON(t, do(newTestHandler(mock).Export, http.MethodGet, "/api/sales/export", "", ""),
		http.StatusOK, &got)
	if len(got.Sales) != 2 || len(got.Items) != 1 {
		t.Fatalf("got %d sales and %d items, want 2 and 1", len(got.Sales), len(got.Items))
	}
}

func TestExportEmptyIsArray(t *testing.T) {
	mock := newMock(t)
	mock.ExpectQuery(sqlExportSales).WillReturnRows(saleRows())
	mock.ExpectQuery(sqlExportItems).WillReturnRows(itemRows())

	var got SalesExport
	assertJSON(t, do(newTestHandler(mock).Export, http.MethodGet, "/api/sales/export", "", ""),
		http.StatusOK, &got)
	if got.Sales == nil || got.Items == nil {
		t.Fatalf("sales = %+v items = %+v, want empty arrays", got.Sales, got.Items)
	}
}

func TestExportBadFilter(t *testing.T) {
	mock := newMock(t) // rejected before any database round trip
	assertError(t, do(newTestHandler(mock).Export, http.MethodGet, "/api/sales/export?from=2026-01-15", "", ""),
		http.StatusBadRequest, "from and to must be sent together")
}

func TestExportErrors(t *testing.T) {
	// The sales query fails → 500.
	mock := newMock(t)
	mock.ExpectQuery(sqlExportSales).WillReturnError(errBoom)
	assertError(t, do(newTestHandler(mock).Export, http.MethodGet, "/api/sales/export", "", ""),
		http.StatusInternalServerError, "internal server error")

	// The items query fails after the sales answered → 500.
	mock = newMock(t)
	mock.ExpectQuery(sqlExportSales).WillReturnRows(saleRows(saleOne))
	mock.ExpectQuery(sqlExportItems).WillReturnError(errBoom)
	assertError(t, do(newTestHandler(mock).Export, http.MethodGet, "/api/sales/export", "", ""),
		http.StatusInternalServerError, "internal server error")
}

// ---- Items (GET /api/sales/{id}/items) ----------------------------------

func TestItems(t *testing.T) {
	// The sale must exist first; its lines come joined with the product.
	mock := newMock(t)
	mock.ExpectQuery(sqlSaleExists).WithArgs(1).WillReturnRows(existsRows(true))
	mock.ExpectQuery(sqlSaleItems).WithArgs(1).WillReturnRows(itemRows(itemOne))

	var got []SaleItem
	assertJSON(t, do(newTestHandler(mock).Items, http.MethodGet, "/api/sales/1/items", "1", ""),
		http.StatusOK, &got)
	if !reflect.DeepEqual(got, []SaleItem{itemOne}) {
		t.Fatalf("got %+v, want %+v", got, itemOne)
	}
}

func TestItemsNotFound(t *testing.T) {
	mock := newMock(t)
	mock.ExpectQuery(sqlSaleExists).WithArgs(9).WillReturnRows(existsRows(false))
	assertError(t, do(newTestHandler(mock).Items, http.MethodGet, "/api/sales/9/items", "9", ""),
		http.StatusNotFound, "sale not found")
}

func TestItemsBadID(t *testing.T) {
	mock := newMock(t) // no expectation: nothing may be queried
	assertError(t, do(newTestHandler(mock).Items, http.MethodGet, "/api/sales/abc/items", "abc", ""),
		http.StatusBadRequest, "id must be a positive integer")
}

func TestItemsErrors(t *testing.T) {
	// The existence check fails → 500.
	mock := newMock(t)
	mock.ExpectQuery(sqlSaleExists).WithArgs(1).WillReturnError(errBoom)
	assertError(t, do(newTestHandler(mock).Items, http.MethodGet, "/api/sales/1/items", "1", ""),
		http.StatusInternalServerError, "internal server error")

	// The lines fail after the check answered → 500.
	mock = newMock(t)
	mock.ExpectQuery(sqlSaleExists).WithArgs(1).WillReturnRows(existsRows(true))
	mock.ExpectQuery(sqlSaleItems).WithArgs(1).WillReturnError(errBoom)
	assertError(t, do(newTestHandler(mock).Items, http.MethodGet, "/api/sales/1/items", "1", ""),
		http.StatusInternalServerError, "internal server error")
}

// ---- Create (POST /api/sales) -------------------------------------------

func TestCreate(t *testing.T) {
	// The product lookup runs on the pool before the transaction opens;
	// the stock movement (demand → lock → change) runs on the transaction.
	mock := newMock(t)
	queueCreatePreamble(mock, 1)
	queueSaleHeader(mock, 7, 3)
	mock.ExpectExec(sqlInsertItem).WithArgs(7, 1, 2, 1.5).
		WillReturnResult(pgxmock.NewResult("INSERT", 1))
	queueReserve(mock, 1, 2, 5, 6, 10)
	mock.ExpectCommit()

	rec := do(newTestHandler(mock).Create, http.MethodPost, "/api/sales", "", oneItemBody)
	var got Sale
	assertJSON(t, rec, http.StatusCreated, &got)
	if got.ID != 7 || got.Total != 3 || got.Date != "2026-01-01T10:00:00" {
		t.Fatalf("got %+v, want id 7, total 3 and the stored date", got)
	}
	if loc := rec.Header().Get("Location"); loc != "/api/sales/7" {
		t.Fatalf("Location = %q, want /api/sales/7", loc)
	}
}

func TestCreateRoundsTheTotal(t *testing.T) {
	// 3 × 10.125 = 30.375 → 30.38: money is NUMERIC(12,2).
	mock := newMock(t)
	queueCreatePreamble(mock, 2)
	queueSaleHeader(mock, 8, 30.38)
	mock.ExpectExec(sqlInsertItem).WithArgs(8, 2, 3, 10.125).
		WillReturnResult(pgxmock.NewResult("INSERT", 1))
	queueReserve(mock, 2, 3, 5, 30, 50)
	mock.ExpectCommit()

	body := `{"total":0,"items":[{"product_id":2,"quantity":3,"price":10.125}]}`
	var got Sale
	assertJSON(t, do(newTestHandler(mock).Create, http.MethodPost, "/api/sales", "", body),
		http.StatusCreated, &got)
	if got.Total != 30.38 {
		t.Fatalf("total = %v, want 30.38", got.Total)
	}
}

func TestCreateManyLines(t *testing.T) {
	// The total is the sum of the lines (2 × 10.25 + 1 × 30 = 50.50) and
	// every line is written with its unit price at the time of sale.
	mock := newMock(t)
	queueCreatePreamble(mock, 1, 2)
	queueSaleHeader(mock, 9, 50.5)
	mock.ExpectExec(sqlInsertItem).WithArgs(9, 1, 2, 10.25).
		WillReturnResult(pgxmock.NewResult("INSERT", 1))
	mock.ExpectExec(sqlInsertItem).WithArgs(9, 2, 1, 30.0).
		WillReturnResult(pgxmock.NewResult("INSERT", 1))
	// One demand query carries both product lines.
	mock.ExpectQuery(sqlDemand).WithArgs([]int{1, 2}, []int{2, 1}).
		WillReturnRows(pgxmock.NewRows([]string{"ingredient_id", "amount"}).
			AddRow(5, 30.0))
	mock.ExpectQuery(sqlLockIng).WithArgs([]int{5}).
		WillReturnRows(pgxmock.NewRows([]string{"id", "name", "stock", "abbreviation"}).
			AddRow(5, "Flour", 50.0, "g"))
	mock.ExpectExec(sqlChange).WithArgs(5, -30.0).
		WillReturnResult(pgxmock.NewResult("UPDATE", 1))
	mock.ExpectCommit()

	body := `{"total":0,"items":[` +
		`{"product_id":1,"quantity":2,"price":10.25},` +
		`{"product_id":2,"quantity":1,"price":30}]}`
	var got Sale
	assertJSON(t, do(newTestHandler(mock).Create, http.MethodPost, "/api/sales", "", body),
		http.StatusCreated, &got)
	if got.Total != 50.5 {
		t.Fatalf("total = %v, want 50.5", got.Total)
	}
}

func TestCreateInvalidRequest(t *testing.T) {
	cases := []struct{ name, body, msg string }{
		{"unknown field", `{"customer":"Ana","items":[]}`, "unknown field"},
		{"not an object", `[]`, "invalid JSON body"},
		{"garbage", `not json`, "invalid JSON body"},
		{"two objects", `{"total":1} {"total":2}`, "single JSON object"},
		{"no lines", `{"total":0,"items":[]}`, "items must not be empty"},
		{"zero product", `{"total":0,"items":[{"product_id":0,"quantity":1,"price":1}]}`,
			"items[0].product_id must be a positive integer"},
		{"negative quantity", `{"total":0,"items":[{"product_id":1,"quantity":-1,"price":1}]}`,
			"items[0].quantity must be >= 0"},
		{"negative price", `{"total":0,"items":[{"product_id":1,"quantity":1,"price":-1}]}`,
			"items[0].price must be >= 0"},
		{"repeated product",
			`{"total":0,"items":[{"product_id":1,"quantity":1,"price":1},` +
				`{"product_id":1,"quantity":2,"price":1}]}`,
			"items must not repeat the same product"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			mock := newMock(t) // rejected before any database round trip
			assertError(t, do(newTestHandler(mock).Create, http.MethodPost, "/api/sales", "", tc.body),
				http.StatusBadRequest, tc.msg)
		})
	}
}

func TestCreateUnknownProduct(t *testing.T) {
	// The lookup runs before the transaction opens: an unknown product is
	// a client mistake (400), not a missing resource the client chose.
	mock := newMock(t)
	mock.ExpectQuery(sqlCheckProds).WithArgs([]int32{9}).
		WillReturnRows(pgxmock.NewRows([]string{"id"}))
	assertError(t, do(newTestHandler(mock).Create, http.MethodPost, "/api/sales", "",
		`{"total":1,"items":[{"product_id":9,"quantity":1,"price":1}]}`),
		http.StatusBadRequest, "product 9 does not exist")
}

func TestCreateProductLookupError(t *testing.T) {
	mock := newMock(t)
	mock.ExpectQuery(sqlCheckProds).WithArgs([]int32{1}).WillReturnError(errBoom)
	assertError(t, do(newTestHandler(mock).Create, http.MethodPost, "/api/sales", "", oneItemBody),
		http.StatusInternalServerError, "internal server error")
}

func TestCreateInsertErrors(t *testing.T) {
	cases := []struct {
		name   string
		expect func(m pgxmock.PgxPoolIface)
		status int
		msg    string
	}{
		{"begin fails", func(m pgxmock.PgxPoolIface) {
			m.ExpectQuery(sqlCheckProds).WithArgs([]int32{1}).
				WillReturnRows(pgxmock.NewRows([]string{"id"}).AddRow(1))
			m.ExpectBegin().WillReturnError(errBoom)
		}, http.StatusInternalServerError, "internal server error"},
		{"insert sale fails", func(m pgxmock.PgxPoolIface) {
			queueCreatePreamble(m, 1)
			m.ExpectQuery(sqlInsertSale).WithArgs(3.0).WillReturnError(errBoom)
			m.ExpectRollback()
		}, http.StatusInternalServerError, "internal server error"},
		{"item insert fails", func(m pgxmock.PgxPoolIface) {
			queueCreatePreamble(m, 1)
			queueSaleHeader(m, 7, 3)
			m.ExpectExec(sqlInsertItem).WithArgs(7, 1, 2, 1.5).WillReturnError(errBoom)
			m.ExpectRollback()
		}, http.StatusInternalServerError, "internal server error"},
		{"commit fails", func(m pgxmock.PgxPoolIface) {
			queueCreatePreamble(m, 1)
			queueSaleHeader(m, 7, 3)
			m.ExpectExec(sqlInsertItem).WithArgs(7, 1, 2, 1.5).
				WillReturnResult(pgxmock.NewResult("INSERT", 1))
			queueReserve(m, 1, 2, 5, 6, 10)
			m.ExpectCommit().WillReturnError(errBoom)
			m.ExpectRollback()
		}, http.StatusInternalServerError, "internal server error"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			mock := newMock(t)
			tc.expect(mock)
			assertError(t, do(newTestHandler(mock).Create, http.MethodPost, "/api/sales", "", oneItemBody),
				tc.status, tc.msg)
		})
	}
}

// ---- Create: the stock movement -----------------------------------------

func TestCreateInsufficientStock(t *testing.T) {
	// The lock reads 5 g but the sale needs 6: 409 and nothing committed,
	// so the sale and the stock stay untouched.
	mock := newMock(t)
	queueCreatePreamble(mock, 1)
	queueSaleHeader(mock, 7, 3)
	mock.ExpectExec(sqlInsertItem).WithArgs(7, 1, 2, 1.5).
		WillReturnResult(pgxmock.NewResult("INSERT", 1))
	queueDemand(mock, 1, 2, 5, 6)
	queueLock(mock, 5, 5) // 5 available < 6 needed
	mock.ExpectRollback()

	assertError(t, do(newTestHandler(mock).Create, http.MethodPost, "/api/sales", "", oneItemBody),
		http.StatusConflict,
		`insufficient stock for "Flour": 5 g available, 6 g needed`)
}

func TestCreateStockErrors(t *testing.T) {
	cases := []struct {
		name   string
		expect func(m pgxmock.PgxPoolIface)
	}{
		{"demand fails", func(m pgxmock.PgxPoolIface) {
			queueCreatePreamble(m, 1)
			queueSaleHeader(m, 7, 3)
			m.ExpectExec(sqlInsertItem).WithArgs(7, 1, 2, 1.5).
				WillReturnResult(pgxmock.NewResult("INSERT", 1))
			m.ExpectQuery(sqlDemand).WithArgs([]int{1}, []int{2}).
				WillReturnError(errBoom)
			m.ExpectRollback()
		}},
		{"lock fails", func(m pgxmock.PgxPoolIface) {
			queueCreatePreamble(m, 1)
			queueSaleHeader(m, 7, 3)
			m.ExpectExec(sqlInsertItem).WithArgs(7, 1, 2, 1.5).
				WillReturnResult(pgxmock.NewResult("INSERT", 1))
			m.ExpectQuery(sqlDemand).WithArgs([]int{1}, []int{2}).
				WillReturnRows(pgxmock.NewRows([]string{"ingredient_id", "amount"}).
					AddRow(5, 6.0))
			m.ExpectQuery(sqlLockIng).WithArgs([]int{5}).WillReturnError(errBoom)
			m.ExpectRollback()
		}},
		{"change fails", func(m pgxmock.PgxPoolIface) {
			queueCreatePreamble(m, 1)
			queueSaleHeader(m, 7, 3)
			m.ExpectExec(sqlInsertItem).WithArgs(7, 1, 2, 1.5).
				WillReturnResult(pgxmock.NewResult("INSERT", 1))
			queueDemand(m, 1, 2, 5, 6)
			queueLock(m, 5, 10)
			m.ExpectExec(sqlChange).WithArgs(5, -6.0).WillReturnError(errBoom)
			m.ExpectRollback()
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			mock := newMock(t)
			tc.expect(mock)
			assertError(t, do(newTestHandler(mock).Create, http.MethodPost, "/api/sales", "", oneItemBody),
				http.StatusInternalServerError, "internal server error")
		})
	}
}

// ---- Delete (DELETE /api/sales/{id}) ------------------------------------

func TestDelete(t *testing.T) {
	// The lines are read inside the transaction first: they are the ones
	// whose stock the sale gives back (demand → lock → add).
	mock := newMock(t)
	mock.ExpectBegin()
	mock.ExpectQuery(sqlSaleLines).WithArgs(1).
		WillReturnRows(pgxmock.NewRows([]string{"product_id", "quantity"}).
			AddRow(1, 2))
	queueRelease(mock, 1, 2, 5, 6, 6)
	mock.ExpectExec(sqlDelSale).WithArgs(1).
		WillReturnResult(pgxmock.NewResult("DELETE", 1))
	mock.ExpectCommit()

	rec := do(newTestHandler(mock).Delete, http.MethodDelete, "/api/sales/1", "1", "")
	if rec.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want 204 (body %s)", rec.Code, rec.Body)
	}
}

func TestDeleteZeroQuantityLine(t *testing.T) {
	// A line of 0 bundles demands nothing: no stock query at all.
	mock := newMock(t)
	mock.ExpectBegin()
	mock.ExpectQuery(sqlSaleLines).WithArgs(1).
		WillReturnRows(pgxmock.NewRows([]string{"product_id", "quantity"}).
			AddRow(1, 0))
	mock.ExpectExec(sqlDelSale).WithArgs(1).
		WillReturnResult(pgxmock.NewResult("DELETE", 1))
	mock.ExpectCommit()

	rec := do(newTestHandler(mock).Delete, http.MethodDelete, "/api/sales/1", "1", "")
	if rec.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want 204 (body %s)", rec.Code, rec.Body)
	}
}

func TestDeleteNotFound(t *testing.T) {
	// An unknown sale has no lines, so the delete runs and reports the
	// missing row: 404, nothing committed.
	mock := newMock(t)
	mock.ExpectBegin()
	mock.ExpectQuery(sqlSaleLines).WithArgs(9).
		WillReturnRows(pgxmock.NewRows([]string{"product_id", "quantity"}))
	mock.ExpectExec(sqlDelSale).WithArgs(9).
		WillReturnResult(pgxmock.NewResult("DELETE", 0))

	assertError(t, do(newTestHandler(mock).Delete, http.MethodDelete, "/api/sales/9", "9", ""),
		http.StatusNotFound, "sale not found")
}

func TestDeleteBadID(t *testing.T) {
	mock := newMock(t) // no expectation: nothing may be queried
	assertError(t, do(newTestHandler(mock).Delete, http.MethodDelete, "/api/sales/abc", "abc", ""),
		http.StatusBadRequest, "id must be a positive integer")
}

func TestDeleteErrors(t *testing.T) {
	cases := []struct {
		name   string
		expect func(m pgxmock.PgxPoolIface)
	}{
		{"begin fails", func(m pgxmock.PgxPoolIface) {
			m.ExpectBegin().WillReturnError(errBoom)
		}},
		{"reading lines fails", func(m pgxmock.PgxPoolIface) {
			m.ExpectBegin()
			m.ExpectQuery(sqlSaleLines).WithArgs(1).WillReturnError(errBoom)
			m.ExpectRollback()
		}},
		{"demand fails", func(m pgxmock.PgxPoolIface) {
			m.ExpectBegin()
			m.ExpectQuery(sqlSaleLines).WithArgs(1).
				WillReturnRows(pgxmock.NewRows([]string{"product_id", "quantity"}).
					AddRow(1, 2))
			m.ExpectQuery(sqlDemand).WithArgs([]int{1}, []int{2}).WillReturnError(errBoom)
			m.ExpectRollback()
		}},
		{"lock fails", func(m pgxmock.PgxPoolIface) {
			m.ExpectBegin()
			m.ExpectQuery(sqlSaleLines).WithArgs(1).
				WillReturnRows(pgxmock.NewRows([]string{"product_id", "quantity"}).
					AddRow(1, 2))
			m.ExpectQuery(sqlDemand).WithArgs([]int{1}, []int{2}).
				WillReturnRows(pgxmock.NewRows([]string{"ingredient_id", "amount"}).
					AddRow(5, 6.0))
			m.ExpectQuery(sqlLockIng).WithArgs([]int{5}).WillReturnError(errBoom)
			m.ExpectRollback()
		}},
		{"delete fails", func(m pgxmock.PgxPoolIface) {
			m.ExpectBegin()
			m.ExpectQuery(sqlSaleLines).WithArgs(1).
				WillReturnRows(pgxmock.NewRows([]string{"product_id", "quantity"}).
					AddRow(1, 2))
			queueRelease(m, 1, 2, 5, 6, 6)
			m.ExpectExec(sqlDelSale).WithArgs(1).WillReturnError(errBoom)
			m.ExpectRollback()
		}},
		{"commit fails", func(m pgxmock.PgxPoolIface) {
			m.ExpectBegin()
			m.ExpectQuery(sqlSaleLines).WithArgs(1).
				WillReturnRows(pgxmock.NewRows([]string{"product_id", "quantity"}).
					AddRow(1, 2))
			queueRelease(m, 1, 2, 5, 6, 6)
			m.ExpectExec(sqlDelSale).WithArgs(1).
				WillReturnResult(pgxmock.NewResult("DELETE", 1))
			m.ExpectCommit().WillReturnError(errBoom)
			m.ExpectRollback()
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			mock := newMock(t)
			tc.expect(mock)
			assertError(t, do(newTestHandler(mock).Delete, http.MethodDelete, "/api/sales/1", "1", ""),
				http.StatusInternalServerError, "internal server error")
		})
	}
}

// ---- Reports (POST/GET/DELETE /api/sales/{id}/report) -------------------

const reportBody = `{"reason":"wrong price"}`

func TestCreateReport(t *testing.T) {
	// The sale must exist first, then the report is stored with its
	// server-side timestamp.
	mock := newMock(t)
	mock.ExpectQuery(sqlSaleExists).WithArgs(1).WillReturnRows(existsRows(true))
	mock.ExpectQuery(sqlInsertRept).WithArgs(1, "wrong price").
		WillReturnRows(reportRows(reportOne))

	var got SaleReport
	assertJSON(t, do(newTestHandler(mock).CreateReport, http.MethodPost,
		"/api/sales/1/report", "1", reportBody), http.StatusCreated, &got)
	if !reflect.DeepEqual(got, reportOne) {
		t.Fatalf("got %+v, want %+v", got, reportOne)
	}
}

func TestCreateReportBlankReason(t *testing.T) {
	mock := newMock(t) // no expectation: nothing may be queried
	assertError(t, do(newTestHandler(mock).CreateReport, http.MethodPost,
		"/api/sales/1/report", "1", `{"reason":"  "}`),
		http.StatusBadRequest, "reason is required")
}

func TestCreateReportSaleNotFound(t *testing.T) {
	mock := newMock(t)
	mock.ExpectQuery(sqlSaleExists).WithArgs(9).WillReturnRows(existsRows(false))
	assertError(t, do(newTestHandler(mock).CreateReport, http.MethodPost,
		"/api/sales/9/report", "9", reportBody),
		http.StatusNotFound, "sale not found")
}

func TestCreateReportConflict(t *testing.T) {
	// A sale can be reported only once: the UNIQUE index answers 409.
	mock := newMock(t)
	mock.ExpectQuery(sqlSaleExists).WithArgs(1).WillReturnRows(existsRows(true))
	mock.ExpectQuery(sqlInsertRept).WithArgs(1, "wrong price").WillReturnError(errDupReport)
	assertError(t, do(newTestHandler(mock).CreateReport, http.MethodPost,
		"/api/sales/1/report", "1", reportBody),
		http.StatusConflict, "sale already reported")
}

func TestCreateReportErrors(t *testing.T) {
	// The existence check fails → 500.
	mock := newMock(t)
	mock.ExpectQuery(sqlSaleExists).WithArgs(1).WillReturnError(errBoom)
	assertError(t, do(newTestHandler(mock).CreateReport, http.MethodPost,
		"/api/sales/1/report", "1", reportBody),
		http.StatusInternalServerError, "internal server error")

	// The insert fails after the check answered → 500.
	mock = newMock(t)
	mock.ExpectQuery(sqlSaleExists).WithArgs(1).WillReturnRows(existsRows(true))
	mock.ExpectQuery(sqlInsertRept).WithArgs(1, "wrong price").WillReturnError(errBoom)
	assertError(t, do(newTestHandler(mock).CreateReport, http.MethodPost,
		"/api/sales/1/report", "1", reportBody),
		http.StatusInternalServerError, "internal server error")
}

func TestGetReport(t *testing.T) {
	mock := newMock(t)
	mock.ExpectQuery(sqlGetReport).WithArgs(1).WillReturnRows(reportRows(reportOne))

	var got SaleReport
	assertJSON(t, do(newTestHandler(mock).GetReport, http.MethodGet,
		"/api/sales/1/report", "1", ""), http.StatusOK, &got)
	if !reflect.DeepEqual(got, reportOne) {
		t.Fatalf("got %+v, want %+v", got, reportOne)
	}
}

func TestGetReportNotFound(t *testing.T) {
	// The frontend maps 404 to "this sale is not reported".
	mock := newMock(t)
	mock.ExpectQuery(sqlGetReport).WithArgs(1).WillReturnError(pgx.ErrNoRows)
	assertError(t, do(newTestHandler(mock).GetReport, http.MethodGet,
		"/api/sales/1/report", "1", ""),
		http.StatusNotFound, "report not found")
}

func TestGetReportError(t *testing.T) {
	mock := newMock(t)
	mock.ExpectQuery(sqlGetReport).WithArgs(1).WillReturnError(errBoom)
	assertError(t, do(newTestHandler(mock).GetReport, http.MethodGet,
		"/api/sales/1/report", "1", ""),
		http.StatusInternalServerError, "internal server error")
}

func TestDeleteReport(t *testing.T) {
	mock := newMock(t)
	mock.ExpectExec(sqlDelReport).WithArgs(1).
		WillReturnResult(pgxmock.NewResult("DELETE", 1))

	rec := do(newTestHandler(mock).DeleteReport, http.MethodDelete,
		"/api/sales/1/report", "1", "")
	if rec.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want 204 (body %s)", rec.Code, rec.Body)
	}
}

func TestDeleteReportNotFound(t *testing.T) {
	mock := newMock(t)
	mock.ExpectExec(sqlDelReport).WithArgs(1).
		WillReturnResult(pgxmock.NewResult("DELETE", 0))
	assertError(t, do(newTestHandler(mock).DeleteReport, http.MethodDelete,
		"/api/sales/1/report", "1", ""),
		http.StatusNotFound, "report not found")
}

func TestDeleteReportError(t *testing.T) {
	mock := newMock(t)
	mock.ExpectExec(sqlDelReport).WithArgs(1).WillReturnError(errBoom)
	assertError(t, do(newTestHandler(mock).DeleteReport, http.MethodDelete,
		"/api/sales/1/report", "1", ""),
		http.StatusInternalServerError, "internal server error")
}

func TestReportBadID(t *testing.T) {
	// Every report endpoint rejects a non-numeric id before any query.
	mock := newMock(t)
	assertError(t, do(newTestHandler(mock).GetReport, http.MethodGet,
		"/api/sales/abc/report", "abc", ""),
		http.StatusBadRequest, "id must be a positive integer")
}
