package controllers

import (
	"io"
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

// SQL fragments matched by pgxmock (its default matcher uses regexp and
// collapses whitespace on both sides).
var (
	sqlSalesAgg    = regexp.QuoteMeta("(SELECT COUNT(*) FROM sales s")
	sqlSalesPage   = regexp.QuoteMeta("FROM sales s ORDER BY s.date DESC, s.id DESC LIMIT $1 OFFSET $2")
	sqlSalesPaged  = regexp.QuoteMeta("LIMIT $3 OFFSET $4")
	sqlExportSales = regexp.QuoteMeta("FROM sales s ORDER BY s.date DESC, s.id DESC")
	sqlExportItems = regexp.QuoteMeta("JOIN products p ON p.id = si.product_id ORDER BY si.sale_id, si.id")
	sqlSaleExists  = regexp.QuoteMeta("SELECT EXISTS(SELECT 1 FROM sales WHERE id = $1)")
	sqlSaleItems   = regexp.QuoteMeta("FROM sales_items si JOIN products p ON p.id = si.product_id WHERE si.sale_id = $1")
	sqlCheckProds  = regexp.QuoteMeta("SELECT id FROM products WHERE id = ANY($1::int[])")
	sqlLockProds   = regexp.QuoteMeta("FROM products WHERE id = ANY($1::int[]) ORDER BY id FOR UPDATE")
	sqlInsertSale  = regexp.QuoteMeta("INSERT INTO sales (total) VALUES ($1)")
	sqlInsertItem  = regexp.QuoteMeta("INSERT INTO sales_items (sale_id, product_id, quantity, price_at_sale)")
	sqlUpdateStock = regexp.QuoteMeta("UPDATE products SET stock = stock - $2 WHERE id = $1 AND stock >= $2")
	sqlGetReport   = regexp.QuoteMeta("FROM sale_reports WHERE sale_id = $1")
	sqlInsertRept  = regexp.QuoteMeta("INSERT INTO sale_reports (sale_id, reason) VALUES ($1, $2)")
	sqlDelReport   = regexp.QuoteMeta("DELETE FROM sale_reports WHERE sale_id = $1")
	sqlDelSale     = regexp.QuoteMeta("DELETE FROM sales WHERE id = $1")

	errDupReport = &pgconn.PgError{Code: "23505", ConstraintName: "sale_reports_sale_id_key"}
	saleOne      = models.Sale{ID: 1, Date: "2026-01-01T10:00:00", Total: 3.5}
	saleTwo      = models.Sale{ID: 2, Date: "2026-01-02T09:30:00", Total: 10}
	itemOne      = models.SaleItem{
		ID: 1, SaleID: 1, ProductID: 1, Quantity: 2,
		PriceAtSale: 1.75, Name: "Keyboard", Code: "1001",
	}
	oneItemBody = `{"total":999,"items":[{"product_id":1,"quantity":2,"price":1.5}]}`
)

// doPath runs handler h with an arbitrary path, {id} path value and body.
func doPath(h http.HandlerFunc, method, path, id, body string) *httptest.ResponseRecorder {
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

// saleRows builds a result set with one row per sale.
func saleRows(sales ...models.Sale) *pgxmock.Rows {
	rows := pgxmock.NewRows([]string{"id", "date", "total"})
	for _, s := range sales {
		rows.AddRow(s.ID, s.Date, s.Total)
	}
	return rows
}

// itemRows builds a result set with one row per sale item.
func itemRows(items ...models.SaleItem) *pgxmock.Rows {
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

// ---- ListSales -----------------------------------------------------------

func TestListSales(t *testing.T) {
	mock := newMock(t)
	mock.ExpectQuery(sqlSalesAgg).WillReturnRows(
		pgxmock.NewRows([]string{"count", "total", "reported"}).
			AddRow(int64(2), float64(13.5), []int64{5}))
	mock.ExpectQuery(sqlSalesPage).WithArgs(10, 0).WillReturnRows(saleRows(saleOne, saleTwo))

	var got models.SalesListResponse
	assertJSON(t, doPath(ListSales, http.MethodGet, "/api/sales", "", ""),
		http.StatusOK, &got)
	if got.Count != 2 || got.Total != 13.5 {
		t.Fatalf("count/total = %d/%v", got.Count, got.Total)
	}
	if !reflect.DeepEqual(got.ReportedIDs, []int{5}) {
		t.Fatalf("reportedIds = %v", got.ReportedIDs)
	}
	if len(got.Items) != 2 || got.Items[0] != saleOne || got.Items[1] != saleTwo {
		t.Fatalf("items = %+v", got.Items)
	}
}

func TestListSalesEmptyIsArray(t *testing.T) {
	mock := newMock(t)
	mock.ExpectQuery(sqlSalesAgg).WillReturnRows(
		pgxmock.NewRows([]string{"count", "total", "reported"}).
			AddRow(int64(0), float64(0), []int64{}))
	mock.ExpectQuery(sqlSalesPage).WithArgs(10, 0).WillReturnRows(saleRows())

	rec := doPath(ListSales, http.MethodGet, "/api/sales", "", "")
	if !strings.Contains(rec.Body.String(), `"items":[]`) {
		t.Fatalf("body = %q, want items []", rec.Body)
	}
}

func TestListSalesFiltered(t *testing.T) {
	// The date filter reaches both the aggregates and the page query.
	mock := newMock(t)
	mock.ExpectQuery(sqlSalesAgg).WithArgs("2026-01-01", "2026-01-31").
		WillReturnRows(pgxmock.NewRows([]string{"count", "total", "reported"}).
			AddRow(int64(1), float64(3.5), []int64{}))
	mock.ExpectQuery(sqlSalesPaged).WithArgs("2026-01-01", "2026-01-31", 10, 0).
		WillReturnRows(saleRows(saleOne))

	var got models.SalesListResponse
	assertJSON(t, doPath(ListSales, http.MethodGet,
		"/api/sales?from=2026-01-01&to=2026-01-31", "", ""), http.StatusOK, &got)
	if got.Count != 1 || len(got.Items) != 1 {
		t.Fatalf("got %+v", got)
	}
}

func TestListSalesInvalidParams(t *testing.T) {
	cases := map[string]string{
		"?from=x&to=2026-01-31": "must be a date in YYYY-MM-DD",
		"?limit=0":              "limit must be an integer between 1 and 100",
		"?offset=-1":            "offset must be a non-negative integer",
	}
	for query, msg := range cases {
		t.Run(query, func(t *testing.T) {
			newMock(t) // rejected before the database
			assertError(t, doPath(ListSales, http.MethodGet, "/api/sales"+query, "", ""),
				http.StatusBadRequest, msg)
		})
	}
}

func TestListSalesErrors(t *testing.T) {
	cases := map[string]func(m pgxmock.PgxPoolIface){
		"aggregate": func(m pgxmock.PgxPoolIface) {
			m.ExpectQuery(sqlSalesAgg).WillReturnError(errBoom)
		},
		"page query": func(m pgxmock.PgxPoolIface) {
			m.ExpectQuery(sqlSalesAgg).WillReturnRows(
				pgxmock.NewRows([]string{"count", "total", "reported"}).
					AddRow(int64(0), float64(0), []int64{}))
			m.ExpectQuery(sqlSalesPage).WithArgs(10, 0).WillReturnError(errBoom)
		},
		"scan": func(m pgxmock.PgxPoolIface) {
			m.ExpectQuery(sqlSalesAgg).WillReturnRows(
				pgxmock.NewRows([]string{"count", "total", "reported"}).
					AddRow(int64(0), float64(0), []int64{}))
			// a text id cannot be scanned into an int
			m.ExpectQuery(sqlSalesPage).WithArgs(10, 0).
				WillReturnRows(pgxmock.NewRows([]string{"id", "date", "total"}).
					AddRow("x", "2026-01-01T00:00:00", 1.0))
		},
		"iterate": func(m pgxmock.PgxPoolIface) {
			m.ExpectQuery(sqlSalesAgg).WillReturnRows(
				pgxmock.NewRows([]string{"count", "total", "reported"}).
					AddRow(int64(0), float64(0), []int64{}))
			m.ExpectQuery(sqlSalesPage).WithArgs(10, 0).
				WillReturnRows(saleRows(saleOne).CloseError(errBoom))
		},
	}
	for name, expect := range cases {
		t.Run(name, func(t *testing.T) {
			expect(newMock(t))
			assertError(t, doPath(ListSales, http.MethodGet, "/api/sales", "", ""),
				http.StatusInternalServerError, "internal server error")
		})
	}
}

// ---- GetSaleItems --------------------------------------------------------

func TestGetSaleItems(t *testing.T) {
	mock := newMock(t)
	mock.ExpectQuery(sqlSaleExists).WithArgs(1).WillReturnRows(existsRows(true))
	mock.ExpectQuery(sqlSaleItems).WithArgs(1).WillReturnRows(itemRows(itemOne))

	var got []models.SaleItem
	assertJSON(t, doPath(GetSaleItems, http.MethodGet, "/api/sales/1/items", "1", ""),
		http.StatusOK, &got)
	if len(got) != 1 || got[0] != itemOne {
		t.Fatalf("got %+v", got)
	}
}

func TestGetSaleItemsEmptyIsArray(t *testing.T) {
	mock := newMock(t)
	mock.ExpectQuery(sqlSaleExists).WithArgs(1).WillReturnRows(existsRows(true))
	mock.ExpectQuery(sqlSaleItems).WithArgs(1).WillReturnRows(itemRows())

	rec := doPath(GetSaleItems, http.MethodGet, "/api/sales/1/items", "1", "")
	if strings.TrimSpace(rec.Body.String()) != "[]" {
		t.Fatalf("body = %q, want []", rec.Body)
	}
}

func TestGetSaleItemsErrors(t *testing.T) {
	cases := []struct {
		name   string
		id     string
		setup  func(m pgxmock.PgxPoolIface)
		status int
		msg    string
	}{
		{"bad id", "abc", nil, http.StatusBadRequest, "id must be a positive integer"},
		{"exists fails", "1", func(m pgxmock.PgxPoolIface) {
			m.ExpectQuery(sqlSaleExists).WithArgs(1).WillReturnError(errBoom)
		}, http.StatusInternalServerError, "internal server error"},
		{"sale missing", "1", func(m pgxmock.PgxPoolIface) {
			m.ExpectQuery(sqlSaleExists).WithArgs(1).WillReturnRows(existsRows(false))
		}, http.StatusNotFound, "sale not found"},
		{"query fails", "1", func(m pgxmock.PgxPoolIface) {
			m.ExpectQuery(sqlSaleExists).WithArgs(1).WillReturnRows(existsRows(true))
			m.ExpectQuery(sqlSaleItems).WithArgs(1).WillReturnError(errBoom)
		}, http.StatusInternalServerError, "internal server error"},
		{"scan fails", "1", func(m pgxmock.PgxPoolIface) {
			m.ExpectQuery(sqlSaleExists).WithArgs(1).WillReturnRows(existsRows(true))
			m.ExpectQuery(sqlSaleItems).WithArgs(1).
				WillReturnRows(pgxmock.NewRows([]string{
					"id", "sale_id", "product_id", "quantity", "price_at_sale", "name", "code",
				}).AddRow("x", 1, 1, 1, 1.0, "a", "1"))
		}, http.StatusInternalServerError, "internal server error"},
		{"iterate fails", "1", func(m pgxmock.PgxPoolIface) {
			m.ExpectQuery(sqlSaleExists).WithArgs(1).WillReturnRows(existsRows(true))
			m.ExpectQuery(sqlSaleItems).WithArgs(1).
				WillReturnRows(itemRows(itemOne).CloseError(errBoom))
		}, http.StatusInternalServerError, "internal server error"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			mock := newMock(t)
			if tc.setup != nil {
				tc.setup(mock)
			}
			assertError(t, doPath(GetSaleItems, http.MethodGet, "/api/sales/1/items", tc.id, ""),
				tc.status, tc.msg)
		})
	}
}

// ---- CreateSale ----------------------------------------------------------

// queueCreatePreamble queues: product exists check → BEGIN → stock lock.
func queueCreatePreamble(m pgxmock.PgxPoolIface, ids ...int32) {
	prods := pgxmock.NewRows([]string{"id"})
	locks := pgxmock.NewRows([]string{"id", "name", "stock"})
	for i, id := range ids {
		prods.AddRow(int(id))
		locks.AddRow(int(id), "Product", 10+i)
	}
	m.ExpectQuery(sqlCheckProds).WithArgs(ids).WillReturnRows(prods)
	m.ExpectBegin()
	m.ExpectQuery(sqlLockProds).WithArgs(ids).WillReturnRows(locks)
}

func TestCreateSaleSuccess(t *testing.T) {
	mock := newMock(t)
	queueCreatePreamble(mock, 1)
	// Header, line and stock update; the client total (999) is advisory only.
	mock.ExpectQuery(sqlInsertSale).WithArgs(3.0).
		WillReturnRows(pgxmock.NewRows([]string{"id", "date", "total"}).
			AddRow(1, "2026-01-01T10:00:00", 3.0))
	mock.ExpectExec(sqlInsertItem).WithArgs(1, 1, 2, 1.5).
		WillReturnResult(pgxmock.NewResult("INSERT", 1))
	mock.ExpectExec(sqlUpdateStock).WithArgs(1, 2).
		WillReturnResult(pgxmock.NewResult("UPDATE", 1))
	mock.ExpectCommit()

	rec := doPath(CreateSale, http.MethodPost, "/api/sales", "", oneItemBody)
	var got models.Sale
	assertJSON(t, rec, http.StatusCreated, &got)
	if got.ID != 1 || got.Total != 3.0 {
		t.Fatalf("got %+v, want the recomputed total 3", got)
	}
	if rec.Header().Get("Location") != "/api/sales/1" {
		t.Fatalf("location = %q", rec.Header().Get("Location"))
	}
}

func TestCreateSaleInvalidBody(t *testing.T) {
	cases := map[string]string{
		`{`:            "invalid JSON body",
		`{"items":[]}`: "items must not be empty",
		`{"items":[{"product_id":0,"quantity":1,"price":1}]}`:                                         "items[0].product_id must be a positive integer",
		`{"items":[{"product_id":1,"quantity":-1,"price":1}]}`:                                        "items[0].quantity must be >= 0",
		`{"items":[{"product_id":1,"quantity":1,"price":-1}]}`:                                        "items[0].price must be >= 0",
		`{"items":[{"product_id":1,"quantity":1,"price":1},{"product_id":1,"quantity":2,"price":1}]}`: "items must not repeat the same product",
	}
	for body, msg := range cases {
		t.Run(msg, func(t *testing.T) {
			newMock(t) // the database must not be queried
			assertError(t, doPath(CreateSale, http.MethodPost, "/api/sales", "", body),
				http.StatusBadRequest, msg)
		})
	}
}

func TestCreateSaleCheckProductsErrors(t *testing.T) {
	cases := map[string]func(m pgxmock.PgxPoolIface){
		"query": func(m pgxmock.PgxPoolIface) {
			m.ExpectQuery(sqlCheckProds).WithArgs([]int32{1}).WillReturnError(errBoom)
		},
		"scan": func(m pgxmock.PgxPoolIface) {
			m.ExpectQuery(sqlCheckProds).WithArgs([]int32{1}).
				WillReturnRows(pgxmock.NewRows([]string{"id"}).AddRow("x"))
		},
		"iterate": func(m pgxmock.PgxPoolIface) {
			m.ExpectQuery(sqlCheckProds).WithArgs([]int32{1}).
				WillReturnRows(pgxmock.NewRows([]string{"id"}).AddRow(1).CloseError(errBoom))
		},
	}
	for name, expect := range cases {
		t.Run(name, func(t *testing.T) {
			expect(newMock(t))
			assertError(t, doPath(CreateSale, http.MethodPost, "/api/sales", "", oneItemBody),
				http.StatusInternalServerError, "internal server error")
		})
	}
}

func TestCreateSaleMissingProduct(t *testing.T) {
	// The item asks for product 2 but only product 1 exists.
	newMock(t).ExpectQuery(sqlCheckProds).WithArgs([]int32{2}).
		WillReturnRows(pgxmock.NewRows([]string{"id"}).AddRow(1))

	assertError(t, doPath(CreateSale, http.MethodPost, "/api/sales", "",
		`{"items":[{"product_id":2,"quantity":1,"price":1}]}`),
		http.StatusBadRequest, "product 2 does not exist")
}

func TestCreateSaleBeginFails(t *testing.T) {
	mock := newMock(t)
	mock.ExpectQuery(sqlCheckProds).WithArgs([]int32{1}).
		WillReturnRows(pgxmock.NewRows([]string{"id"}).AddRow(1))
	mock.ExpectBegin().WillReturnError(errBoom)

	assertError(t, doPath(CreateSale, http.MethodPost, "/api/sales", "", oneItemBody),
		http.StatusInternalServerError, "internal server error")
}

func TestCreateSaleLockErrors(t *testing.T) {
	cases := map[string]func(m pgxmock.PgxPoolIface){
		"query": func(m pgxmock.PgxPoolIface) {
			m.ExpectQuery(sqlCheckProds).WithArgs([]int32{1}).
				WillReturnRows(pgxmock.NewRows([]string{"id"}).AddRow(1))
			m.ExpectBegin()
			m.ExpectQuery(sqlLockProds).WithArgs([]int32{1}).WillReturnError(errBoom)
		},
		"scan": func(m pgxmock.PgxPoolIface) {
			m.ExpectQuery(sqlCheckProds).WithArgs([]int32{1}).
				WillReturnRows(pgxmock.NewRows([]string{"id"}).AddRow(1))
			m.ExpectBegin()
			m.ExpectQuery(sqlLockProds).WithArgs([]int32{1}).
				WillReturnRows(pgxmock.NewRows([]string{"id", "name", "stock"}).AddRow("x", "a", 1))
		},
		"iterate": func(m pgxmock.PgxPoolIface) {
			m.ExpectQuery(sqlCheckProds).WithArgs([]int32{1}).
				WillReturnRows(pgxmock.NewRows([]string{"id"}).AddRow(1))
			m.ExpectBegin()
			m.ExpectQuery(sqlLockProds).WithArgs([]int32{1}).
				WillReturnRows(pgxmock.NewRows([]string{"id", "name", "stock"}).
					AddRow(1, "Keyboard", 5).CloseError(errBoom))
		},
	}
	for name, expect := range cases {
		t.Run(name, func(t *testing.T) {
			expect(newMock(t))
			assertError(t, doPath(CreateSale, http.MethodPost, "/api/sales", "", oneItemBody),
				http.StatusInternalServerError, "internal server error")
		})
	}
}

func TestCreateSaleInsufficientStock(t *testing.T) {
	// Both lines are over stock: every offending line is reported at once.
	mock := newMock(t)
	prods := pgxmock.NewRows([]string{"id"})
	prods.AddRow(1).AddRow(2)
	locks := pgxmock.NewRows([]string{"id", "name", "stock"})
	locks.AddRow(1, "Keyboard", 3).AddRow(2, "Mouse", 1)
	mock.ExpectQuery(sqlCheckProds).WithArgs([]int32{1, 2}).WillReturnRows(prods)
	mock.ExpectBegin()
	mock.ExpectQuery(sqlLockProds).WithArgs([]int32{1, 2}).WillReturnRows(locks)

	body := `{"items":[` +
		`{"product_id":1,"quantity":5,"price":1.5},` +
		`{"product_id":2,"quantity":9,"price":2}]}`
	assertError(t, doPath(CreateSale, http.MethodPost, "/api/sales", "", body),
		http.StatusConflict,
		"insufficient stock for product 'Keyboard': requested 5, available 3; "+
			"insufficient stock for product 'Mouse': requested 9, available 1")
}

func TestCreateSaleWriteErrors(t *testing.T) {
	cases := []struct {
		name   string
		setup  func(m pgxmock.PgxPoolIface)
		status int
		msg    string
	}{
		{"insert sale", func(m pgxmock.PgxPoolIface) {
			queueCreatePreamble(m, 1)
			m.ExpectQuery(sqlInsertSale).WithArgs(3.0).WillReturnError(errBoom)
		}, http.StatusInternalServerError, "internal server error"},
		{"insert item", func(m pgxmock.PgxPoolIface) {
			queueCreatePreamble(m, 1)
			m.ExpectQuery(sqlInsertSale).WithArgs(3.0).
				WillReturnRows(pgxmock.NewRows([]string{"id", "date", "total"}).
					AddRow(1, "2026-01-01T10:00:00", 3.0))
			m.ExpectExec(sqlInsertItem).WithArgs(1, 1, 2, 1.5).WillReturnError(errBoom)
		}, http.StatusInternalServerError, "internal server error"},
		{"update stock", func(m pgxmock.PgxPoolIface) {
			queueCreatePreamble(m, 1)
			m.ExpectQuery(sqlInsertSale).WithArgs(3.0).
				WillReturnRows(pgxmock.NewRows([]string{"id", "date", "total"}).
					AddRow(1, "2026-01-01T10:00:00", 3.0))
			m.ExpectExec(sqlInsertItem).WithArgs(1, 1, 2, 1.5).
				WillReturnResult(pgxmock.NewResult("INSERT", 1))
			m.ExpectExec(sqlUpdateStock).WithArgs(1, 2).WillReturnError(errBoom)
		}, http.StatusInternalServerError, "internal server error"},
		{"update stock lost the race", func(m pgxmock.PgxPoolIface) {
			queueCreatePreamble(m, 1)
			m.ExpectQuery(sqlInsertSale).WithArgs(3.0).
				WillReturnRows(pgxmock.NewRows([]string{"id", "date", "total"}).
					AddRow(1, "2026-01-01T10:00:00", 3.0))
			m.ExpectExec(sqlInsertItem).WithArgs(1, 1, 2, 1.5).
				WillReturnResult(pgxmock.NewResult("INSERT", 1))
			// 0 rows: the guarded UPDATE found no stock left
			m.ExpectExec(sqlUpdateStock).WithArgs(1, 2).
				WillReturnResult(pgxmock.NewResult("UPDATE", 0))
		}, http.StatusConflict, "insufficient stock for product 'Product'"},
		{"commit", func(m pgxmock.PgxPoolIface) {
			queueCreatePreamble(m, 1)
			m.ExpectQuery(sqlInsertSale).WithArgs(3.0).
				WillReturnRows(pgxmock.NewRows([]string{"id", "date", "total"}).
					AddRow(1, "2026-01-01T10:00:00", 3.0))
			m.ExpectExec(sqlInsertItem).WithArgs(1, 1, 2, 1.5).
				WillReturnResult(pgxmock.NewResult("INSERT", 1))
			m.ExpectExec(sqlUpdateStock).WithArgs(1, 2).
				WillReturnResult(pgxmock.NewResult("UPDATE", 1))
			m.ExpectCommit().WillReturnError(errBoom)
		}, http.StatusInternalServerError, "internal server error"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tc.setup(newMock(t))
			assertError(t, doPath(CreateSale, http.MethodPost, "/api/sales", "", oneItemBody),
				tc.status, tc.msg)
		})
	}
}

// ---- ExportSales ---------------------------------------------------------

func TestExportSales(t *testing.T) {
	mock := newMock(t)
	mock.ExpectQuery(sqlExportSales).WillReturnRows(saleRows(saleOne, saleTwo))
	mock.ExpectQuery(sqlExportItems).WillReturnRows(itemRows(itemOne))

	var got models.SalesExport
	assertJSON(t, doPath(ExportSales, http.MethodGet, "/api/sales/export", "", ""),
		http.StatusOK, &got)
	if len(got.Sales) != 2 || len(got.Items) != 1 || got.Items[0] != itemOne {
		t.Fatalf("got %+v", got)
	}
}

func TestExportSalesBadFilter(t *testing.T) {
	newMock(t) // rejected before the database
	assertError(t, doPath(ExportSales, http.MethodGet, "/api/sales/export?from=x&to=y", "", ""),
		http.StatusBadRequest, "must be a date in YYYY-MM-DD")
}

func TestExportSalesErrors(t *testing.T) {
	salesOK := func(m pgxmock.PgxPoolIface) {
		m.ExpectQuery(sqlExportSales).WillReturnRows(saleRows(saleOne))
	}
	cases := map[string]func(m pgxmock.PgxPoolIface){
		"sales query": func(m pgxmock.PgxPoolIface) {
			m.ExpectQuery(sqlExportSales).WillReturnError(errBoom)
		},
		"sales scan": func(m pgxmock.PgxPoolIface) {
			m.ExpectQuery(sqlExportSales).
				WillReturnRows(pgxmock.NewRows([]string{"id", "date", "total"}).
					AddRow("x", "2026-01-01T00:00:00", 1.0))
		},
		"sales iterate": func(m pgxmock.PgxPoolIface) {
			m.ExpectQuery(sqlExportSales).WillReturnRows(saleRows(saleOne).CloseError(errBoom))
		},
		"items query": func(m pgxmock.PgxPoolIface) {
			salesOK(m)
			m.ExpectQuery(sqlExportItems).WillReturnError(errBoom)
		},
		"items scan": func(m pgxmock.PgxPoolIface) {
			salesOK(m)
			m.ExpectQuery(sqlExportItems).WillReturnRows(pgxmock.NewRows([]string{
				"id", "sale_id", "product_id", "quantity", "price_at_sale", "name", "code",
			}).AddRow("x", 1, 1, 1, 1.0, "a", "1"))
		},
		"items iterate": func(m pgxmock.PgxPoolIface) {
			salesOK(m)
			m.ExpectQuery(sqlExportItems).WillReturnRows(itemRows(itemOne).CloseError(errBoom))
		},
	}
	for name, expect := range cases {
		t.Run(name, func(t *testing.T) {
			expect(newMock(t))
			assertError(t, doPath(ExportSales, http.MethodGet, "/api/sales/export", "", ""),
				http.StatusInternalServerError, "internal server error")
		})
	}
}

// ---- CreateSaleReport ----------------------------------------------------

func TestCreateSaleReport(t *testing.T) {
	mock := newMock(t)
	mock.ExpectQuery(sqlSaleExists).WithArgs(1).WillReturnRows(existsRows(true))
	// The reason is stored trimmed.
	mock.ExpectQuery(sqlInsertRept).WithArgs(1, "wrong price").
		WillReturnRows(pgxmock.NewRows([]string{"id", "sale_id", "reason", "reported_at"}).
			AddRow(7, 1, "wrong price", "2026-01-03T12:00:00"))

	rec := doPath(CreateSaleReport, http.MethodPost, "/api/sales/1/report", "1",
		`{"reason":"  wrong price  "}`)
	var got models.SaleReport
	assertJSON(t, rec, http.StatusCreated, &got)
	if got.ID != 7 || got.SaleID != 1 || got.Reason != "wrong price" {
		t.Fatalf("got %+v", got)
	}
}

func TestCreateSaleReportInvalid(t *testing.T) {
	cases := []struct {
		name   string
		id     string
		body   string
		setup  func(m pgxmock.PgxPoolIface)
		status int
		msg    string
	}{
		{"bad id", "abc", `{"reason":"x"}`, nil,
			http.StatusBadRequest, "id must be a positive integer"},
		{"bad json", "1", `{`, nil,
			http.StatusBadRequest, "invalid JSON body"},
		{"empty reason", "1", `{"reason":"  "}`, nil,
			http.StatusBadRequest, "reason is required"},
		{"exists fails", "1", `{"reason":"x"}`, func(m pgxmock.PgxPoolIface) {
			m.ExpectQuery(sqlSaleExists).WithArgs(1).WillReturnError(errBoom)
		}, http.StatusInternalServerError, "internal server error"},
		{"sale missing", "1", `{"reason":"x"}`, func(m pgxmock.PgxPoolIface) {
			m.ExpectQuery(sqlSaleExists).WithArgs(1).WillReturnRows(existsRows(false))
		}, http.StatusNotFound, "sale not found"},
		{"insert fails", "1", `{"reason":"x"}`, func(m pgxmock.PgxPoolIface) {
			m.ExpectQuery(sqlSaleExists).WithArgs(1).WillReturnRows(existsRows(true))
			m.ExpectQuery(sqlInsertRept).WithArgs(1, "x").WillReturnError(errBoom)
		}, http.StatusInternalServerError, "internal server error"},
		{"other constraint", "1", `{"reason":"x"}`, func(m pgxmock.PgxPoolIface) {
			m.ExpectQuery(sqlSaleExists).WithArgs(1).WillReturnRows(existsRows(true))
			m.ExpectQuery(sqlInsertRept).WithArgs(1, "x").
				WillReturnError(&pgconn.PgError{Code: "23505", ConstraintName: "other_key"})
		}, http.StatusInternalServerError, "internal server error"},
		{"already reported", "1", `{"reason":"x"}`, func(m pgxmock.PgxPoolIface) {
			m.ExpectQuery(sqlSaleExists).WithArgs(1).WillReturnRows(existsRows(true))
			m.ExpectQuery(sqlInsertRept).WithArgs(1, "x").WillReturnError(errDupReport)
		}, http.StatusConflict, "sale already reported"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			mock := newMock(t)
			if tc.setup != nil {
				tc.setup(mock)
			}
			assertError(t, doPath(CreateSaleReport, http.MethodPost, "/api/sales/1/report",
				tc.id, tc.body), tc.status, tc.msg)
		})
	}
}

