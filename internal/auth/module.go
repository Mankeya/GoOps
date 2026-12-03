package auth

import (
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Mankeya/goops/internal/platform/maintenance"
)

// Module exposes the HTTP handler and the token authenticator used by the
// authentication middleware.
type Module struct {
	Handler *Handler
	Service *Service
}

// New wires the auth module on PostgreSQL.
func New(pool *pgxpool.Pool, auditor Auditor, secret []byte, secureCookies bool, now func() time.Time) (Module, error) {
	svc, err := NewService(NewPgStore(pool), auditor, secret, Options{Now: now})
	if err != nil {
		return Module{}, fmt.Errorf("auth module: %w", err)
	}
	return Module{Handler: NewHandler(svc, secureCookies), Service: svc}, nil
}

// RefreshTokenRetention is how long a refresh token row is kept after it
// expires, for reuse detection (ADR 0014).
const RefreshTokenRetention = 7 * 24 * time.Hour

// RegisterMaintenance adds the daily purge of expired refresh tokens (ADR 0008).
func RegisterMaintenance(r *maintenance.Runner) {
	r.Add(r.DeleteOlderThan("refresh-tokens", "refresh_tokens", "expires_at", RefreshTokenRetention))
}
