package sales

import (
	"net/http/httptest"
	"strings"
	"testing"
)

// The query-string rules live in the service (validation) and in the
// repository (WHERE clause). Testing them directly keeps the HTTP tests
// above focused on status codes and payloads.

// ---- parseDateParam / parseTimeParam ------------------------------------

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

// ---- validateFilter -----------------------------------------------------

func TestValidateFilter(t *testing.T) {
	cases := map[string]struct {
		params ListParams
		want   ListFilter
		msg    string
	}{
		"none":  {ListParams{}, ListFilter{}, ""},
		"dates": {ListParams{From: "2026-01-01", To: "2026-01-31"}, ListFilter{From: "2026-01-01", To: "2026-01-31"}, ""},
		"times": {ListParams{TimeFrom: "08:00", TimeTo: "18:30"}, ListFilter{TimeFrom: "08:00", TimeTo: "18:30"}, ""},
		"both":  {ListParams{From: "2026-01-01", To: "2026-01-02", TimeFrom: "08:00", TimeTo: "18:30"}, ListFilter{From: "2026-01-01", To: "2026-01-02", TimeFrom: "08:00", TimeTo: "18:30"}, ""},
		"from alone": {ListParams{From: "2026-01-01"}, ListFilter{},
			"from and to must be sent together"},
		"to alone": {ListParams{To: "2026-01-01"}, ListFilter{},
			"from and to must be sent together"},
		"bad from": {ListParams{From: "oops", To: "2026-01-01"}, ListFilter{},
			"from must be a date in YYYY-MM-DD format"},
		"bad to": {ListParams{From: "2026-01-01", To: "oops"}, ListFilter{},
			"to must be a date in YYYY-MM-DD format"},
		"calendar": {ListParams{From: "2026-02-31", To: "2026-03-01"}, ListFilter{},
			"from must be a valid calendar date"},
		"inverted": {ListParams{From: "2026-01-31", To: "2026-01-01"}, ListFilter{},
			"from must not be after to"},
		"timeFrom alone": {ListParams{TimeFrom: "08:00"}, ListFilter{},
			"timeFrom and timeTo must be sent together"},
		"timeTo alone": {ListParams{TimeTo: "08:00"}, ListFilter{},
			"timeFrom and timeTo must be sent together"},
		"bad timeFrom": {ListParams{TimeFrom: "oops", TimeTo: "09:00"}, ListFilter{},
			"timeFrom must be a time in HH:MM format"},
		"bad timeTo": {ListParams{TimeFrom: "08:00", TimeTo: "oops"}, ListFilter{},
			"timeTo must be a time in HH:MM format"},
		"times inverted": {ListParams{TimeFrom: "18:00", TimeTo: "08:00"}, ListFilter{},
			"timeFrom must not be after timeTo"},
	}
	for name, tc := range cases {
		got, err := validateFilter(tc.params)
		msg := ""
		if err != nil {
			msg = err.Error()
		}
		if msg != tc.msg || got != tc.want {
			t.Errorf("%s: got (%+v, %q), want (%+v, %q)", name, got, msg, tc.want, tc.msg)
		}
	}
}

// ---- validatePage -------------------------------------------------------

func TestValidatePage(t *testing.T) {
	cases := []struct {
		name       string
		limit      string
		offset     string
		wantLimit  int
		wantOffset int
		msg        string
	}{
		{"defaults", "", "", 10, 0, ""},
		{"both", "25", "50", 25, 50, ""},
		{"limit min", "1", "", 1, 0, ""},
		{"limit max", "100", "", 100, 0, ""},
		{"limit zero", "0", "", 0, 0, "limit must be an integer between 1 and 100"},
		{"limit big", "101", "", 0, 0, "limit must be an integer between 1 and 100"},
		{"limit text", "abc", "", 0, 0, "limit must be an integer between 1 and 100"},
		{"offset neg", "", "-1", 0, 0, "offset must be a non-negative integer"},
		{"offset text", "", "x", 0, 0, "offset must be a non-negative integer"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := ListFilter{}
			err := validatePage(ListParams{Limit: tc.limit, Offset: tc.offset}, &f)
			msg := ""
			if err != nil {
				msg = err.Error()
			}
			if msg != tc.msg || f.Limit != tc.wantLimit || f.Offset != tc.wantOffset {
				t.Errorf("got (%d, %d, %q), want (%d, %d, %q)",
					f.Limit, f.Offset, msg, tc.wantLimit, tc.wantOffset, tc.msg)
			}
		})
	}
}

// ---- ListFilter.conditions / whereClause --------------------------------

func TestFilterWhereClause(t *testing.T) {
	// No filter → no WHERE and no args.
	if where, args := (ListFilter{}).whereClause(); where != "" || len(args) != 0 {
		t.Errorf("empty filter: where = %q, args = %v", where, args)
	}

	// Date range binds from/to in order and shifts Lima → UTC in SQL.
	f := ListFilter{From: "2026-01-01", To: "2026-01-31"}
	where, args := f.whereClause()
	if !strings.HasPrefix(where, " WHERE ") || !strings.Contains(where, "America/Lima") {
		t.Errorf("date where = %q", where)
	}
	if len(args) != 2 || args[0] != "2026-01-01" || args[1] != "2026-01-31" {
		t.Errorf("date args = %v", args)
	}

	// Time range binds timeFrom/timeTo.
	f = ListFilter{TimeFrom: "08:00", TimeTo: "18:30"}
	where, args = f.whereClause()
	if !strings.Contains(where, "BETWEEN") || !strings.Contains(where, "::time") {
		t.Errorf("time where = %q", where)
	}
	if len(args) != 2 || args[0] != "08:00" || args[1] != "18:30" {
		t.Errorf("time args = %v", args)
	}

	// Both filters are joined with AND: four args in date, time order.
	f = ListFilter{From: "2026-01-01", To: "2026-01-31", TimeFrom: "08:00", TimeTo: "18:30"}
	where, args = f.whereClause()
	if !strings.Contains(where, " AND ") {
		t.Errorf("combined where = %q", where)
	}
	if len(args) != 4 || args[0] != "2026-01-01" || args[3] != "18:30" {
		t.Errorf("combined args = %v", args)
	}
}

// ---- listParams (handler → service handoff) -----------------------------

func TestListParamsCopiesQueryString(t *testing.T) {
	// The handler must forward every raw value untouched: the service is
	// the layer that decides whether they are valid.
	req := httptest.NewRequest("GET",
		"/api/sales?from=2026-01-01&to=2026-01-31&timeFrom=08:00&timeTo=18:30&limit=5&offset=10", nil)
	got := listParams(req)
	want := ListParams{
		From: "2026-01-01", To: "2026-01-31",
		TimeFrom: "08:00", TimeTo: "18:30",
		Limit: "5", Offset: "10",
	}
	if got != want {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}