// ---- GetSaleReport -------------------------------------------------------

func TestGetSaleReport(t *testing.T) {
	mock := newMock(t)
	mock.ExpectQuery(sqlGetReport).WithArgs(1).
		WillReturnRows(pgxmock.NewRows([]string{"id", "sale_id", "reason", "reported_at"}).
			AddRow(7, 1, "wrong price", "2026-01-03T12:00:00"))

	var got models.SaleReport
	assertJSON(t, doPath(GetSaleReport, http.MethodGet, "/api/sales/1/report", "1", ""),
		http.StatusOK, &got)
	if got.ID != 7 || got.Reason != "wrong price" {
		t.Fatalf("got %+v", got)
	}
}

func TestGetSaleReportErrors(t *testing.T) {
	cases := []struct {
		name   string
		id     string
		err    error
		status int
		msg    string
	}{
		{"bad id", "abc", nil, http.StatusBadRequest, "id must be a positive integer"},
		{"not reported", "1", pgx.ErrNoRows, http.StatusNotFound, "report not found"},
		{"db error", "1", errBoom, http.StatusInternalServerError, "internal server error"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			mock := newMock(t)
			if tc.err != nil {
				mock.ExpectQuery(sqlGetReport).WithArgs(1).WillReturnError(tc.err)
			}
			assertError(t, doPath(GetSaleReport, http.MethodGet, "/api/sales/1/report",
				tc.id, ""), tc.status, tc.msg)
		})
	}
}

