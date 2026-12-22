package main

import (
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"api-json/controllers"
)

var errBoom = errors.New("boom")

func TestMain(m *testing.M) {
	log.SetOutput(io.Discard)
	os.Exit(m.Run())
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
	srv := newServer(":0")
	if srv.Addr != ":0" || srv.ReadHeaderTimeout == 0 {
		t.Fatalf("unexpected server config: %+v", srv)
	}

	const jsonType = "application/json; charset=utf-8"
	cases := []struct {
		method, path string
		status       int
		ctype        string
	}{
		{http.MethodGet, "/", http.StatusOK, "text/html; charset=utf-8"},
		{http.MethodGet, "/static/js/app.js", http.StatusOK, "text/javascript; charset=utf-8"},
		{http.MethodGet, "/static/css/style.css", http.StatusOK, "text/css; charset=utf-8"},
		{http.MethodGet, "/health", http.StatusOK, jsonType},
		{http.MethodGet, "/api/products", http.StatusOK, jsonType},
		{http.MethodGet, "/api/products/1", http.StatusNotFound, jsonType},  // the store starts empty
		{http.MethodPost, "/api/products", http.StatusBadRequest, jsonType}, // "{" is an invalid body
		{http.MethodPut, "/api/products/1", http.StatusBadRequest, jsonType},
		{http.MethodPatch, "/api/products/1", http.StatusBadRequest, jsonType},
		{http.MethodDelete, "/api/products/abc", http.StatusBadRequest, jsonType},
	}
	for _, tc := range cases {
		t.Run(tc.method+" "+tc.path, func(t *testing.T) {
			rec := httptest.NewRecorder()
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

func TestRunListenFails(t *testing.T) {
	if err := controllers.LoadTemplates("views/index.html"); err != nil {
		t.Fatal(err)
	}
	stubListen(t, func(*http.Server) error { return errBoom })

	err := run(":0")
	if err == nil || !strings.Contains(err.Error(), "critical error starting the server") {
		t.Fatalf("err = %v", err)
	}
}

func TestRunServes(t *testing.T) {
	if err := controllers.LoadTemplates("views/index.html"); err != nil {
		t.Fatal(err)
	}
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
	t.Chdir(t.TempDir()) // run fails because the templates are missing
	msg := stubFatal(t)
	main()
	if !strings.Contains(*msg, "loading templates failed") {
		t.Fatalf("fatalf message = %q", *msg)
	}
}

func TestMainSuccess(t *testing.T) {
	if err := controllers.LoadTemplates("views/index.html"); err != nil {
		t.Fatal(err)
	}
	msg := stubFatal(t)
	stubListen(t, func(*http.Server) error { return nil })

	main()
	if *msg != "" {
		t.Fatalf("fatalf must not be called, got %q", *msg)
	}
}
