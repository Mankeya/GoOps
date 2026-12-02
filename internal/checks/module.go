package checks

import (
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// New wires the checks module on PostgreSQL and returns its HTTP handler.
func New(pool *pgxpool.Pool, devices Devices, policy TargetPolicy, auditor Auditor, now func() time.Time) *Handler {
	return NewHandler(NewService(NewPgStore(pool), devices, policy, auditor, now))
}
