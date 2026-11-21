package controllers

import (
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgconn"

	"https-anubis/logger"
)

// writeJSON writes a Go value as a JSON response with the given status code.
func writeJSON(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(data)
}

// readJSON decodes the request body into dst.
// It rejects unknown fields and extra data after the object.
func readJSON(r *http.Request, dst any) error {
	if r.Body == nil {
		return errors.New("empty body")
	}

	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()

	if err := dec.Decode(dst); err != nil {
		return err
	}

	if dec.More() {
		return errors.New("body must contain a single JSON object")
	}
	return nil
}

// parseID extracts the {id} path variable and converts it to an int.
func parseID(r *http.Request) (int, error) {
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil || id <= 0 {
		return 0, errors.New("invalid id")
	}
	return id, nil
}

// internalError logs the real cause with the request-scoped logger (so the
// line carries the request_id) and answers with a generic 500,
// so no database details leak to the client.
func internalError(w http.ResponseWriter, r *http.Request, op string, err error) {
	logger.From(r.Context()).Error(op+" failed", slog.Any("error", err))
	writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal server error"})
}

// isUniqueViolation reports whether err is a PostgreSQL unique_violation (23505).
// constraint names which unique index fired (products_code_key /
// products_name_lower_key), so the API can answer 409 with the right message.
func isUniqueViolation(err error) (constraint string, ok bool) {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return pgErr.ConstraintName, true
	}
	return "", false
}

// conflictMessage translates a violated unique constraint into a 409 body.
func conflictMessage(constraint string) string {
	if constraint == "products_name_lower_key" {
		return "name already exists"
	}
	return "code already exists"
}

// isForeignKeyViolation reports whether err is a PostgreSQL foreign_key_violation
// (23503), used to answer 409 when a product still has sale items referencing it.
func isForeignKeyViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23503"
}

// Query parameter validation -------------------------------------------------

var (
	// dateRe matches "YYYY-MM-DD" (a calendar date, as sent by the UI).
	dateRe = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)
	// timeRe matches "HH:MM" in 24h format (as sent by <input type="time">).
	timeRe = regexp.MustCompile(`^([01]\d|2[0-3]):[0-5]\d$`)
)

// parseDateParam validates a YYYY-MM-DD query value. It returns the value
// unchanged (so it can be bound as a $n::date) and a message for a 400.
func parseDateParam(name, value string) string {
	if !dateRe.MatchString(value) {
		return name + " must be a date in YYYY-MM-DD format"
	}
	if _, err := time.Parse("2006-01-02", value); err != nil {
		return name + " must be a valid calendar date"
	}
	return ""
}

// parseTimeParam validates an HH:MM query value (24h).
func parseTimeParam(name, value string) string {
	if !timeRe.MatchString(value) {
		return name + " must be a time in HH:MM format"
	}
	return ""
}

// parseLimitOffset reads ?limit= and ?offset= with bounds:
// limit 1..100 (default 10), offset >= 0 (default 0).
func parseLimitOffset(r *http.Request) (limit, offset int, msg string) {
	limit, offset = 10, 0

	if v := r.URL.Query().Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > 100 {
			return 0, 0, "limit must be an integer between 1 and 100"
		}
		limit = n
	}
	if v := r.URL.Query().Get("offset"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 0 {
			return 0, 0, "offset must be a non-negative integer"
		}
		offset = n
	}
	return limit, offset, ""
}

// salesFilter holds the validated date/time filter of a sales query.
// from/to are YYYY-MM-DD bounds (inclusive) and timeFrom/timeTo are HH:MM.
type salesFilter struct {
	from, to         string
	timeFrom, timeTo string
}

// parseSalesFilter validates ?from=&to=&timeFrom=&timeTo= on a request.
// date and time must come in pairs; a msg != "" means answer 400.
func parseSalesFilter(r *http.Request) (salesFilter, string) {
	q := r.URL.Query()
	var f salesFilter

	from, to := q.Get("from"), q.Get("to")
	if (from == "") != (to == "") {
		return f, "from and to must be sent together"
	}
	if from != "" {
		if msg := parseDateParam("from", from); msg != "" {
			return f, msg
		}
		if msg := parseDateParam("to", to); msg != "" {
			return f, msg
		}
		if from > to {
			return f, "from must not be after to"
		}
		f.from, f.to = from, to
	}

	timeFrom, timeTo := q.Get("timeFrom"), q.Get("timeTo")
	if (timeFrom == "") != (timeTo == "") {
		return f, "timeFrom and timeTo must be sent together"
	}
	if timeFrom != "" {
		if msg := parseTimeParam("timeFrom", timeFrom); msg != "" {
			return f, msg
		}
		if msg := parseTimeParam("timeTo", timeTo); msg != "" {
			return f, msg
		}
		if timeFrom > timeTo {
			return f, "timeFrom must not be after timeTo"
		}
		f.timeFrom, f.timeTo = timeFrom, timeTo
	}
	return f, ""
}

// conditions builds the shared WHERE conditions for sales queries (every
// sales query aliases the table as s). It returns the conditions joined with
// AND ("" when no filter applies) and their arguments, so list, count, total
// and export all filter identically. Callers prepend " WHERE "/" AND ".
//
// sales.date is stored in UTC (the container runs with TZ=UTC) while
// from/to/timeFrom/timeTo arrive in local (Lima) time, so the timezone shift
// happens in SQL: the backend image is FROM scratch and has no tzdata, but
// PostgreSQL always does.
func (f salesFilter) conditions() (string, []any) {
	var (
		conds []string
		args  []any
	)
	if f.from != "" {
		// Lima day [from, to] → UTC half-open range [from 00:00, to+1 00:00).
		// NOTE: cast to timestamp (not date) before AT TIME ZONE: on a date,
		// PostgreSQL returns a naive timestamp shifted by the zone instead of
		// a timestamptz, which would misplace the range by hours.
		args = append(args, f.from, f.to)
		conds = append(conds, fmt.Sprintf(
			`s.date >= ($%d::timestamp AT TIME ZONE 'America/Lima') AT TIME ZONE 'UTC'
			AND s.date < (($%d::date + 1)::timestamp AT TIME ZONE 'America/Lima') AT TIME ZONE 'UTC'`,
			len(args)-1, len(args)))
	}
	if f.timeFrom != "" {
		args = append(args, f.timeFrom, f.timeTo)
		conds = append(conds, fmt.Sprintf(
			`(s.date AT TIME ZONE 'UTC' AT TIME ZONE 'America/Lima')::time
				BETWEEN $%d::time AND $%d::time`,
			len(args)-1, len(args)))
	}
	return strings.Join(conds, " AND "), args
}

// whereClause wraps conditions() with " WHERE " (or "" when unfiltered).
func (f salesFilter) whereClause() (string, []any) {
	cond, args := f.conditions()
	if cond == "" {
		return "", args
	}
	return " WHERE " + cond, args
}
