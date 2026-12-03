// Package maintenance runs periodic database upkeep registered by the
// modules that own the data: partition creation, rollups and retention
// (ADR 0008). Every run holds a PostgreSQL advisory lock for its task, so two
// overlapping processes (for example during a restart) never run the same
// task at the same time.
package maintenance

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Mankeya/goops/internal/platform/db"
	"github.com/Mankeya/goops/internal/platform/metrics"
)

// Task is one kind of upkeep. Run receives the current time from the
// runner's clock, so tests drive it with a fixed time.
type Task struct {
	Name  string
	Every time.Duration
	Run   func(ctx context.Context, now time.Time) error
}

// ErrUnknownTask is returned by RunNow for a name that was never added.
var ErrUnknownTask = errors.New("maintenance: unknown task")

// Run results (label values).
const (
	resultOK      = "ok"
	resultError   = "error"
	resultSkipped = "skipped" // another process holds the task lock
)

// Runner runs tasks on schedule in one goroutine.
type Runner struct {
	pool    *pgxpool.Pool
	now     func() time.Time
	logger  *slog.Logger
	tasks   []Task
	next    map[string]time.Time
	runs    metrics.CounterVec
	success metrics.GaugeVec
	removed metrics.CounterVec
}

// New returns a runner without tasks.
func New(pool *pgxpool.Pool, reg *metrics.Registry, logger *slog.Logger, now func() time.Time) *Runner {
	return &Runner{
		pool: pool, now: now, logger: logger, next: map[string]time.Time{},
		runs: reg.NewCounterVec("goops_maintenance_runs_total",
			"Maintenance task runs by task and result (ok, error, skipped).", "task", "result"),
		success: reg.NewGaugeVec("goops_maintenance_last_success_timestamp_seconds",
			"Unix time of the last successful run of each maintenance task.", "task"),
		removed: reg.NewCounterVec("goops_retention_rows_removed_total",
			"Rows removed by retention (dropped partitions count their planner estimate).", "table"),
	}
}

// Add registers a task. It is not safe to call while Run is active.
func (r *Runner) Add(t Task) { r.tasks = append(r.tasks, t) }

// Removed records rows removed from table by retention.
func (r *Runner) Removed(table string, n int64) {
	if n > 0 {
		r.removed.Add(float64(n), table)
	}
}

// DeleteOlderThan returns a daily task that deletes the rows of table whose
// column is older than keep, in batches (ADR 0008 small tables).
func (r *Runner) DeleteOlderThan(name, table, column string, keep time.Duration) Task {
	return Task{Name: name, Every: 24 * time.Hour, Run: func(ctx context.Context, now time.Time) error {
		n, err := db.DeleteBatched(ctx, r.pool, table, column, now.Add(-keep))
		r.Removed(table, n)
		return err
	}}
}

// RunNow runs one task immediately under its lock. A task whose lock is held
// elsewhere is skipped without error.
func (r *Runner) RunNow(ctx context.Context, name string) error {
	for _, t := range r.tasks {
		if t.Name == name {
			return r.runTask(ctx, t)
		}
	}
	return fmt.Errorf("%w: %s", ErrUnknownTask, name)
}

// Run runs every task once, then again whenever its interval has passed,
// checking on each tick, until ctx is cancelled. Errors are logged and
// counted; a failing task is retried at its next interval.
func (r *Runner) Run(ctx context.Context, ticks <-chan time.Time) {
	for {
		now := r.now()
		for _, t := range r.tasks {
			if due, ok := r.next[t.Name]; ok && now.Before(due) {
				continue
			}
			r.next[t.Name] = now.Add(t.Every)
			if err := r.runTask(ctx, t); err != nil && ctx.Err() == nil {
				r.logger.ErrorContext(ctx, "maintenance task failed", "task", t.Name, "error", err)
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-ticks:
		}
	}
}

func (r *Runner) runTask(ctx context.Context, t Task) error {
	conn, err := r.pool.Acquire(ctx)
	if err != nil {
		r.runs.Inc(t.Name, resultError)
		return fmt.Errorf("maintenance %s: acquire: %w", t.Name, err)
	}
	defer conn.Release()
	// The key includes the schema, so isolated test schemas do not contend.
	const key = `hashtextextended('goops.maintenance.' || current_schema() || '.' || $1, 0)`
	var locked bool
	if err := conn.QueryRow(ctx, `SELECT pg_try_advisory_lock(`+key+`)`, t.Name).Scan(&locked); err != nil {
		r.runs.Inc(t.Name, resultError)
		return fmt.Errorf("maintenance %s: lock: %w", t.Name, err)
	}
	if !locked {
		r.runs.Inc(t.Name, resultSkipped)
		return nil
	}
	defer func() {
		_, _ = conn.Exec(context.WithoutCancel(ctx), `SELECT pg_advisory_unlock(`+key+`)`, t.Name)
	}()
	now := r.now().UTC()
	if err := t.Run(ctx, now); err != nil {
		r.runs.Inc(t.Name, resultError)
		return fmt.Errorf("maintenance %s: %w", t.Name, err)
	}
	r.runs.Inc(t.Name, resultOK)
	r.success.Set(float64(now.Unix()), t.Name)
	return nil
}
