package httpx

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"offline-first/internal/platform/apperr"
)

// errBoom stands in for an arbitrary internal failure.
var errBoom = errors.New("boom")

func TestMain(m *testing.M) {
	// WriteError logs internal failures through slog; keep the test output clean.
	slog.SetDefault(slog.New(slog.NewTextHandler(io.Discard, nil)))
	os.Exit(m.Run())
}

// sample mirrors a feature model: readJSON must round-trip it and reject
// unknown fields against it.
type sample struct {
	Code  string  `json:"code"`
	Name  string  `json:"name"`
	Price float64 `json:"price"`
	Stock int     `json:"stock"`
}

// assertJSON checks status, content type and decodes the body into dst.
func assertJSON(t *testing.T, rec *httptest.ResponseRecorder, status int, dst any) {
	t.Helper()
	if rec.Code != status {
		t.Fatalf("status = %d, want %d (body %s)", rec.Code, status, rec.Body)
	}
	if got := rec.Header().Get("Content-Type"); got != "application/json; charset=utf-8" {
		t.Fatalf("content-type = %q", got)
	}
	if err := json.Unmarshal(rec.Body.Bytes(), dst); err != nil {
		t.Fatalf("invalid JSON %q: %v", rec.Body, err)
	}
}

// doWriteError routes err through WriteError and returns the recorder.
func doWriteError(err error) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	WriteError(rec, httptest.NewRequest(http.MethodGet, "/", nil), err)
	return rec
}

func TestReadJSON(t *testing.T) {
	var p sample
	if err := ReadJSON(&http.Request{}, &p); err == nil || err.Error() != "invalid JSON body: empty body" {
		t.Fatalf("nil body: err = %v", err)
	}

	r := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"name":"a"} {"name":"b"}`))
	if err := ReadJSON(r, &p); err == nil || !strings.Contains(err.Error(), "single JSON object") {
		t.Fatalf("trailing data: err = %v", err)
	}

	r = httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"nme":"a"}`))
	if err := ReadJSON(r, &p); err == nil || !strings.Contains(err.Error(), "unknown field") {
		t.Fatalf("unknown field: err = %v", err)
	}

	r = httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"code":"01","name":"ok","price":1,"stock":2}`))
	if err := ReadJSON(r, &p); err != nil || p.Name != "ok" || p.Code != "01" || p.Stock != 2 {
		t.Fatalf("valid body: err = %v, p = %+v", err, p)
	}

	// Every failure must already be a client-ready KindInvalid (HTTP 400).
	r = httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{`))
	if err := ReadJSON(r, &p); apperr.KindOf(err) != apperr.KindInvalid {
		t.Fatalf("decode error kind = %v, want invalid", apperr.KindOf(err))
	}
}

func TestPathID(t *testing.T) {
	for in, ok := range map[string]bool{"1": true, "42": true, "0": false, "-3": false, "abc": false, "": false} {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.SetPathValue("id", in)
		_, err := PathID(req)
		if (err == nil) != ok {
			t.Errorf("PathID(%q) err = %v, want ok=%v", in, err, ok)
		}
	}
}

func TestWriteErrorStatusPerKind(t *testing.T) {
	cases := []struct {
		name   string
		err    error
		status int
		msg    string
	}{
		{"invalid", apperr.Invalid("id must be a positive integer"), http.StatusBadRequest, "id must be a positive integer"},
		{"unauthorized", apperr.Unauthorized("authentication required"), http.StatusUnauthorized, "authentication required"},
		{"not found", apperr.NotFound("product not found"), http.StatusNotFound, "product not found"},
		{"conflict", apperr.Conflict("insufficient stock"), http.StatusConflict, "insufficient stock"},
		// Internal and unknown errors must never leak their cause.
		{"internal", apperr.Internal("create product", errBoom), http.StatusInternalServerError, "internal server error"},
		{"not an apperr", errBoom, http.StatusInternalServerError, "internal server error"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var body map[string]string
			assertJSON(t, doWriteError(tc.err), tc.status, &body)
			if body["error"] != tc.msg {
				t.Fatalf("error = %q, want %q", body["error"], tc.msg)
			}
		})
	}
}

func TestWriteJSON(t *testing.T) {
	rec := httptest.NewRecorder()
	WriteJSON(rec, http.StatusCreated, map[string]int{"id": 7})
	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d", rec.Code)
	}
	if got := rec.Header().Get("Content-Type"); got != "application/json; charset=utf-8" {
		t.Fatalf("content-type = %q", got)
	}
	var body map[string]int
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || body["id"] != 7 {
		t.Fatalf("body = %q: %v", rec.Body, err)
	}
}
