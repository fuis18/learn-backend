package health

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/pashagolub/pgxmock/v6"

	"offline-first/internal/platform/db"
)

// errBoom stands in for an arbitrary database failure.
var errBoom = errors.New("boom")

func TestMain(m *testing.M) {
	// The service logs a warning when the ping fails; keep the output clean.
	slog.SetDefault(slog.New(slog.NewTextHandler(io.Discard, nil)))
	os.Exit(m.Run())
}

// newMock returns a pgxmock pool. When the test ends it checks that every
// queued expectation was met.
func newMock(t *testing.T) pgxmock.PgxPoolIface {
	t.Helper()
	mock, err := pgxmock.NewPool()
	if err != nil {
		t.Fatalf("pgxmock.NewPool: %v", err)
	}
	t.Cleanup(func() {
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Error(err)
		}
	})
	return mock
}

// newTestHandler wires handler → service → repository over the given pool,
// the same way api.NewHandler does in production.
func newTestHandler(pool db.PgxPool) *Handler {
	return NewHandler(NewService(NewRepository(pool)))
}

// check runs the health handler against the mock pool and returns the
// response recorder.
func check(t *testing.T, pool db.PgxPool) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	newTestHandler(pool).Check(rec, httptest.NewRequest(http.MethodGet, "/health", nil))
	return rec
}

// assertHealth checks the status and the verdicts of the body: the overall
// status is "ok"/"down", the postgres check reports "up"/"down".
func assertHealth(t *testing.T, rec *httptest.ResponseRecorder, status int, want, wantCheck string) {
	t.Helper()
	if rec.Code != status {
		t.Fatalf("status = %d, want %d (body %s)", rec.Code, status, rec.Body)
	}
	var body healthResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("invalid JSON %q: %v", rec.Body, err)
	}
	if body.Status != want {
		t.Fatalf("status = %q, want %q", body.Status, want)
	}
	if body.Checks["postgres"].Status != wantCheck {
		t.Fatalf("postgres check = %+v, want %q", body.Checks["postgres"], wantCheck)
	}
}

func TestHealthUp(t *testing.T) {
	mock := newMock(t)
	mock.ExpectPing()
	assertHealth(t, check(t, mock), http.StatusOK, "ok", "up")
}

func TestHealthDown(t *testing.T) {
	mock := newMock(t)
	mock.ExpectPing().WillReturnError(errBoom)
	assertHealth(t, check(t, mock), http.StatusServiceUnavailable, "down", "down")
}
