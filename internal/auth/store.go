package auth

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/Mankeya/goops/internal/platform/audit"
)

// Store persists users and refresh tokens. Implemented by PgStore.
type Store interface {
	// CreateFirstUser inserts u only if no user exists, atomically;
	// otherwise it returns ErrRegistrationClosed.
	CreateFirstUser(ctx context.Context, u User) error
	GetUserByEmail(ctx context.Context, email string) (User, error)
	GetUserByID(ctx context.Context, id uuid.UUID) (User, error)

	CreateRefreshToken(ctx context.Context, t RefreshToken) error
	// ConsumeRefreshToken atomically revokes the token with this hash if it
	// is active at now and returns it. Unknown hash: ErrNotFound. Known but
	// revoked or expired: the token and ErrTokenUnusable.
	ConsumeRefreshToken(ctx context.Context, hash []byte, now time.Time) (RefreshToken, error)
	// RevokeFamily revokes every active token of the family.
	RevokeFamily(ctx context.Context, familyID uuid.UUID, now time.Time) error
}

// Auditor records security events.
type Auditor interface {
	Record(ctx context.Context, e audit.Event) error
}
