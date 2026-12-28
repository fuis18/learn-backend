package db

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"offline-first/internal/platform/logger"
)

// traceRecord runs a full Start/End cycle with a JSON logger at level and
// returns the decoded record (nil when nothing was logged).
func traceRecord(t *testing.T, level slog.Level, endErr error) map[string]any {
	t.Helper()
	var buf bytes.Buffer
	l := slog.New(slog.NewJSONHandler(&buf, &slog.HandlerOptions{Level: level}))
	ctx := logger.Into(context.Background(), l)

	tr := queryTracer{}
	ctx = tr.TraceQueryStart(ctx, nil, pgx.TraceQueryStartData{
		SQL:  "SELECT * FROM products WHERE id = $1",
		Args: []any{7},
	})
	tr.TraceQueryEnd(ctx, nil, pgx.TraceQueryEndData{
		CommandTag: pgconn.NewCommandTag("SELECT 1"),
		Err:        endErr,
	})

	if buf.Len() == 0 {
		return nil
	}
	var rec map[string]any
	if err := json.Unmarshal(buf.Bytes(), &rec); err != nil {
		t.Fatalf("invalid log line %q: %v", buf.String(), err)
	}
	return rec
}

func TestTracerLogsQueryAtDebug(t *testing.T) {
	rec := traceRecord(t, slog.LevelDebug, nil)
	if rec == nil {
		t.Fatal("nothing logged at debug level")
	}
	if rec["msg"] != "query" || rec["level"] != "DEBUG" {
		t.Fatalf("record = %v", rec)
	}
	if rec["sql"] != "SELECT * FROM products WHERE id = $1" || rec["rows"] != float64(1) {
		t.Fatalf("record = %v", rec)
	}
	if _, ok := rec["error"]; ok {
		t.Fatalf("unexpected error attribute: %v", rec)
	}
}

func TestTracerLogsQueryError(t *testing.T) {
	rec := traceRecord(t, slog.LevelDebug, errors.New("syntax error"))
	if rec["error"] != "syntax error" {
		t.Fatalf("record = %v", rec)
	}
	if _, ok := rec["rows"]; ok {
		t.Fatalf("rows must not be logged on error: %v", rec)
	}
}

func TestTracerSilentAboveDebug(t *testing.T) {
	if rec := traceRecord(t, slog.LevelInfo, nil); rec != nil {
		t.Fatalf("expected no output at info level, got %v", rec)
	}
}

func TestTracerEndWithoutStart(t *testing.T) {
	// End must not panic when the context carries no trace.
	queryTracer{}.TraceQueryEnd(context.Background(), nil, pgx.TraceQueryEndData{})
}
