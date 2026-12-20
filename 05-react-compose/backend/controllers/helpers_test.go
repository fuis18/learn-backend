package controllers

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"

	"react-compose/models"
)

func TestReadJSON(t *testing.T) {
	var p models.Product
	if err := readJSON(&http.Request{}, &p); err == nil || err.Error() != "empty body" {
		t.Fatalf("nil body: err = %v", err)
	}

	r := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"name":"a"} {"name":"b"}`))
	if err := readJSON(r, &p); err == nil || !strings.Contains(err.Error(), "single JSON object") {
		t.Fatalf("trailing data: err = %v", err)
	}

	r = httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"nme":"a"}`))
	if err := readJSON(r, &p); err == nil || !strings.Contains(err.Error(), "unknown field") {
		t.Fatalf("unknown field: err = %v", err)
	}

	r = httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"code":"01","name":"ok","price":1,"stock":2}`))
	if err := readJSON(r, &p); err != nil || p.Name != "ok" || p.Code != "01" {
		t.Fatalf("valid body: err = %v, p = %+v", err, p)
	}
}

func TestParseID(t *testing.T) {
	for in, ok := range map[string]bool{"1": true, "42": true, "0": false, "-3": false, "abc": false, "": false} {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.SetPathValue("id", in)
		_, err := parseID(req)
		if (err == nil) != ok {
			t.Errorf("parseID(%q) err = %v, want ok=%v", in, err, ok)
		}
	}
}

func TestInternalErrorHidesCause(t *testing.T) {
	rec := httptest.NewRecorder()
	internalError(rec, httptest.NewRequest(http.MethodGet, "/", nil), "op", errBoom)
	var body map[string]string
	assertJSON(t, rec, http.StatusInternalServerError, &body)
	if body["error"] != "internal server error" {
		t.Fatalf("body = %v", body)
	}
}

func TestIsUniqueViolation(t *testing.T) {
	cases := map[string]struct {
		err  error
		want bool
	}{
		"unique":      {&pgconn.PgError{Code: "23505"}, true},
		"wrapped":     {fmt.Errorf("insert: %w", &pgconn.PgError{Code: "23505"}), true},
		"other pg":    {&pgconn.PgError{Code: "23503"}, false},
		"plain error": {errBoom, false},
		"nil":         {nil, false},
	}
	for name, tc := range cases {
		if got := isUniqueViolation(tc.err); got != tc.want {
			t.Errorf("%s: isUniqueViolation = %v, want %v", name, got, tc.want)
		}
	}
}
