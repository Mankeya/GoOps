// Package auth implements user authentication (ADR 0007): bootstrap-only
// registration, bcrypt passwords, short-lived JWT access tokens and rotating
// refresh tokens with family revocation on reuse.
package auth

import (
	"errors"
	"fmt"
	"net/mail"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/Mankeya/goops/internal/platform/principal"
	"github.com/Mankeya/goops/internal/platform/validation"
)

var (
	// ErrInvalidCredentials is the single, uniform authentication failure
	// (no hint whether the e-mail exists or the token was reused).
	ErrInvalidCredentials = errors.New("invalid credentials")
	// ErrRegistrationClosed is returned once the first user exists.
	ErrRegistrationClosed = errors.New("registration is closed")
	// ErrNotFound is returned by the store for unknown users and tokens.
	ErrNotFound = errors.New("not found")
	// ErrTokenUnusable is returned by the store for a known refresh token
	// that is revoked or expired; the token is returned alongside it.
	ErrTokenUnusable = errors.New("refresh token unusable")
)

// RateLimitError means the caller must wait RetryAfter before retrying.
type RateLimitError struct {
	RetryAfter time.Duration
}

func (e *RateLimitError) Error() string {
	return fmt.Sprintf("rate limited, retry after %s", e.RetryAfter)
}

// User is an account. PasswordHash never leaves this package's transport.
type User struct {
	ID           uuid.UUID
	Email        string
	PasswordHash []byte
	Role         principal.Role
	CreatedAt    time.Time
}

// RefreshToken is the stored form of a refresh token (hash only).
type RefreshToken struct {
	ID        uuid.UUID
	UserID    uuid.UUID
	FamilyID  uuid.UUID
	Hash      []byte
	ExpiresAt time.Time
	RevokedAt *time.Time
	CreatedAt time.Time
}

// Session is the result of a login or refresh. Tokens go to cookies only.
type Session struct {
	User         User
	AccessToken  string
	RefreshToken string
}

// Credentials is the login or registration input.
type Credentials struct {
	Email    string
	Password string
}

const (
	minPasswordBytes = 12
	maxPasswordBytes = 72 // bcrypt ignores bytes beyond 72
	maxEmailBytes    = 254
)

// normalizeEmail lower-cases and trims an e-mail address.
func normalizeEmail(s string) string { return strings.ToLower(strings.TrimSpace(s)) }

// validateRegistration checks the e-mail format and password policy.
func (c Credentials) validateRegistration() error {
	var errs validation.Errors
	addr, err := mail.ParseAddress(c.Email)
	if err != nil || addr.Address != c.Email || addr.Name != "" || len(c.Email) > maxEmailBytes {
		errs.Add("email", "email.invalid", "email must be a valid e-mail address")
	}
	if n := len(c.Password); n < minPasswordBytes || n > maxPasswordBytes {
		errs.Add("password", "password.length", "password must have 12 to 72 bytes")
	}
	return errs.Err()
}
