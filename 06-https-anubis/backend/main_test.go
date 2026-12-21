package main

import (
	"bytes"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/pashagolub/pgxmock/v6"

	"https-anubis/db"
	"https-anubis/logger"
)

var errBoom = errors.New("boom")

var (
	sqlCreateMigrations = regexp.QuoteMeta("CREATE TABLE IF NOT EXISTS schema_migrations")
	sqlSelectVersions   = regexp.QuoteMeta("SELECT version FROM schema_migrations")
	sqlSalesAgg         = regexp.QuoteMeta("(SELECT COUNT(*) FROM sales s) AS count")
	sqlSalesPage        = regexp.QuoteMeta("ORDER BY s.date DESC, s.id DESC LIMIT $1 OFFSET $2")
	sqlExportSales      = regexp.QuoteMeta("FROM sales s ORDER BY s.date DESC, s.id DESC")
	sqlExportItems      = regexp.QuoteMeta("JOIN products p ON p.id = si.product_id ORDER BY si.sale_id, si.id")
	sqlSaleExists       = regexp.QuoteMeta("SELECT EXISTS(SELECT 1 FROM sales WHERE id = $1)")
	sqlGetReport        = regexp.QuoteMeta("FROM sale_reports WHERE sale_id = $1")
	sqlDeleteReport     = regexp.QuoteMeta("DELETE FROM sale_reports WHERE sale_id = $1")
	sqlDeleteSale       = regexp.QuoteMeta("DELETE FROM sales WHERE id = $1")
)

func TestMain(m *testing.M) {
	logger.Output = io.Discard // main() calls logger.Setup
	slog.SetDefault(slog.New(slog.NewTextHandler(io.Discard, nil)))
	os.Exit(m.Run())
}

// newMock installs a pgxmock pool as db.Pool (so db.Connect is a no-op).
// When the test ends it checks every expectation and resets the pool.
func newMock(t *testing.T) pgxmock.PgxPoolIface {
	t.Helper()
	mock, err := pgxmock.NewPool()
	if err != nil {
		t.Fatalf("pgxmock.NewPool: %v", err)
	}
	db.Pool = mock
	t.Cleanup(func() {
		db.Pool = nil
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Error(err)
		}
	})
	return mock
}

// expectUpToDate queues the queries of a Migrate with nothing pending.
func expectUpToDate(mock pgxmock.PgxPoolIface) {
	mock.ExpectExec(sqlCreateMigrations).WillReturnResult(pgxmock.NewResult("CREATE TABLE", 0))
	mock.ExpectQuery(sqlSelectVersions).WillReturnRows(
		mock.NewRows([]string{"version"}).
			AddRow("001_create_products.sql").
			AddRow("002_create_sales.sql").
			AddRow("003_create_sale_reports.sql"))
}

// captureLogger returns a JSON logger writing to a buffer.
func captureLogger() (*slog.Logger, *bytes.Buffer) {
	var buf bytes.Buffer
	return slog.New(slog.NewJSONHandler(&buf, nil)), &buf
}

// stubListen replaces the listen hook for the duration of the test.
func stubListen(t *testing.T, fn func(*http.Server) error) {
	t.Helper()
	prev := listen
	listen = fn
	t.Cleanup(func() { listen = prev })
}

// stubExit captures exit calls instead of terminating the process.
func stubExit(t *testing.T) *int {
	t.Helper()
	code := -1
	prev := exit
	exit = func(c int) { code = c }
	t.Cleanup(func() { exit = prev })
	return &code
}

