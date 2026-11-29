// Package networks owns the networks (sites) that scope device identity (ADR 0013).
package networks

import (
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/Mankeya/goops/internal/platform/validation"
)

// DefaultID is the well-known id of the network seeded by migration 0001.
var DefaultID = uuid.MustParse("00000000-0000-7000-8000-000000000001")

// Domain errors. The HTTP layer maps them to problem responses (404, 409).
var (
	// ErrNotFound is returned when no network has the requested id.
	ErrNotFound = errors.New("network not found")
	// ErrNameConflict is returned when another network already uses the name.
	ErrNameConflict = errors.New("network name already exists")
)

// Network is a monitored location (HQ, branch).
type Network struct {
	ID          uuid.UUID
	Name        string
	Description string
	CreatedAt   time.Time
}

// CreateInput is the data needed to create a network.
type CreateInput struct {
	Name        string
	Description string
}

// Normalize trims surrounding whitespace.
func (in CreateInput) Normalize() CreateInput {
	in.Name = strings.TrimSpace(in.Name)
	in.Description = strings.TrimSpace(in.Description)
	return in
}

// Validate checks lengths (mirrors the OpenAPI schema and table constraints).
func (in CreateInput) Validate() error {
	var errs validation.Errors
	if n := utf8.RuneCountInString(in.Name); n < 1 || n > 100 {
		errs.Add("name", "name.length", "name must have 1 to 100 characters")
	}
	if utf8.RuneCountInString(in.Description) > 500 {
		errs.Add("description", "description.length", "description must have at most 500 characters")
	}
	return errs.Err()
}
