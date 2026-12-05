// Package apperr defines the errors the application layers exchange.
//
// Every layer reports failure as an *Error carrying a Kind, so the HTTP
// layer can translate Kind into a status code without ever inspecting the
// underlying cause (which may contain SQL, pgconn codes or stack traces).
//
// The dependency direction is: handler → service → repository, and all
// three speak apperr. apperr itself imports nothing, so it sits at the
// bottom of the graph.
package apperr

import "errors"

// Kind classifies an error the way a transport layer cares about.
type Kind uint8

const (
	// KindInvalid: the caller sent something that does not satisfy the
	// contract of the endpoint. HTTP 400.
	KindInvalid Kind = iota
	// KindNotFound: the referenced entity does not exist. HTTP 404.
	KindNotFound
	// KindConflict: the request collides with the current state of the
	// data (unique name, existing report, foreign key). HTTP 409.
	KindConflict
	// KindUnauthorized: the request has no valid session. HTTP 401.
	KindUnauthorized
	// KindInternal: anything unexpected. HTTP 500. Its message is never
	// shown to the client; only the log carries the cause.
	KindInternal
)

// Error is the single error type the layers exchange.
//
// Msg is safe to serialize to the client. Err is the wrapped cause and is
// only meant for logs: Error() includes it, the JSON response never does.
type Error struct {
	Kind Kind
	Op   string // operation that failed, for the log ("create product")
	Msg  string // client-safe message
	Err  error  // internal cause, hidden from the client
}

// Error implements the error interface. For internal failures it includes
// the wrapped cause (so the log line is useful); otherwise it returns Msg.
func (e *Error) Error() string {
	if e.Err != nil {
		return e.Op + ": " + e.Err.Error()
	}
	return e.Msg
}

// Unwrap exposes the wrapped cause to errors.Is/errors.As.
func (e *Error) Unwrap() error { return e.Err }

// Invalid builds a KindInvalid error with a client-safe message.
func Invalid(msg string) *Error {
	return &Error{Kind: KindInvalid, Msg: msg}
}

// NotFound builds a KindNotFound error with a client-safe message.
func NotFound(msg string) *Error {
	return &Error{Kind: KindNotFound, Msg: msg}
}

// Conflict builds a KindConflict error with a client-safe message.
func Conflict(msg string) *Error {
	return &Error{Kind: KindConflict, Msg: msg}
}

// Unauthorized builds a KindUnauthorized error with a client-safe message.
func Unauthorized(msg string) *Error {
	return &Error{Kind: KindUnauthorized, Msg: msg}
}

// Internal builds a KindInternal error: op names the operation for the log
// and err is the cause kept away from the client.
func Internal(op string, err error) *Error {
	return &Error{Kind: KindInternal, Op: op, Msg: "internal server error", Err: err}
}

// KindOf classifies any error. A value that is not an *Error (a programming
// mistake, a swallowed dependency error) is treated as internal, which is
// the safe default: 500, generic message, cause only in the log.
func KindOf(err error) Kind {
	if e, ok := errors.AsType[*Error](err); ok {
		return e.Kind
	}
	return KindInternal
}
