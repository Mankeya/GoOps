//go:build integration

package maintenance_test

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Mankeya/goops/internal/platform/db"
	"github.com/Mankeya/goops/internal/platform/db/dbtest"
	"github.com/Mankeya/goops/internal/platform/maintenance"
	"github.com/Mankeya/goops/internal/platform/metrics"
)

// clock is a settable time source.
type clock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *clock) Now() time.Time { c.mu.Lock(); defer c.mu.Unlock(); return c.t }
func (c *clock) Set(t time.Time) {
	c.mu.Lock()
	c.t = t
	c.mu.Unlock()
}

func TestRunner_RunsTasksWhenDue(t *testing.T) {
	t.Parallel()
	pool := dbtest.New(t)
	reg := metrics.New("test")
	start := time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)
	clk := &clock{t: start}
	r := maintenance.New(pool, reg, slog.New(slog.DiscardHandler), clk.Now)

	ran := make(chan string, 10)
	r.Add(maintenance.Task{Name: "fast", Every: time.Minute, Run: func(_ context.Context, now time.Time) error {
		ran <- "fast@" + now.Format("15:04")
		return nil
	}})
	r.Add(maintenance.Task{Name: "broken", Every: time.Hour, Run: func(context.Context, time.Time) error {
		ran <- "broken"
		return errors.New("boom")
	}})

	ctx, cancel := context.WithCancel(context.Background())
	ticks := make(chan time.Time)
	done := make(chan struct{})
	go func() { r.Run(ctx, ticks); close(done) }()

	expect := func(want ...string) {
		t.Helper()
		for _, w := range want {
			select {
			case got := <-ran:
				if got != w {
					t.Fatalf("ran %q, want %q", got, w)
				}
			case <-time.After(5 * time.Second):
				t.Fatalf("task %q did not run", w)
			}
		}
	}
	expect("fast@10:00", "broken") // every task runs at start
	clk.Set(start.Add(30 * time.Second))
	ticks <- time.Time{} // nothing due
	clk.Set(start.Add(time.Minute))
	ticks <- time.Time{}
	expect("fast@10:01")
	cancel()
	<-done

	for labels, want := range map[[2]string]float64{{"fast", "ok"}: 2, {"broken", "error"}: 1} {
		if got, _ := reg.Value("goops_maintenance_runs_total", map[string]string{"task": labels[0], "result": labels[1]}); got != want {
			t.Errorf("runs{%v} = %v, want %v", labels, got, want)
		}
	}
	if got, _ := reg.Value("goops_maintenance_last_success_timestamp_seconds", map[string]string{"task": "fast"}); got != float64(start.Add(time.Minute).Unix()) {
		t.Errorf("last success = %v", got)
	}
	if _, ok := reg.Value("goops_maintenance_last_success_timestamp_seconds", map[string]string{"task": "broken"}); ok {
		t.Error("a failing task has a last-success timestamp")
	}
}

func TestRunner_SkipsTaskLockedElsewhere(t *testing.T) {
	t.Parallel()
	pool := dbtest.New(t)
	ctx := context.Background()
	reg := metrics.New("test")
	r := maintenance.New(pool, reg, slog.New(slog.DiscardHandler), time.Now)
	ran := false
	r.Add(maintenance.Task{Name: "solo", Every: time.Hour, Run: func(context.Context, time.Time) error { ran = true; return nil }})

	// Another process holds the lock of the task.
	other, err := pool.Acquire(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer other.Release()
	var locked bool
	if err := other.QueryRow(ctx, `SELECT pg_try_advisory_lock(hashtextextended('goops.maintenance.' || current_schema() || '.solo', 0))`).Scan(&locked); err != nil || !locked {
		t.Fatalf("take lock: %v %v", locked, err)
	}
	if err := r.RunNow(ctx, "solo"); err != nil || ran {
		t.Fatalf("RunNow while locked = %v, ran %v; want skipped", err, ran)
	}
	if got, _ := reg.Value("goops_maintenance_runs_total", map[string]string{"task": "solo", "result": "skipped"}); got != 1 {
		t.Fatalf("skipped runs = %v, want 1", got)
	}
	if _, err := other.Exec(ctx, `SELECT pg_advisory_unlock_all()`); err != nil {
		t.Fatal(err)
	}
	if err := r.RunNow(ctx, "solo"); err != nil || !ran {
		t.Fatalf("RunNow after unlock = %v, ran %v; want run", err, ran)
	}
	if err := r.RunNow(ctx, "missing"); !errors.Is(err, maintenance.ErrUnknownTask) {
		t.Fatalf("RunNow(missing) = %v, want ErrUnknownTask", err)
	}
}

func TestRunner_DeleteOlderThan(t *testing.T) {
	t.Parallel()
	pool := dbtest.New(t)
	ctx := context.Background()
	reg := metrics.New("test")
	now := time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC)
	r := maintenance.New(pool, reg, slog.New(slog.DiscardHandler), func() time.Time { return now })
	if _, err := pool.Exec(ctx, `CREATE TABLE things (id int PRIMARY KEY, at timestamptz NOT NULL);
		INSERT INTO things VALUES (1, '2026-11-01T00:00:00Z'), (2, '2026-11-30T00:00:00Z')`); err != nil {
		t.Fatal(err)
	}
	r.Add(r.DeleteOlderThan("things", "things", "at", 7*24*time.Hour))
	if err := r.RunNow(ctx, "things"); err != nil {
		t.Fatal(err)
	}
	var ids []int
	rows, _ := pool.Query(ctx, `SELECT id FROM things`)
	ids, err := pgx.CollectRows(rows, pgx.RowTo[int])
	if err != nil || len(ids) != 1 || ids[0] != 2 {
		t.Fatalf("rows left = %v, %v; want [2]", ids, err)
	}
	if got, _ := reg.Value("goops_retention_rows_removed_total", map[string]string{"table": "things"}); got != 1 {
		t.Fatalf("rows removed metric = %v, want 1", got)
	}
}

func TestWatermark_RoundTrip(t *testing.T) {
	t.Parallel()
	pool := dbtest.New(t)
	ctx := context.Background()
	w := time.Date(2026, 12, 2, 9, 0, 0, 0, time.UTC)
	err := db.InTx(ctx, pool, func(tx pgx.Tx) error {
		if _, ok, err := maintenance.Watermark(ctx, tx, "rollup"); err != nil || ok {
			t.Fatalf("Watermark before set = %v, %v", ok, err)
		}
		if err := maintenance.SetWatermark(ctx, tx, "rollup", w); err != nil {
			return err
		}
		if err := maintenance.SetWatermark(ctx, tx, "rollup", w.Add(time.Hour)); err != nil {
			return err
		}
		got, ok, err := maintenance.Watermark(ctx, tx, "rollup")
		if err != nil || !ok || !got.Equal(w.Add(time.Hour)) {
			t.Fatalf("Watermark = %v, %v, %v", got, ok, err)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
