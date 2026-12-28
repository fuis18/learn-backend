package middleware

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"

	"offline-first/internal/platform/logger"
)

var uuidV4 = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)

// captureDefault installs a JSON slog default writing to a buffer.
func captureDefault(t *testing.T) *bytes.Buffer {
	t.Helper()
	var buf bytes.Buffer
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug})))
	t.Cleanup(func() { slog.SetDefault(prev) })
	return &buf
}

// lastRecord decodes the last JSON log line.
func lastRecord(t *testing.T, buf *bytes.Buffer) map[string]any {
	t.Helper()
	lines := strings.Split(strings.TrimSpace(buf.String()), "\n")
	var rec map[string]any
	if err := json.Unmarshal([]byte(lines[len(lines)-1]), &rec); err != nil {
		t.Fatalf("invalid log %q: %v", buf.String(), err)
	}
	return rec
}

func TestRequestIDGeneratesUUID(t *testing.T) {
	buf := captureDefault(t)
	h := RequestID(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		logger.From(r.Context()).Info("inside")
	}))

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))

	id := rec.Header().Get("X-Request-ID")
	if !uuidV4.MatchString(id) {
		t.Fatalf("X-Request-ID = %q, want a UUIDv4", id)
	}
	if got := lastRecord(t, buf)["request_id"]; got != id {
		t.Fatalf("log request_id = %v, want %q", got, id)
	}
}

func TestRequestIDReusesValidHeader(t *testing.T) {
	captureDefault(t)
	h := RequestID(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("X-Request-ID", "abc-123")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if got := rec.Header().Get("X-Request-ID"); got != "abc-123" {
		t.Fatalf("X-Request-ID = %q, want abc-123", got)
	}
}

func TestRequestIDReplacesInvalidHeader(t *testing.T) {
	captureDefault(t)
	h := RequestID(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("X-Request-ID", "has space")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if got := rec.Header().Get("X-Request-ID"); !uuidV4.MatchString(got) {
		t.Fatalf("X-Request-ID = %q, want a fresh UUIDv4", got)
	}
}

func TestValidRequestID(t *testing.T) {
	cases := map[string]bool{
		"abc-123":               true,
		strings.Repeat("a", 64): true,
		"":                      false,
		strings.Repeat("a", 65): false,
		"has space":             false,
		"tab\tid":               false,
		"del\x7f":               false,
		"ñandú":                 false,
	}
	for in, want := range cases {
		if got := validRequestID(in); got != want {
			t.Errorf("validRequestID(%q) = %v, want %v", in, got, want)
		}
	}
}

func TestNewUUIDv4IsUnique(t *testing.T) {
	a, b := newUUIDv4(), newUUIDv4()
	if !uuidV4.MatchString(a) || a == b {
		t.Fatalf("uuids %q and %q", a, b)
	}
}

func TestLoggerLevelByStatus(t *testing.T) {
	cases := []struct {
		status int
		level  string
	}{
		{http.StatusOK, "INFO"},
		{http.StatusNotFound, "WARN"},
		{http.StatusInternalServerError, "ERROR"},
	}
	for _, tc := range cases {
		t.Run(tc.level, func(t *testing.T) {
			buf := captureDefault(t)
			h := Logger(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(tc.status)
			}))
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/x", nil))

			r := lastRecord(t, buf)
			if r["msg"] != "request" || r["level"] != tc.level || r["status"] != float64(tc.status) ||
				r["method"] != "POST" || r["path"] != "/api/x" {
				t.Fatalf("record = %v", r)
			}
		})
	}
}

func TestLoggerDefaultStatus(t *testing.T) {
	buf := captureDefault(t)
	h := Logger(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("ok")) // no explicit WriteHeader
	}))
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/", nil))

	if r := lastRecord(t, buf); r["status"] != float64(200) {
		t.Fatalf("record = %v", r)
	}
}

func TestRecoverTurnsPanicInto500(t *testing.T) {
	buf := captureDefault(t)
	h := Recover(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		panic("boom")
	}))

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", rec.Code)
	}
	if got := rec.Header().Get("Content-Type"); got != "application/json; charset=utf-8" {
		t.Fatalf("content-type = %q", got)
	}
	if rec.Body.String() != `{"error":"internal server error"}` {
		t.Fatalf("body = %q", rec.Body.String())
	}
	r := lastRecord(t, buf)
	if r["msg"] != "panic recovered" || r["panic"] != "boom" || !strings.Contains(r["stack"].(string), "goroutine") {
		t.Fatalf("record = %v", r)
	}
}

func TestRecoverPassesThrough(t *testing.T) {
	h := Recover(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusAccepted)
	}))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if rec.Code != http.StatusAccepted {
		t.Fatalf("status = %d, want 202", rec.Code)
	}
}
