// Package httpx bundles the HTTP plumbing every handler needs: JSON in and
// out, path parameters, and the translation of an *apperr.Error into an
// HTTP response.
//
// It is the only package allowed to write a status code from an error, so
// handlers stay a thin wiring layer and the status mapping lives in one
// place. httpx knows net/http and apperr; it knows nothing about pgx or the
// domain rules.
package httpx

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strconv"

	"offline-first/internal/platform/apperr"
	"offline-first/internal/platform/logger"
)

// WriteJSON writes data as a JSON response with the given status code.
func WriteJSON(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(data)
}

// ReadJSON decodes the request body into dst and rejects unknown fields
// and extra data after the object. A failure comes back as a KindInvalid
// error already phrased for the client ("invalid JSON body: ..."), so
// callers only need to forward it to WriteError.
func ReadJSON(r *http.Request, dst any) error {
	if r.Body == nil {
		return apperr.Invalid("invalid JSON body: empty body")
	}

	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()

	if err := dec.Decode(dst); err != nil {
		return apperr.Invalid("invalid JSON body: " + err.Error())
	}
	if dec.More() {
		return apperr.Invalid("invalid JSON body: body must contain a single JSON object")
	}
	return nil
}

// PathID reads the {id} path variable and requires a positive integer.
// Anything else comes back as a KindInvalid error with the message the API
// documents ("id must be a positive integer").
func PathID(r *http.Request) (int, error) {
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil || id <= 0 {
		return 0, apperr.Invalid("id must be a positive integer")
	}
	return id, nil
}

// WriteError answers err according to its Kind:
//
//	KindInvalid  → 400 with err.Msg
//	KindUnauthorized → 401 with err.Msg
//	KindNotFound → 404 with err.Msg
//	KindConflict → 409 with err.Msg
//	anything else → 500 with a generic body, logging the real cause with the
//	                request-scoped logger (so the line carries request_id)
//
// Database details never reach the client: only the generic 500 is written.
func WriteError(w http.ResponseWriter, r *http.Request, err error) {
	appErr := &apperr.Error{}
	if !errors.As(err, &appErr) {
		// Defensive: a service should always return an *apperr.Error.
		logger.From(r.Context()).Error("request failed", slog.Any("error", err))
		WriteJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal server error"})
		return
	}

	if appErr.Kind == apperr.KindInternal {
		logger.From(r.Context()).Error(appErr.Op+" failed", slog.Any("error", appErr.Err))
		WriteJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal server error"})
		return
	}

	var status int
	switch appErr.Kind {
	case apperr.KindInvalid:
		status = http.StatusBadRequest
	case apperr.KindUnauthorized:
		status = http.StatusUnauthorized
	case apperr.KindNotFound:
		status = http.StatusNotFound
	case apperr.KindConflict:
		status = http.StatusConflict
	default:
		status = http.StatusInternalServerError
	}
	WriteJSON(w, status, map[string]string{"error": appErr.Msg})
}
