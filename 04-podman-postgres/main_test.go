package main

import (
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/pashagolub/pgxmock/v6"

	"podman-postgres/controllers"
	"podman-postgres/db"
)

var errBoom = errors.New("boom")

var (
	sqlCreateMigrations = regexp.QuoteMeta("CREATE TABLE IF NOT EXISTS schema_migrations")
	sqlSelectVersions   = regexp.QuoteMeta("SELECT version FROM schema_migrations")
)

func TestMain(m *testing.M) {
	log.SetOutput(io.Discard)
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
		mock.NewRows([]string{"version"}).AddRow("001_create_products.sql"))
}

// stubListen replaces the listen hook for the duration of the test.
func stubListen(t *testing.T, fn func(*http.Server) error) {
	t.Helper()
	prev := listen
	listen = fn
	t.Cleanup(func() { listen = prev })
}

// stubFatal captures fatalf calls instead of exiting.
func stubFatal(t *testing.T) *string {
	t.Helper()
	var msg string
	prev := fatalf
	fatalf = func(format string, v ...any) { msg = fmt.Sprintf(format, v...) }
	t.Cleanup(func() { fatalf = prev })
	return &msg
}

func TestNewServerRoutes(t *testing.T) {
	if err := controllers.LoadTemplates("views/index.html"); err != nil {
		t.Fatal(err)
	}
	mock := newMock(t)
	srv := newServer(":0")
	if srv.Addr != ":0" || srv.ReadHeaderTimeout == 0 {
		t.Fatalf("unexpected server config: %+v", srv)
	}

	const jsonType = "application/json; charset=utf-8"
	cases := []struct {
		method, path string
		expect       func() // database calls the route makes, if any
		status       int
		ctype        string
	}{
		{http.MethodGet, "/", nil, http.StatusOK, "text/html; charset=utf-8"},
		{http.MethodGet, "/static/js/app.js", nil, http.StatusOK, "text/javascript; charset=utf-8"},
		{http.MethodGet, "/static/css/style.css", nil, http.StatusOK, "text/css; charset=utf-8"},
		{http.MethodGet, "/health", func() { mock.ExpectPing() }, http.StatusOK, jsonType},
		{http.MethodGet, "/api/products", func() {
			mock.ExpectQuery("FROM products ORDER BY id").
				WillReturnRows(mock.NewRows([]string{"id", "name", "price", "stock"}))
		}, http.StatusOK, jsonType},
		{http.MethodGet, "/api/products/1", func() {
			mock.ExpectQuery("FROM products WHERE id").WithArgs(1).
				WillReturnRows(mock.NewRows([]string{"id", "name", "price", "stock"}))
		}, http.StatusNotFound, jsonType},
		{http.MethodPost, "/api/products", nil, http.StatusBadRequest, jsonType},
		{http.MethodPut, "/api/products/1", nil, http.StatusBadRequest, jsonType},
		{http.MethodPatch, "/api/products/1", nil, http.StatusBadRequest, jsonType},
		{http.MethodDelete, "/api/products/abc", nil, http.StatusBadRequest, jsonType},
	}
	for _, tc := range cases {
		t.Run(tc.method+" "+tc.path, func(t *testing.T) {
			if tc.expect != nil {
				tc.expect()
			}
			rec := httptest.NewRecorder()
			// "{" is an invalid body, so write routes answer 400 without the DB
			srv.Handler.ServeHTTP(rec, httptest.NewRequest(tc.method, tc.path, strings.NewReader("{")))
			if rec.Code != tc.status {
				t.Fatalf("status = %d, want %d", rec.Code, tc.status)
			}
			if got := rec.Header().Get("Content-Type"); got != tc.ctype {
				t.Fatalf("content-type = %q, want %q", got, tc.ctype)
			}
		})
	}
}

func TestRunTemplatesMissing(t *testing.T) {
	t.Chdir(t.TempDir())
	err := run(":0")
	if err == nil || !strings.Contains(err.Error(), "loading templates failed") {
		t.Fatalf("err = %v", err)
	}
}

func TestRunConnectFails(t *testing.T) {
	db.Pool = nil
	t.Setenv("DB_SSLMODE", "bogus") // rejected before any network call
	err := run(":0")
	if err == nil || !strings.Contains(err.Error(), "database connection failed") {
		t.Fatalf("err = %v", err)
	}
}

func TestRunMigrateFailsClosesPool(t *testing.T) {
	mock := newMock(t)
	mock.ExpectExec(sqlCreateMigrations).WillReturnError(errBoom)
	mock.ExpectClose() // the deferred db.Close must run

	err := run(":0")
	if !errors.Is(err, errBoom) || !strings.Contains(err.Error(), "migration failed") {
		t.Fatalf("err = %v", err)
	}
}

func TestRunListenFails(t *testing.T) {
	mock := newMock(t)
	expectUpToDate(mock)
	mock.ExpectClose()
	stubListen(t, func(*http.Server) error { return errBoom })

	err := run(":0")
	if !errors.Is(err, errBoom) || !strings.Contains(err.Error(), "critical error starting the server") {
		t.Fatalf("err = %v", err)
	}
}

func TestRunServes(t *testing.T) {
	mock := newMock(t)
	expectUpToDate(mock)
	mock.ExpectClose()
	var addr string
	stubListen(t, func(s *http.Server) error { addr = s.Addr; return nil })

	if err := run(":9999"); err != nil {
		t.Fatalf("run: %v", err)
	}
	if addr != ":9999" {
		t.Fatalf("listen got addr %q", addr)
	}
}

func TestDefaultListenReturnsError(t *testing.T) {
	if err := listen(&http.Server{Addr: "invalid-address"}); err == nil {
		t.Fatal("expected error for an invalid address")
	}
}

func TestMainFatalOnError(t *testing.T) {
	msg := stubFatal(t)
	db.Pool = nil
	t.Setenv("DB_SSLMODE", "bogus")
	main()
	if !strings.Contains(*msg, "database connection failed") {
		t.Fatalf("fatalf message = %q", *msg)
	}
}

func TestMainSuccess(t *testing.T) {
	msg := stubFatal(t)
	mock := newMock(t)
	expectUpToDate(mock)
	mock.ExpectClose()
	stubListen(t, func(*http.Server) error { return nil })

	main()
	if *msg != "" {
		t.Fatalf("fatalf must not be called, got %q", *msg)
	}
}
