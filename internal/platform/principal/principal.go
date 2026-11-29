// Package principal carries the authenticated caller through a request and
// holds the single authorization rule used by every service (deny by default).
package principal

import (
	"context"
	"errors"

	"github.com/google/uuid"
)

// Role of a user. Stored as text in the users table.
type Role string

// Known roles. Permissions per role are in the permissions matrix below.
const (
	// RoleAdmin may read and write every resource.
	RoleAdmin Role = "admin"
	// RoleUser has read-only access.
	RoleUser Role = "user"
)

// Valid reports whether r is a known role.
func (r Role) Valid() bool { return r == RoleAdmin || r == RoleUser }

// Action is what a caller wants to do with a resource.
type Action string

// Actions checked by Authorize.
const (
	// ActionRead covers get and list operations.
	ActionRead Action = "read"
	// ActionWrite covers create, update and delete operations.
	ActionWrite Action = "write"
)

// permissions is the role -> allowed actions matrix. Anything absent is denied.
var permissions = map[Role]map[Action]bool{
	RoleAdmin: {ActionRead: true, ActionWrite: true},
	RoleUser:  {ActionRead: true},
}

var (
	// ErrUnauthenticated means no valid principal is attached to the request.
	ErrUnauthenticated = errors.New("authentication required")
	// ErrForbidden means the principal may not perform the action.
	ErrForbidden = errors.New("not allowed")
)

// Principal is the authenticated caller.
type Principal struct {
	UserID uuid.UUID
	Email  string
	Role   Role
}

type ctxKey struct{}

// With returns a context carrying p.
func With(ctx context.Context, p Principal) context.Context {
	return context.WithValue(ctx, ctxKey{}, p)
}

// From returns the principal in ctx, if any.
func From(ctx context.Context) (Principal, bool) {
	p, ok := ctx.Value(ctxKey{}).(Principal)
	return p, ok
}

// Can reports whether role may perform action.
func Can(role Role, action Action) bool {
	return permissions[role][action]
}

// Authorize returns the caller when it may perform action, otherwise
// ErrUnauthenticated (no caller) or ErrForbidden.
func Authorize(ctx context.Context, action Action) (Principal, error) {
	p, ok := From(ctx)
	if !ok {
		return Principal{}, ErrUnauthenticated
	}
	if !Can(p.Role, action) {
		return p, ErrForbidden
	}
	return p, nil
}