func TestNewServerRoutes(t *testing.T) {
	mock := newMock(t)
	srv := newServer(":0")
	if srv.Addr != ":0" || srv.ReadHeaderTimeout == 0 {
		t.Fatalf("unexpected server config: %+v", srv)
	}

	cols := []string{"id", "code", "name", "price", "stock"}
	saleCols := []string{"id", "date", "total"}
	itemCols := []string{"id", "sale_id", "product_id", "quantity", "price_at_sale", "name", "code"}
	cases := []struct {
		method, path string
		expect       func() // database calls the route makes, if any
		status       int
	}{
		{http.MethodGet, "/health", func() { mock.ExpectPing() }, http.StatusOK},
		{http.MethodGet, "/api/health", func() { mock.ExpectPing() }, http.StatusOK},
		{http.MethodGet, "/api/products", func() {
			mock.ExpectQuery("FROM products ORDER BY id").WillReturnRows(mock.NewRows(cols))
		}, http.StatusOK},
		{http.MethodGet, "/api/products/1", func() {
			mock.ExpectQuery("FROM products WHERE id").WithArgs(1).WillReturnRows(mock.NewRows(cols))
		}, http.StatusNotFound},
		// "{" is an invalid body, so write routes answer 400 without the DB
		{http.MethodPost, "/api/products", nil, http.StatusBadRequest},
		{http.MethodPatch, "/api/products/1", nil, http.StatusBadRequest},
		{http.MethodDelete, "/api/products/abc", nil, http.StatusBadRequest},
		{http.MethodPut, "/api/products/1", nil, http.StatusMethodNotAllowed},
		// Sales: aggregates + page, export in two queries, item/report lookups
		{http.MethodGet, "/api/sales", func() {
			mock.ExpectQuery(sqlSalesAgg).WillReturnRows(
				mock.NewRows([]string{"count", "total", "reported"}).
					AddRow(int64(0), float64(0), []int64{}))
			mock.ExpectQuery(sqlSalesPage).WithArgs(10, 0).WillReturnRows(mock.NewRows(saleCols))
		}, http.StatusOK},
		{http.MethodGet, "/api/sales?limit=0", nil, http.StatusBadRequest}, // rejected before the DB
		{http.MethodPost, "/api/sales", nil, http.StatusBadRequest},
		{http.MethodGet, "/api/sales/export", func() {
			mock.ExpectQuery(sqlExportSales).WillReturnRows(mock.NewRows(saleCols))
			mock.ExpectQuery(sqlExportItems).WillReturnRows(mock.NewRows(itemCols))
		}, http.StatusOK},
		{http.MethodGet, "/api/sales/1/items", func() {
			mock.ExpectQuery(sqlSaleExists).WithArgs(1).
				WillReturnRows(mock.NewRows([]string{"exists"}).AddRow(false))
		}, http.StatusNotFound},
		{http.MethodPost, "/api/sales/1/report", nil, http.StatusBadRequest}, // invalid body
		{http.MethodGet, "/api/sales/1/report", func() {
			mock.ExpectQuery(sqlGetReport).WithArgs(1).WillReturnError(pgx.ErrNoRows)
		}, http.StatusNotFound},
		{http.MethodDelete, "/api/sales/1/report", func() {
			mock.ExpectExec(sqlDeleteReport).WithArgs(1).
				WillReturnResult(pgxmock.NewResult("DELETE", 0))
		}, http.StatusNotFound},
		{http.MethodDelete, "/api/sales/1", func() {
			mock.ExpectExec(sqlDeleteSale).WithArgs(1).
				WillReturnResult(pgxmock.NewResult("DELETE", 0))
		}, http.StatusNotFound},
		{http.MethodPut, "/api/sales/1", nil, http.StatusMethodNotAllowed},
		{http.MethodGet, "/nope", nil, http.StatusNotFound},
	}
	for _, tc := range cases {
		t.Run(tc.method+" "+tc.path, func(t *testing.T) {
			if tc.expect != nil {
				tc.expect()
			}
			rec := httptest.NewRecorder()
			srv.Handler.ServeHTTP(rec, httptest.NewRequest(tc.method, tc.path, strings.NewReader("{")))
			if rec.Code != tc.status {
				t.Fatalf("status = %d, want %d", rec.Code, tc.status)
			}
			// RequestID is the outermost middleware: every response carries it.
			if rec.Header().Get("X-Request-ID") == "" {
				t.Fatal("missing X-Request-ID header")
			}
		})
	}
}

func TestRunConnectFails(t *testing.T) {
	db.Pool = nil
	t.Setenv("DB_SSLMODE", "bogus") // rejected before any network call
	l, buf := captureLogger()

	if err := run(l, ":0"); err == nil {
		t.Fatal("expected an error")
	}
	if !strings.Contains(buf.String(), `"msg":"database connection failed"`) {
		t.Fatalf("log = %q", buf.String())
	}
}

func TestRunMigrateFailsClosesPool(t *testing.T) {
	mock := newMock(t)
	mock.ExpectExec(sqlCreateMigrations).WillReturnError(errBoom)
	mock.ExpectClose() // the deferred db.Close must run
	l, buf := captureLogger()

	if err := run(l, ":0"); !errors.Is(err, errBoom) {
		t.Fatalf("err = %v", err)
	}
	if !strings.Contains(buf.String(), `"msg":"migration failed"`) {
		t.Fatalf("log = %q", buf.String())
	}
}

