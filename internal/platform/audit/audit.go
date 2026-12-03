// Package audit writes the append-only audit log (actor, action, target,
// result, source IP). Events never contain secrets.
package audit

import (
	"context"
	"fmt"
	"net/netip"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Mankeya/goops/internal/platform/id"
	"github.com/Mankeya/goops/internal/platform/maintenance"
)

// Results.
const (
	ResultSuccess = "success"
	ResultFailure = "failure"
	ResultDenied  = "denied"
)

// Event is one audit record. ActorID is nil for anonymous actions.
type Event struct {
	ActorID    *uuid.UUID
	Action     string
	TargetType string
	TargetID   string
	Result     string
	SourceIP   netip.Addr
}

// PgLog stores events in the audit_events table.
type PgLog struct {
	pool *pgxpool.Pool
}

// NewPgLog returns a PostgreSQL audit log.
func NewPgLog(pool *pgxpool.Pool) *PgLog { return &PgLog{pool: pool} }

// Record inserts one event.
func (l *PgLog) Record(ctx context.Context, e Event) error {
	var ip *netip.Addr
	if e.SourceIP.IsValid() {
		ip = &e.SourceIP
	}
	_, err := l.pool.Exec(ctx, `
		INSERT INTO audit_events (id, actor_id, action, target_type, target_id, result, source_ip)
		VALUES ($1, $2, $3, $4, $5, $6, $7)`,
		id.New(), e.ActorID, e.Action, e.TargetType, e.TargetID, e.Result, ip)
	if err != nil {
		return fmt.Errorf("audit: record %s: %w", e.Action, err)
	}
	return nil
}

type ipKey struct{}

// WithSourceIP stores the client IP in ctx so services can audit it without
// depending on HTTP types.
func WithSourceIP(ctx context.Context, ip netip.Addr) context.Context {
	return context.WithValue(ctx, ipKey{}, ip)
}

// SourceIP returns the client IP stored by WithSourceIP (invalid if absent).
func SourceIP(ctx context.Context) netip.Addr {
	ip, _ := ctx.Value(ipKey{}).(netip.Addr)
	return ip
}

// Retention is how long audit events are kept (ADR 0014).
const Retention = 365 * 24 * time.Hour

// RegisterMaintenance adds the daily purge of audit events past retention (ADR 0008).
func RegisterMaintenance(r *maintenance.Runner) {
	r.Add(r.DeleteOlderThan("audit-events", "audit_events", "created_at", Retention))
}
