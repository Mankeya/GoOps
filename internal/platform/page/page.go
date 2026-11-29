// Package page implements keyset pagination by UUIDv7 id: opaque cursors,
// limit defaults and caps (api-design skill, section 5).
package page

import (
	"encoding/base64"

	"github.com/google/uuid"

	"github.com/Mankeya/goops/internal/platform/validation"
)

// Page size limits (api-design skill: default 50, max 200, enforced server-side).
const (
	// DefaultLimit is used when the client sends no limit.
	DefaultLimit = 50
	// MaxLimit is the largest page a client may request.
	MaxLimit = 200
)

// Page is one page of items. NextCursor is nil on the last page.
type Page[T any] struct {
	Items      []T
	NextCursor *string
}

// Request is a validated page request: items with id > After, at most Limit.
type Request struct {
	After uuid.UUID
	Limit int
}

// Parse validates the optional limit and cursor query parameters.
func Parse(limit *int, cursor *string) (Request, error) {
	req := Request{Limit: DefaultLimit}
	var errs validation.Errors
	if limit != nil {
		if *limit < 1 || *limit > MaxLimit {
			errs.Add("limit", "limit.out_of_range", "limit must be between 1 and 200")
		} else {
			req.Limit = *limit
		}
	}
	if cursor != nil && *cursor != "" {
		after, err := decode(*cursor)
		if err != nil {
			errs.Add("cursor", "cursor.invalid", "cursor is not valid")
		} else {
			req.After = after
		}
	}
	return req, errs.Err()
}

// Build turns up to Limit+1 fetched rows into a page.
func Build[T any](rows []T, limit int, idOf func(T) uuid.UUID) Page[T] {
	p := Page[T]{Items: rows}
	if len(rows) > limit {
		p.Items = rows[:limit]
		c := encode(idOf(p.Items[limit-1]))
		p.NextCursor = &c
	}
	if p.Items == nil {
		p.Items = []T{}
	}
	return p
}

func encode(id uuid.UUID) string {
	return base64.RawURLEncoding.EncodeToString(id[:])
}

func decode(s string) (uuid.UUID, error) {
	b, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil {
		return uuid.Nil, err
	}
	return uuid.FromBytes(b)
}