// ---- CancelSaleReport ----------------------------------------------------

func TestCancelSaleReport(t *testing.T) {
	mock := newMock(t)
	mock.ExpectExec(sqlDelReport).WithArgs(1).WillReturnResult(pgxmock.NewResult("DELETE", 1))

	rec := doPath(CancelSaleReport, http.MethodDelete, "/api/sales/1/report", "1", "")
	if rec.Code != http.StatusNoContent || rec.Body.Len() != 0 {
		t.Fatalf("status = %d body = %q", rec.Code, rec.Body)
	}
}

func TestCancelSaleReportErrors(t *testing.T) {
	cases := []struct {
		name   string
		id     string
		setup  func(m pgxmock.PgxPoolIface)
		status int
		msg    string
	}{
		{"bad id", "abc", nil, http.StatusBadRequest, "id must be a positive integer"},
		{"db error", "1", func(m pgxmock.PgxPoolIface) {
			m.ExpectExec(sqlDelReport).WithArgs(1).WillReturnError(errBoom)
		}, http.StatusInternalServerError, "internal server error"},
		{"no report", "1", func(m pgxmock.PgxPoolIface) {
			m.ExpectExec(sqlDelReport).WithArgs(1).WillReturnResult(pgxmock.NewResult("DELETE", 0))
		}, http.StatusNotFound, "report not found"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			mock := newMock(t)
			if tc.setup != nil {
				tc.setup(mock)
			}
			assertError(t, doPath(CancelSaleReport, http.MethodDelete, "/api/sales/1/report",
				tc.id, ""), tc.status, tc.msg)
		})
	}
}

