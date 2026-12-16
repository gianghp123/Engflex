package common

import (
	"errors"
	"net/http"
	"strings"

	"github.com/jackc/pgx/v5/pgconn"
	"gorm.io/gorm"
)

// AppError is the shared API error type. Status always uses a net/http
// status code constant (never a hardcoded integer) at the call site, e.g.
// common.NotFound(), common.BadRequest("name is required").
type AppError struct {
	Status  int
	Message string
	// Code is a wire-stable machine identifier (common.Code*). Optional:
	// legacy errors carry "". Humans read Message; the web switches on
	// Code (via Details) — never on message text.
	Code string
	// Details is the structured payload serialized into the envelope's
	// data field by Fail. nil keeps the legacy {message}-only body.
	Details any
	// cause is the underlying fault (a database error, usually) kept for logs
	// and Sentry only. The response envelope serialises Message, so internals
	// never reach a client — see Fail.
	cause error
}

// Error implements the error interface. When a cause is attached it is
// appended, because slog and Sentry render an error through Error(): the
// response stays the hidden Message, while the record names the real fault.
// Without this, a 500 from common.Internal() logs as "Internal Server Error"
// and the fault is undiagnosable.
func (e *AppError) Error() string {
	if e.cause != nil {
		return e.Message + ": " + e.cause.Error()
	}
	return e.Message
}

// Unwrap exposes the cause to errors.Is / errors.As chains (logs, tests).
func (e *AppError) Unwrap() error { return e.cause }

// withCause returns a copy of the error carrying cause for logs and Sentry.
// It is unexported on purpose: only error constructors that already know a
// real underlying fault (FromDBError) may attach one.
func (e *AppError) withCause(cause error) *AppError {
	c := *e
	c.cause = cause
	return &c
}

// WithCode returns a copy of the error carrying a machine-readable code.
// A copy, never a mutation: shared constructors stay safe to reuse.
func (e *AppError) WithCode(code string) *AppError {
	c := *e
	c.Code = code
	return &c
}

// WithDetails returns a copy of the error carrying a structured payload
// for the response envelope's data field. nil Details keeps the legacy
// body, so existing call sites are unchanged.
func (e *AppError) WithDetails(details any) *AppError {
	c := *e
	c.Details = details
	return &c
}

// New builds an *AppError for any HTTP status code. When msg is omitted or
// blank, the message defaults to http.StatusText(status).
func New(status int, msg ...string) *AppError {
	return &AppError{
		Status:  status,
		Message: firstNonBlankOrDefault(msg, defaultMessageFor(status)),
	}
}

// BadRequest creates a 400 error.
func BadRequest(msg ...string) *AppError {
	return New(http.StatusBadRequest, msg...)
}

// Unauthorized creates a 401 error.
func Unauthorized(msg ...string) *AppError {
	return New(http.StatusUnauthorized, msg...)
}

// Forbidden creates a 403 error.
func Forbidden(msg ...string) *AppError {
	return New(http.StatusForbidden, msg...)
}

// NotFound creates a 404 error.
func NotFound(msg ...string) *AppError {
	return New(http.StatusNotFound, msg...)
}

// Conflict creates a 409 error.
func Conflict(msg ...string) *AppError {
	return New(http.StatusConflict, msg...)
}

// UnprocessableEntity creates a 422 error.
func UnprocessableEntity(msg ...string) *AppError {
	return New(http.StatusUnprocessableEntity, msg...)
}

// TooManyRequests creates a 429 error.
func TooManyRequests(msg ...string) *AppError {
	return New(http.StatusTooManyRequests, msg...)
}

// Internal creates a 500 error.
func Internal(msg ...string) *AppError {
	return New(http.StatusInternalServerError, msg...)
}

// InvalidIDError reports a malformed ID for a named ID field.
// Repositories return it when a string ID cannot be parsed; FromDBError
// maps it to 400 so malformed IDs never reach the database.
type InvalidIDError struct {
	Name string // e.g. "id", "contentId", "attemptId"
}

func (e *InvalidIDError) Error() string {
	return "invalid " + e.Name
}

// FromDBError maps database errors to API errors: not found -> 404, unique
// violation (23505) -> 409, foreign-key violation (23503) -> 404, anything
// else -> 500 with the detail kept for logs/Sentry but hidden from the client.
func FromDBError(err error, resource string) *AppError {
	if err == nil {
		return nil
	}
	var idErr *InvalidIDError
	if errors.As(err, &idErr) {
		return BadRequest(idErr.Error())
	}
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return NotFound(resource + " not found")
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		switch pgErr.Code {
		case "23505":
			return Conflict(resource + " already exists")
		case "23503":
			return NotFound("referenced " + resource + " not found")
		}
	}
	return Internal().withCause(err)
}

func FromDeleteDBError(err error, resource string) *AppError {
	if err == nil {
		return nil
	}
	var pgErr *pgconn.PgError
	// 23503 is the foreign_key_violation code every PostgreSQL version uses
	// for a CASCADE/no-action conflict; PostgreSQL 18 reports a RESTRICT
	// conflict as 23001 (restrict_violation) instead — both mean the same
	// thing to a delete caller: the row is still referenced.
	if errors.As(err, &pgErr) && (pgErr.Code == "23503" || pgErr.Code == "23001") {
		return Conflict(resource + " is in use and cannot be deleted")
	}
	return FromDBError(err, resource)
}

// IsUniqueViolation reports a PostgreSQL unique violation (23505).
func IsUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}

// ServiceUnavailable creates a 503 error.
func ServiceUnavailable(msg ...string) *AppError {
	return New(http.StatusServiceUnavailable, msg...)
}

func defaultMessageFor(status int) string {
	if text := http.StatusText(status); text != "" {
		return text
	}
	return "Unknown error"
}

func firstNonBlankOrDefault(msgs []string, fallback string) string {
	for _, m := range msgs {
		if strings.TrimSpace(m) != "" {
			return m
		}
	}
	return fallback
}
