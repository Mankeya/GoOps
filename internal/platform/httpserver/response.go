// Package httpserver holds HTTP plumbing shared by all modules: JSON and
// RFC 9457 problem responses, request decoding, middleware and the server.
// It contains no business rules.
package httpserver

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime"
	"net/http"

	"github.com/Mankeya/goops/internal/platform/principal"
	"github.com/Mankeya/goops/internal/platform/validation"
)

// MaxBodyBytes caps every JSON request body.
const MaxBodyBytes = 1 << 20

// ErrBadBody is returned by DecodeJSON for malformed or oversized bodies.
var ErrBadBody = errors.New("malformed request body")

// Problem is an RFC 9457 problem document with the GoOps extensions
// (stable code, request id, field errors). Mirrors the OpenAPI Problem schema.
type Problem struct {
	Type      string       `json:"type"`
	Title     string       `json:"title"`
	Status    int          `json:"status"`
	Detail    string       `json:"detail"`
	Instance  string       `json:"instance,omitempty"`
	Code      string       `json:"code"`
	RequestID string       `json:"requestId"`
	Errors    []FieldError `json:"errors,omitempty"`
}

// FieldError mirrors the OpenAPI FieldError schema.
type FieldError struct {
	Field   string `json:"field"`
	Code    string `json:"code"`
	Message string `json:"message"`
}

// WriteJSON writes v as JSON with the given status.
func WriteJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// WriteProblem writes a problem document. detail must be safe for clients.
func WriteProblem(w http.ResponseWriter, r *http.Request, status int, code, detail string, fields validation.Errors) {
	p := Problem{
		Type:      "about:blank",
		Title:     http.StatusText(status),
		Status:    status,
		Detail:    detail,
		Instance:  r.URL.Path,
		Code:      code,
		RequestID: RequestIDFrom(r.Context()),
	}
	for _, f := range fields {
		p.Errors = append(p.Errors, FieldError(f))
	}
	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(p)
}

// WriteError maps errors shared by every module (authn/authz, validation,
// bad body) to problems. Anything else is logged and returned as 500
// without internals.
func WriteError(w http.ResponseWriter, r *http.Request, err error) {
	var verrs validation.Errors
	switch {
	case errors.As(err, &verrs):
		WriteProblem(w, r, http.StatusBadRequest, "validation.failed", "One or more fields are invalid.", verrs)
	case errors.Is(err, ErrBadBody):
		WriteProblem(w, r, http.StatusBadRequest, "request.malformed", "The request body is not valid JSON for this operation.", nil)
	case errors.Is(err, principal.ErrUnauthenticated):
		WriteProblem(w, r, http.StatusUnauthorized, "auth.unauthenticated", "Authentication is required.", nil)
	case errors.Is(err, principal.ErrForbidden):
		WriteProblem(w, r, http.StatusForbidden, "auth.forbidden", "You are not allowed to perform this action.", nil)
	default:
		slog.ErrorContext(r.Context(), "request failed", "request_id", RequestIDFrom(r.Context()),
			"method", r.Method, "path", r.URL.Path, "error", err)
		WriteProblem(w, r, http.StatusInternalServerError, "server.error", "An unexpected error occurred.", nil)
	}
}

// DecodeJSON decodes exactly one JSON object into dst, rejecting unknown
// fields and bodies over MaxBodyBytes. Errors wrap ErrBadBody.
//
// Requiring Content-Type application/json is CSRF defense in depth on top of
// SameSite=Strict cookies: HTML forms cannot send it without a CORS preflight.
func DecodeJSON(w http.ResponseWriter, r *http.Request, dst any) error {
	if mt, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || mt != "application/json" {
		return fmt.Errorf("%w: content type must be application/json", ErrBadBody)
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, MaxBodyBytes))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return fmt.Errorf("%w: %w", ErrBadBody, err)
	}
	if err := dec.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return fmt.Errorf("%w: trailing data", ErrBadBody)
	}
	return nil
}

// ParamError adapts errors from the generated parameter binding to a 400.
func ParamError(w http.ResponseWriter, r *http.Request, err error) {
	WriteProblem(w, r, http.StatusBadRequest, "request.invalid_parameter", err.Error(), nil)
}
