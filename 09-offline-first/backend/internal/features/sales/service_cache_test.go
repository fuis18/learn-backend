package sales

import (
	"net/http"
	"testing"
	"time"

	"github.com/pashagolub/pgxmock/v6"

	"offline-first/internal/platform/cache"
)

// A sale moves ingredient stock inside its transaction, and products.stock
// is derived from that stock: the globally registered product cache must
// be dropped together with the ingredient one, or the product listing
// keeps the pre-sale stock until its TTL expires.
func TestCreateInvalidatesProductCache(t *testing.T) {
	// Only the registration name matters here, hence the placeholder value
	// type.
	productCache := cache.New[[]int]("product", time.Minute)
	productCache.Set("k", []int{1})

	mock := newMock(t)
	queueCreatePreamble(mock, 1)
	queueSaleHeader(mock, 7, 3)
	mock.ExpectExec(sqlInsertItem).WithArgs(7, 1, 2, 1.5).
		WillReturnResult(pgxmock.NewResult("INSERT", 1))
	queueReserve(mock, 1, 2, 5, 6, 10)
	mock.ExpectCommit()

	rec := do(newTestHandler(mock).Create, http.MethodPost, "/api/sales", "", oneItemBody)
	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, want 201 (body %s)", rec.Code, rec.Body)
	}
	if _, ok := productCache.Get("k"); ok {
		t.Fatal("product cache survived a sale: products.stock derives from the ingredient stock the sale moved")
	}
}

// The mirror of Create: a deleted sale gives its stock back, so the same
// derived products.stock goes stale and the cache must go with it.
func TestDeleteInvalidatesProductCache(t *testing.T) {
	productCache := cache.New[[]int]("product", time.Minute)
	productCache.Set("k", []int{1})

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
	if _, ok := productCache.Get("k"); ok {
		t.Fatal("product cache survived a deleted sale: the stock it returned moves products.stock")
	}
}
