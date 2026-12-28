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
	"time"

	"github.com/pashagolub/pgxmock/v6"

	"offline-first/internal/api"
	"offline-first/internal/platform/db"
	"offline-first/internal/platform/logger"
)

var errBoom = errors.New("boom")

// SQL fragments matched by pgxmock (its default matcher uses regexp and
// collapses whitespace on both sides).
var (
	sqlCreateMigrations = regexp.QuoteMeta("CREATE TABLE IF NOT EXISTS schema_migrations")
	sqlSelectVersions   = regexp.QuoteMeta("SELECT version FROM schema_migrations")
)

func TestMain(m *testing.M) {
	logger.Output = io.Discard // main() calls logger.Setup
	slog.SetDefault(slog.New(slog.NewTextHandler(io.Discard, nil)))
	// api.NewHandler reads the auth configuration from the environment:
	// pin it to test values so a developer's local JWT_*/REFRESH_* values
	// cannot make the wiring tests fail.
	mustSetenv("JWT_ACCESS_SECRET", strings.Repeat("j", 64))
	mustSetenv("JWT_ACCESS_TTL", "")
	mustSetenv("REFRESH_SECRET", strings.Repeat("r", 64))
	mustSetenv("REFRESH_TTL", "")
	mustSetenv("REFRESH_COOKIE_DOMAIN", "")
	mustSetenv("REFRESH_COOKIE_NAME", "")
	mustSetenv("REFRESH_COOKIE_SECURE", "")
	os.Exit(m.Run())
}

func mustSetenv(key, value string) {
	if err := os.Setenv(key, value); err != nil {
		panic(err)
	}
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

// expectUpToDate queues the queries of a Migrate with nothing pending: the
// bootstrap table plus every migration version already recorded.
func expectUpToDate(mock pgxmock.PgxPoolIface) {
	mock.ExpectExec(sqlCreateMigrations).WillReturnResult(pgxmock.NewResult("CREATE TABLE", 0))
	rows := mock.NewRows([]string{"version"})
	for _, v := range []string{
		"001_create_users.sql",
		"002_create_refresh_tokens.sql",
		"003_create_units.sql",
		"004_create_ingredients.sql",
		"005_create_suppliers.sql",
		"006_create_inventory.sql",
		"007_create_recipes.sql",
		"008_create_products.sql",
		"009_create_product_items.sql",
		"010_create_product_stock.sql",
		"011_create_sales.sql",
		"012_create_sale_reports.sql",
	} {
		rows.AddRow(v)
	}
	mock.ExpectQuery(sqlSelectVersions).WillReturnRows(rows)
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

// ---- newServer and route wiring -----------------------------------------

func TestNewServerRoutes(t *testing.T) {
	mock := newMock(t)
	handler, err := api.NewHandler(mock)
	if err != nil {
		t.Fatalf("api.NewHandler: %v", err)
	}
	srv := newServer(":0", handler)
	if srv.Addr != ":0" || srv.Handler == nil || srv.ReadHeaderTimeout != 5*time.Second {
		t.Fatalf("unexpected server config: %+v", srv)
	}

	// The health endpoints are the only public ones that touch the database.
	mock.ExpectPing()
	mock.ExpectPing()

	cases := []struct {
		method, path string
		status       int
	}{
		{http.MethodGet, "/health", http.StatusOK},
		{http.MethodGet, "/api/health", http.StatusOK},
		// Products and sales are private: without a session cookie the
		// request never reaches the handlers (401 before any SQL).
		{http.MethodGet, "/api/products", http.StatusUnauthorized},
		{http.MethodGet, "/api/products/1", http.StatusUnauthorized},
		{http.MethodPost, "/api/products", http.StatusUnauthorized},
		// The old import path is gone: POST /api/products carries both, and
		// /api/products/{id} only accepts GET, PATCH and DELETE.
		{http.MethodPost, "/api/products/import", http.StatusMethodNotAllowed},
		{http.MethodGet, "/api/sales", http.StatusUnauthorized},
		{http.MethodPost, "/api/sales", http.StatusUnauthorized},
		{http.MethodGet, "/api/auth/me", http.StatusUnauthorized},
		// Auth endpoints are public: an unreadable body is a 400 without DB.
		{http.MethodPost, "/api/auth/register", http.StatusBadRequest},
		// Unknown path and unregistered method.
		{http.MethodGet, "/nope", http.StatusNotFound},
		{http.MethodPut, "/api/products/1", http.StatusMethodNotAllowed},
	}
	for _, tc := range cases {
		t.Run(tc.method+" "+tc.path, func(t *testing.T) {
			rec := httptest.NewRecorder()
			srv.Handler.ServeHTTP(rec, httptest.NewRequest(tc.method, tc.path, strings.NewReader("{")))
			if rec.Code != tc.status {
				t.Fatalf("status = %d, want %d (body %s)", rec.Code, tc.status, rec.Body)
			}
			// RequestID is the outermost middleware: every response carries it.
			if rec.Header().Get("X-Request-ID") == "" {
				t.Fatal("missing X-Request-ID header")
			}
		})
	}
}

// TestMetricsWithoutPool serves /metrics the way the container does before
// db.Connect: the pool collector has nothing to read and the scrape still
// answers 200. It cannot run against pgxmock (its Stat is a zero
// *pgxpool.Stat that panics when read), so the pool is simply absent here.
func TestMetricsWithoutPool(t *testing.T) {
	db.Pool = nil
	handler, err := api.NewHandler(nil)
	if err != nil {
		t.Fatalf("api.NewHandler: %v", err)
	}

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (body %s)", rec.Code, rec.Body)
	}
}

// ---- run ----------------------------------------------------------------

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

func TestRunApiSetupFails(t *testing.T) {
	// The database is fine; the API wiring is what fails: api.NewHandler
	// validates the auth configuration before building any slice.
	mock := newMock(t)
	expectUpToDate(mock)
	mock.ExpectClose() // the deferred db.Close must run
	t.Setenv("JWT_ACCESS_TTL", "not-a-duration")
	l, buf := captureLogger()

	err := run(l, ":0")
	if err == nil || !strings.Contains(err.Error(), "JWT_ACCESS_TTL") {
		t.Fatalf("err = %v, want the session config error", err)
	}
	if !strings.Contains(buf.String(), `"msg":"api setup failed"`) {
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

// TestDefaultListenReturnsError exercises the real listen hook (the default
// value of the hook, a plain ListenAndServe) with an address it cannot bind.
func TestDefaultListenReturnsError(t *testing.T) {
	if err := listen(&http.Server{Addr: "invalid-address"}); err == nil {
		t.Fatal("expected error for an invalid address")
	}
}

// ---- main ---------------------------------------------------------------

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
