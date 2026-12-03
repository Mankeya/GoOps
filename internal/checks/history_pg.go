package checks

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// Results reads raw results through the primary key (check_id, ts); the
// range prunes partitions.
func (s *PgStore) Results(ctx context.Context, checkID uuid.UUID, from, to time.Time, limit int) ([]Result, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT ts, outcome, reason, latency_ms, rtt_min_ms, rtt_max_ms, jitter_ms, loss_pct,
		       host(resolved_ip), dns_stale, http_status, tls_cert_expires_at
		FROM check_results
		WHERE check_id = $1 AND ts >= $2 AND ts < $3
		ORDER BY ts DESC
		LIMIT $4`, checkID, from, to, limit)
	if err != nil {
		return nil, fmt.Errorf("list results: %w", err)
	}
	out, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (Result, error) {
		var x Result
		err := r.Scan(&x.At, &x.Outcome, &x.Reason, &x.LatencyMs, &x.RTTMinMs, &x.RTTMaxMs, &x.JitterMs, &x.LossPct,
			&x.ResolvedIP, &x.DNSStale, &x.HTTPStatus, &x.TLSCertExpiresAt)
		x.At = x.At.UTC()
		if x.TLSCertExpiresAt != nil {
			t := x.TLSCertExpiresAt.UTC()
			x.TLSCertExpiresAt = &t
		}
		return x, err
	})
	if err != nil {
		return nil, fmt.Errorf("list results: %w", err)
	}
	return out, nil
}

// Rollups reads hourly rows through the primary key (check_id, bucket).
func (s *PgStore) Rollups(ctx context.Context, checkID uuid.UUID, from, to time.Time) ([]Rollup, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT bucket, results, ok, fail, timeouts, errors,
		       latency_avg_ms, latency_min_ms, latency_max_ms, loss_avg_pct
		FROM check_results_hourly
		WHERE check_id = $1 AND bucket >= $2 AND bucket < $3
		ORDER BY bucket`, checkID, from, to)
	if err != nil {
		return nil, fmt.Errorf("list rollups: %w", err)
	}
	out, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (Rollup, error) {
		var x Rollup
		err := r.Scan(&x.Bucket, &x.Results, &x.OK, &x.Fail, &x.Timeouts, &x.Errors,
			&x.LatencyAvg, &x.LatencyMin, &x.LatencyMax, &x.LossAvgPct)
		x.Bucket = x.Bucket.UTC()
		return x, err
	})
	if err != nil {
		return nil, fmt.Errorf("list rollups: %w", err)
	}
	return out, nil
}

// Transitions reads idx_check_transitions_check_id_at backwards; (at, id)
// breaks ties so pages never skip or repeat a row.
func (s *PgStore) Transitions(ctx context.Context, checkID uuid.UUID, after HistoryCursor, limit int) ([]TransitionRecord, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, at, from_status, to_status, reason
		FROM check_transitions
		WHERE check_id = $1 AND ($2::timestamptz IS NULL OR (at, id) < ($2, $3))
		ORDER BY at DESC, id DESC
		LIMIT $4`, checkID, nullTime(after.At), after.ID, limit)
	if err != nil {
		return nil, fmt.Errorf("list transitions: %w", err)
	}
	out, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (TransitionRecord, error) {
		var x TransitionRecord
		err := r.Scan(&x.ID, &x.At, &x.From, &x.To, &x.Reason)
		x.At = x.At.UTC()
		return x, err
	})
	if err != nil {
		return nil, fmt.Errorf("list transitions: %w", err)
	}
	return out, nil
}

func nullTime(t time.Time) *time.Time {
	if t.IsZero() {
		return nil
	}
	return &t
}
