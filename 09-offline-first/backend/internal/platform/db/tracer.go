// queryTracer logs every SQL statement at DEBUG level and reports its
// duration to the metrics layer through the SetQueryObserver hook.
//
// pgx calls the tracer around each statement executed through the pool, and
// passes the caller's context through: that is the request context, so the
// SQL lines are tagged with the same request_id as the rest of the request.
// The tracer is attached unconditionally and relies on the slog level to
// decide whether anything is actually printed (LOG_LEVEL=debug to enable).
package db

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"

	"offline-first/internal/platform/logger"
)

// queryTracer implements pgx.QueryTracer.
type queryTracer struct{}

// queryObserver receives the duration of every completed statement. The
// metrics package installs one from its init; db cannot import metrics
// (metrics imports db for the pool collector), so the hook is what breaks
// the cycle. It stays nil until then, which simply means "observe nothing".
var (
	observerMu    sync.RWMutex
	queryObserver func(time.Duration)
)

// SetQueryObserver installs fn to receive the duration of every query that
// passes through the tracer. Called once at startup by the metrics package.
func SetQueryObserver(fn func(time.Duration)) {
	observerMu.Lock()
	queryObserver = fn
	observerMu.Unlock()
}

func observeQuery(d time.Duration) {
	observerMu.RLock()
	fn := queryObserver
	observerMu.RUnlock()
	if fn != nil {
		fn(d)
	}
}

// queryTrace carries what Start collected so End can log it: pgx only
// passes SQL/Args on Start and the result on End.
type queryTrace struct {
	start time.Time
	sql   string
	args  []any
}

// traceKey stores the queryTrace value in the tracer context.
type traceKey struct{}

// TraceQueryStart runs before the statement is sent to PostgreSQL.
func (queryTracer) TraceQueryStart(ctx context.Context, _ *pgx.Conn, data pgx.TraceQueryStartData) context.Context {
	return context.WithValue(ctx, traceKey{}, queryTrace{
		start: time.Now(),
		sql:   data.SQL,
		args:  data.Args,
	})
}

// TraceQueryEnd runs once the statement finishes (success or error).
func (queryTracer) TraceQueryEnd(ctx context.Context, _ *pgx.Conn, data pgx.TraceQueryEndData) {
	trace, _ := ctx.Value(traceKey{}).(queryTrace)

	elapsed := time.Since(trace.start)
	observeQuery(elapsed)

	attrs := []slog.Attr{
		slog.String("sql", trace.sql),
		slog.Any("args", trace.args),
		slog.Duration("duration", elapsed),
	}
	if data.Err != nil {
		// Logged at DEBUG on purpose: the handler already reports failures
		// at ERROR with the operation name; this line adds the SQL context.
		attrs = append(attrs, slog.Any("error", data.Err))
	} else {
		attrs = append(attrs, slog.Int64("rows", data.CommandTag.RowsAffected()))
	}

	logger.From(ctx).LogAttrs(ctx, slog.LevelDebug, "query", attrs...)
}
