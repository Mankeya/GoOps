package checks

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Mankeya/goops/internal/platform/db"
	"github.com/Mankeya/goops/internal/platform/maintenance"
	"github.com/Mankeya/goops/internal/platform/metrics"
)

// Time-series tables of check results (ADR 0008).
var (
	resultsTable = db.RangeTable{Parent: "check_results", Period: db.Daily}
	rollupsTable = db.RangeTable{Parent: "check_results_hourly", Period: db.Monthly}
)

// Maintenance task names; TaskPartitions also runs once at startup, before
// the engine (ADR 0008).
const (
	TaskPartitions = "check-partitions"
	TaskRollups    = "check-rollups"
	TaskRetention  = "check-retention"
)

// Retention and look-ahead (ADR 0008/0014), named defaults in code.
const (
	RawRetention    = 14 * 24 * time.Hour
	RollupRetention = 400 * 24 * time.Hour
	daysAhead       = 7
	monthsAhead     = 2
	// maxRollupHours bounds one rollup run; a backlog is caught up over runs.
	maxRollupHours = 48
)

// ErrPartitionsMissing is returned by Ready while today's or tomorrow's
// results partition is missing.
var ErrPartitionsMissing = errors.New("check results partitions for today and tomorrow are missing")

// maintainer holds the checks tasks and their metrics.
type maintainer struct {
	pool   *pgxpool.Pool
	runner *maintenance.Runner
	ahead  metrics.GaugeVec
	lag    metrics.Gauge
}

// RegisterMaintenance adds the checks tasks to r: partitions hourly, rollups
// every 5 minutes, retention daily.
func RegisterMaintenance(r *maintenance.Runner, pool *pgxpool.Pool, reg *metrics.Registry) {
	m := &maintainer{
		pool: pool, runner: r,
		ahead: reg.NewGaugeVec("goops_partitions_ahead",
			"Partitions that exist from the current one onwards, by table.", "table"),
		lag: reg.NewGauge("goops_rollup_lag_seconds",
			"Time between now and the end of the last hour rolled up."),
	}
	r.Add(maintenance.Task{Name: TaskPartitions, Every: time.Hour, Run: m.partitions})
	r.Add(maintenance.Task{Name: TaskRollups, Every: 5 * time.Minute, Run: m.rollups})
	r.Add(maintenance.Task{Name: TaskRetention, Every: 24 * time.Hour, Run: m.retention})
}

// partitions creates today's and the next 7 daily result partitions, and the
// monthly rollup partitions from the oldest raw month still kept to 2 months
// ahead (so a rollup of any retained hour has a partition).
func (m *maintainer) partitions(ctx context.Context, now time.Time) error {
	if _, err := db.EnsurePartitions(ctx, m.pool, resultsTable, now, 1+daysAhead); err != nil {
		return err
	}
	first := rollupsTable.Start(now.Add(-RawRetention))
	months := 1 + monthsAhead
	for s := first; s.Before(rollupsTable.Start(now)); s = rollupsTable.Next(s) {
		months++
	}
	if _, err := db.EnsurePartitions(ctx, m.pool, rollupsTable, first, months); err != nil {
		return err
	}
	for _, rt := range []db.RangeTable{resultsTable, rollupsTable} {
		n, err := db.PartitionsFrom(ctx, m.pool, rt, now)
		if err != nil {
			return err
		}
		m.ahead.Set(float64(n), rt.Parent)
	}
	return nil
}

// retention drops raw partitions older than 14 days and rollup months older
// than 400 days.
func (m *maintainer) retention(ctx context.Context, now time.Time) error {
	for rt, keep := range map[db.RangeTable]time.Duration{resultsTable: RawRetention, rollupsTable: RollupRetention} {
		dropped, err := db.DropPartitionsBefore(ctx, m.pool, rt, now.Add(-keep))
		for _, d := range dropped {
			m.runner.Removed(rt.Parent, d.EstimatedRows)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// rollups upserts every closed hour after the watermark (the last hour
// processed), re-doing the watermark hour once to absorb late results. The
// upsert makes re-runs harmless.
func (m *maintainer) rollups(ctx context.Context, now time.Time) error {
	lastClosed := now.UTC().Truncate(time.Hour).Add(-time.Hour)
	var done time.Time
	err := db.InTx(ctx, m.pool, func(tx pgx.Tx) error {
		// One hour at the design limit is about a million rows.
		if _, err := tx.Exec(ctx, `SET LOCAL statement_timeout = '5min'`); err != nil {
			return err
		}
		wm, ok, err := maintenance.Watermark(ctx, tx, TaskRollups)
		if err != nil {
			return err
		}
		start := lastClosed.Add(-(maxRollupHours - 1) * time.Hour)
		if ok {
			if !wm.Before(lastClosed) {
				done = wm
				return nil
			}
			start = wm
		}
		end := start.Add((maxRollupHours - 1) * time.Hour)
		if end.After(lastClosed) {
			end = lastClosed
		}
		for h := start; !h.After(end); h = h.Add(time.Hour) {
			if err := rollupHour(ctx, tx, h); err != nil {
				return err
			}
		}
		done = end
		return maintenance.SetWatermark(ctx, tx, TaskRollups, end)
	})
	if err != nil {
		return err
	}
	m.lag.Set(now.Sub(done.Add(time.Hour)).Seconds())
	return nil
}

func rollupHour(ctx context.Context, tx pgx.Tx, hour time.Time) error {
	_, err := tx.Exec(ctx, `
		INSERT INTO check_results_hourly (check_id, bucket, results, ok, fail, timeouts, errors,
		                                  latency_avg_ms, latency_min_ms, latency_max_ms, loss_avg_pct)
		SELECT check_id, $1::timestamptz, count(*),
		       count(*) FILTER (WHERE outcome = 'ok'), count(*) FILTER (WHERE outcome = 'fail'),
		       count(*) FILTER (WHERE outcome = 'timeout'), count(*) FILTER (WHERE outcome = 'error'),
		       avg(latency_ms), min(latency_ms), max(latency_ms), avg(loss_pct)
		FROM check_results
		WHERE ts >= $1::timestamptz AND ts < $1::timestamptz + interval '1 hour'
		GROUP BY check_id
		ON CONFLICT (check_id, bucket) DO UPDATE SET
		    results = excluded.results, ok = excluded.ok, fail = excluded.fail,
		    timeouts = excluded.timeouts, errors = excluded.errors,
		    latency_avg_ms = excluded.latency_avg_ms, latency_min_ms = excluded.latency_min_ms,
		    latency_max_ms = excluded.latency_max_ms, loss_avg_pct = excluded.loss_avg_pct`, hour)
	if err != nil {
		return fmt.Errorf("rollup %s: %w", hour.Format(time.RFC3339), err)
	}
	return nil
}

// Ready returns ErrPartitionsMissing while the result partitions for today
// or tomorrow (UTC) are missing; /readyz reports not ready then (ADR 0008).
func Ready(ctx context.Context, pool *pgxpool.Pool, now time.Time) error {
	ok, err := db.HasPartitions(ctx, pool, resultsTable, now, now.Add(24*time.Hour))
	if err != nil {
		return err
	}
	if !ok {
		return ErrPartitionsMissing
	}
	return nil
}
