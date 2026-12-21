package controllers

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"

	"https-anubis/models"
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
		err        error
		wantOK     bool
		wantConstr string
	}{
		"unique": {
			&pgconn.PgError{Code: "23505", ConstraintName: "products_code_key"},
			true, "products_code_key",
		},
		"wrapped": {
			fmt.Errorf("insert: %w", &pgconn.PgError{Code: "23505", ConstraintName: "products_name_lower_key"}),
			true, "products_name_lower_key",
		},
		"other pg":    {&pgconn.PgError{Code: "23503"}, false, ""},
		"plain error": {errBoom, false, ""},
		"nil":         {nil, false, ""},
	}
	for name, tc := range cases {
		constraint, ok := isUniqueViolation(tc.err)
		if ok != tc.wantOK || constraint != tc.wantConstr {
			t.Errorf("%s: isUniqueViolation = (%q, %v), want (%q, %v)",
				name, constraint, ok, tc.wantConstr, tc.wantOK)
		}
	}
}

func TestConflictMessage(t *testing.T) {
	if got := conflictMessage("products_name_lower_key"); got != "name already exists" {
		t.Errorf("conflictMessage = %q", got)
	}
	// Any other unique constraint (the code index) is about the code.
	for _, constraint := range []string{"products_code_key", "", "whatever_key"} {
		if got := conflictMessage(constraint); got != "code already exists" {
			t.Errorf("conflictMessage(%q) = %q", constraint, got)
		}
	}
}

func TestIsForeignKeyViolation(t *testing.T) {
	cases := map[string]error{
		"unique":     &pgconn.PgError{Code: "23505"},
		"fk":         &pgconn.PgError{Code: "23503"},
		"wrapped fk": fmt.Errorf("delete: %w", &pgconn.PgError{Code: "23503"}),
		"plain":      errBoom,
		"nil":        nil,
	}
	want := map[string]bool{"unique": false, "fk": true, "wrapped fk": true, "plain": false, "nil": false}
	for name, err := range cases {
		if got := isForeignKeyViolation(err); got != want[name] {
			t.Errorf("%s: isForeignKeyViolation = %v, want %v", name, got, want[name])
		}
	}
}

func TestParseDateParam(t *testing.T) {
	cases := map[string]struct {
		value string
		msg   string
	}{
		"valid":       {"2026-02-01", ""},
		"bad shape":   {"01/02/2026", "from must be a date in YYYY-MM-DD format"},
		"empty":       {"", "from must be a date in YYYY-MM-DD format"},
		"calendar":    {"2026-02-31", "from must be a valid calendar date"},
		"non-numeric": {"2026-ab-01", "from must be a date in YYYY-MM-DD format"},
	}
	for name, tc := range cases {
		if got := parseDateParam("from", tc.value); got != tc.msg {
			t.Errorf("%s: parseDateParam = %q, want %q", name, got, tc.msg)
		}
	}
}

func TestParseTimeParam(t *testing.T) {
	cases := map[string]struct {
		value string
		msg   string
	}{
		"valid":      {"09:30", ""},
		"valid edge": {"23:59", ""},
		"bad hour":   {"24:00", "timeFrom must be a time in HH:MM format"},
		"bad minute": {"12:60", "timeFrom must be a time in HH:MM format"},
		"no colon":   {"0930", "timeFrom must be a time in HH:MM format"},
		"empty":      {"", "timeFrom must be a time in HH:MM format"},
	}
	for name, tc := range cases {
		if got := parseTimeParam("timeFrom", tc.value); got != tc.msg {
			t.Errorf("%s: parseTimeParam = %q, want %q", name, got, tc.msg)
		}
	}
}

func TestParseLimitOffset(t *testing.T) {
	cases := map[string]struct {
		query  string
		limit  int
		offset int
		msg    string
	}{
		"defaults":    {"", 10, 0, ""},
		"both":        {"?limit=25&offset=50", 25, 50, ""},
		"limit edges": {"?limit=1", 1, 0, ""},
		"limit max":   {"?limit=100", 100, 0, ""},
		"limit zero":  {"?limit=0", 0, 0, "limit must be an integer between 1 and 100"},
		"limit big":   {"?limit=101", 0, 0, "limit must be an integer between 1 and 100"},
		"limit text":  {"?limit=abc", 0, 0, "limit must be an integer between 1 and 100"},
		"offset neg":  {"?offset=-1", 0, 0, "offset must be a non-negative integer"},
		"offset text": {"?offset=x", 0, 0, "offset must be a non-negative integer"},
	}
	for name, tc := range cases {
		req := httptest.NewRequest(http.MethodGet, "/api/sales"+tc.query, nil)
		limit, offset, msg := parseLimitOffset(req)
		if limit != tc.limit || offset != tc.offset || msg != tc.msg {
			t.Errorf("%s: got (%d, %d, %q), want (%d, %d, %q)",
				name, limit, offset, msg, tc.limit, tc.offset, tc.msg)
		}
	}
}

