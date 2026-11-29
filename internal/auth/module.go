package auth

import (
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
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