func TestRunListenFails(t *testing.T) {
	mock := newMock(t)
	expectUpToDate(mock)
	mock.ExpectClose()
	stubListen(t, func(*http.Server) error { return errBoom })
	l, buf := captureLogger()

	if err := run(l, ":0"); !errors.Is(err, errBoom) {
		t.Fatalf("err = %v", err)
	}
	if !strings.Contains(buf.String(), `"msg":"server failed to start"`) {
		t.Fatalf("log = %q", buf.String())
	}
}

func TestRunServes(t *testing.T) {
	mock := newMock(t)
	expectUpToDate(mock)
	mock.ExpectClose()
	var addr string
	stubListen(t, func(s *http.Server) error { addr = s.Addr; return nil })
	l, buf := captureLogger()

	if err := run(l, ":9999"); err != nil {
		t.Fatalf("run: %v", err)
	}
	if addr != ":9999" {
		t.Fatalf("listen got addr %q", addr)
	}
	for _, msg := range []string{"database connected and up to date", "server listening"} {
		if !strings.Contains(buf.String(), msg) {
			t.Fatalf("log %q is missing %q", buf.String(), msg)
		}
	}
}

func TestDefaultListenReturnsError(t *testing.T) {
	if err := listen(&http.Server{Addr: "invalid-address"}); err == nil {
		t.Fatal("expected error for an invalid address")
	}
}

func TestMainExitsOnError(t *testing.T) {
	code := stubExit(t)
	db.Pool = nil
	t.Setenv("DB_SSLMODE", "bogus")
	main()
	if *code != 1 {
		t.Fatalf("exit code = %d, want 1", *code)
	}
}

func TestMainSuccess(t *testing.T) {
	code := stubExit(t)
	mock := newMock(t)
	expectUpToDate(mock)
	mock.ExpectClose()
	stubListen(t, func(*http.Server) error { return nil })

	main()
	if *code != -1 {
		t.Fatalf("exit must not be called, got %d", *code)
	}
}

// ---- -healthcheck (Container image, no shell) ----------------------------

// stubHealthURL points healthcheck at url for the duration of the test.
func stubHealthURL(t *testing.T, url string) {
	t.Helper()
	prev := healthURL
	healthURL = url
	t.Cleanup(func() { healthURL = prev })
}

// stubArgs replaces os.Args so main sees (or does not see) -healthcheck.
func stubArgs(t *testing.T, args []string) {
	t.Helper()
	prev := os.Args
	os.Args = args
	t.Cleanup(func() { os.Args = prev })
}

// healthServer serves status for any request.
func healthServer(status int) *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(status)
	}))
}

func TestHealthcheckOK(t *testing.T) {
	srv := healthServer(http.StatusOK)
	t.Cleanup(srv.Close)
	stubHealthURL(t, srv.URL)

	if err := healthcheck(); err != nil {
		t.Fatalf("healthcheck: %v", err)
	}
}

func TestHealthcheckBadStatus(t *testing.T) {
	srv := healthServer(http.StatusServiceUnavailable)
	t.Cleanup(srv.Close)
	stubHealthURL(t, srv.URL)

	if err := healthcheck(); err == nil || !strings.Contains(err.Error(), "status 503") {
		t.Fatalf("err = %v, want status 503", err)
	}
}

func TestHealthcheckUnreachable(t *testing.T) {
	srv := healthServer(http.StatusOK)
	url := srv.URL
	srv.Close() // nobody answers anymore
	stubHealthURL(t, url)

	if err := healthcheck(); err == nil {
		t.Fatal("expected an error for a dead server")
	}
}

func TestMainHealthcheckExitsOnError(t *testing.T) {
	code := stubExit(t)
	stubArgs(t, []string{"backend", "-healthcheck"})
	srv := healthServer(http.StatusServiceUnavailable)
	t.Cleanup(srv.Close)
	stubHealthURL(t, srv.URL)

	main()
	if *code != 1 {
		t.Fatalf("exit code = %d, want 1", *code)
	}
}

func TestMainHealthcheckOK(t *testing.T) {
	code := stubExit(t)
	stubArgs(t, []string{"backend", "-healthcheck"})
	srv := healthServer(http.StatusOK)
	t.Cleanup(srv.Close)
	stubHealthURL(t, srv.URL)

	main()
	if *code != -1 {
		t.Fatalf("exit must not be called, got %d", *code)
	}
}