func TestParseSalesFilter(t *testing.T) {
	cases := map[string]struct {
		query string
		want  salesFilter
		msg   string
	}{
		"none":           {"", salesFilter{}, ""},
		"dates":          {"?from=2026-01-01&to=2026-01-31", salesFilter{from: "2026-01-01", to: "2026-01-31"}, ""},
		"times":          {"?timeFrom=08:00&timeTo=18:30", salesFilter{timeFrom: "08:00", timeTo: "18:30"}, ""},
		"both":           {"?from=2026-01-01&to=2026-01-02&timeFrom=08:00&timeTo=18:30", salesFilter{from: "2026-01-01", to: "2026-01-02", timeFrom: "08:00", timeTo: "18:30"}, ""},
		"from alone":     {"?from=2026-01-01", salesFilter{}, "from and to must be sent together"},
		"to alone":       {"?to=2026-01-01", salesFilter{}, "from and to must be sent together"},
		"bad from":       {"?from=oops&to=2026-01-01", salesFilter{}, "from must be a date in YYYY-MM-DD format"},
		"bad to":         {"?from=2026-01-01&to=oops", salesFilter{}, "to must be a date in YYYY-MM-DD format"},
		"inverted":       {"?from=2026-01-31&to=2026-01-01", salesFilter{}, "from must not be after to"},
		"timeFrom alone": {"?timeFrom=08:00", salesFilter{}, "timeFrom and timeTo must be sent together"},
		"timeTo alone":   {"?timeTo=08:00", salesFilter{}, "timeFrom and timeTo must be sent together"},
		"bad timeFrom":   {"?timeFrom=oops&timeTo=09:00", salesFilter{}, "timeFrom must be a time in HH:MM format"},
		"bad timeTo":     {"?timeFrom=08:00&timeTo=oops", salesFilter{}, "timeTo must be a time in HH:MM format"},
		"times inverted": {"?timeFrom=18:00&timeTo=08:00", salesFilter{}, "timeFrom must not be after timeTo"},
	}
	for name, tc := range cases {
		req := httptest.NewRequest(http.MethodGet, "/api/sales"+tc.query, nil)
		got, msg := parseSalesFilter(req)
		if msg != tc.msg || got != tc.want {
			t.Errorf("%s: got (%+v, %q), want (%+v, %q)", name, got, msg, tc.want, tc.msg)
		}
	}
}

func TestSalesFilterWhereClause(t *testing.T) {
	// No filter → no WHERE and no args.
	if where, args := (salesFilter{}).whereClause(); where != "" || len(args) != 0 {
		t.Errorf("empty filter: where = %q, args = %v", where, args)
	}

	// Date range binds from/to in order and shifts Lima → UTC in SQL.
	f := salesFilter{from: "2026-01-01", to: "2026-01-31"}
	where, args := f.whereClause()
	if !strings.HasPrefix(where, " WHERE ") || !strings.Contains(where, "America/Lima") {
		t.Errorf("date where = %q", where)
	}
	if len(args) != 2 || args[0] != "2026-01-01" || args[1] != "2026-01-31" {
		t.Errorf("date args = %v", args)
	}

	// Time range binds timeFrom/timeTo.
	f = salesFilter{timeFrom: "08:00", timeTo: "18:30"}
	where, args = f.whereClause()
	if !strings.Contains(where, "BETWEEN") || !strings.Contains(where, "::time") {
		t.Errorf("time where = %q", where)
	}
	if len(args) != 2 || args[0] != "08:00" || args[1] != "18:30" {
		t.Errorf("time args = %v", args)
	}

	// Both filters are joined with AND: four args in date, time order.
	f = salesFilter{from: "2026-01-01", to: "2026-01-31", timeFrom: "08:00", timeTo: "18:30"}
	where, args = f.whereClause()
	if !strings.Contains(where, " AND ") {
		t.Errorf("combined where = %q", where)
	}
	if len(args) != 4 || args[0] != "2026-01-01" || args[3] != "18:30" {
		t.Errorf("combined args = %v", args)
	}
}
