package networks

import (
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// New wires the networks module on PostgreSQL and returns its HTTP handler.
func New(pool *pgxpool.Pool, auditor Auditor, now func() time.Time) *Handler {
	return NewHandler(NewService(NewPgStore(pool), auditor, now))
}