// ---- DeleteSale ----------------------------------------------------------

func TestDeleteSale(t *testing.T) {
	mock := newMock(t)
	mock.ExpectExec(sqlDelSale).WithArgs(1).WillReturnResult(pgxmock.NewResult("DELETE", 1))

	rec := doPath(DeleteSale, http.MethodDelete, "/api/sales/1", "1", "")
	if rec.Code != http.StatusNoContent || rec.Body.Len() != 0 {
		t.Fatalf("status = %d body = %q", rec.Code, rec.Body)
	}
}

func TestDeleteSaleErrors(t *testing.T) {
	cases := []struct {
		name   string
		id     string
		setup  func(m pgxmock.PgxPoolIface)
		status int
		msg    string
	}{
		{"bad id", "abc", nil, http.StatusBadRequest, "id must be a positive integer"},
		{"db error", "1", func(m pgxmock.PgxPoolIface) {
			m.ExpectExec(sqlDelSale).WithArgs(1).WillReturnError(errBoom)
		}, http.StatusInternalServerError, "internal server error"},
		{"sale missing", "1", func(m pgxmock.PgxPoolIface) {
			m.ExpectExec(sqlDelSale).WithArgs(1).WillReturnResult(pgxmock.NewResult("DELETE", 0))
		}, http.StatusNotFound, "sale not found"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			mock := newMock(t)
			if tc.setup != nil {
				tc.setup(mock)
			}
			assertError(t, doPath(DeleteSale, http.MethodDelete, "/api/sales/1",
				tc.id, ""), tc.status, tc.msg)
		})
	}
}
