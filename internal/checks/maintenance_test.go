//go:build integration

package checks

import (
	"context"
	"errors"
	"log/slog"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Mankeya/goops/internal/platform/db"
	"github.com/Mankeya/goops/internal/platform/db/dbtest"
	"github.com/Mankeya/goops/internal/platform/id"
	"github.com/Mankeya/goops/internal/platform/maintenance"
	"github.com/Mankeya/goops/internal/platform/metrics"
)

// maintenanceAt returns a runner whose clock reads *now.
func maintenanceAt(pool *pgxpool.Pool, now *time.Time) (*maintenance.Runner, *metrics.Registry) {
	reg := metrics.New("test")
	r := maintenance.New(pool, reg, slog.New(slog.DiscardHandler), func() time.Time { return *now })
	RegisterMaintenance(r, pool, reg)
	return r, reg
}

func insertResult(t *testing.T, pool *pgxpool.Pool, check uuid.UUID, ts time.Time, outcome string, latency float64) {
	t.Helper()
	if _, err := pool.Exec(context.Background(),
		`INSERT INTO check_results (check_id, ts, outcome, latency_ms) VALUES ($1, $2, $3, $4)`,
		check, ts, outcome, latency); err != nil {
		t.Fatalf("insert result at %s: %v", ts, err)
	}
}

type hourly struct {
	results, ok, fail int
	avg               float64
}

func readHourly(t *testing.T, pool *pgxpool.Pool, check uuid.UUID, bucket time.Time) (hourly, bool) {
	t.Helper()
	var h hourly
	err := pool.QueryRow(context.Background(),
		`SELECT results, ok, fail, latency_avg_ms FROM check_results_hourly WHERE check_id = $1 AND bucket = $2`,
		check, bucket).Scan(&h.results, &h.ok, &h.fail, &h.avg)
	if err != nil {
		return hourly{}, false
	}
	return h, true
}

func TestMaintenance_PartitionsReadinessAndRetention(t *testing.T) {
	t.Parallel()
	pool := dbtest.New(t)
	ctx := context.Background()
	now := time.Date(2026, 12, 31, 22, 0, 0, 0, time.UTC)
	r, reg := maintenanceAt(pool, &now)

	if err := Ready(ctx, pool, now); !errors.Is(err, ErrPartitionsMissing) {
		t.Fatalf("Ready before maintenance = %v, want ErrPartitionsMissing", err)
	}
	if err := r.RunNow(ctx, TaskPartitions); err != nil {
		t.Fatal(err)
	}
	if err := Ready(ctx, pool, now); err != nil {
		t.Fatalf("Ready after partitions = %v", err)
	}
	// Today + 7 days ahead (crossing the year); rollups from the oldest kept raw month to 2 months ahead.
	for table, want := range map[string]float64{"check_results": 8, "check_results_hourly": 3} {
		if got, _ := reg.Value("goops_partitions_ahead", map[string]string{"table": table}); got != want {
			t.Errorf("partitions ahead %s = %v, want %v", table, got, want)
		}
	}
	ok, err := db.HasPartitions(ctx, pool, rollupsTable, now.Add(-RawRetention), time.Date(2027, 2, 1, 0, 0, 0, 0, time.UTC))
	if err != nil || !ok {
		t.Fatalf("rollup partitions cover kept raw data and 2 months ahead: %v %v", ok, err)
	}

	// 15 days later, the first raw partitions are past retention.
	check := id.New()
	insertResult(t, pool, check, now, "ok", 1)
	now = now.Add(15 * 24 * time.Hour)
	if err := r.RunNow(ctx, TaskPartitions); err != nil {
		t.Fatal(err)
	}
	if err := r.RunNow(ctx, TaskRetention); err != nil {
		t.Fatal(err)
	}
	if ok, _ := db.HasPartitions(ctx, pool, resultsTable, now.Add(-15*24*time.Hour)); ok {
		t.Fatal("the 15-day-old raw partition was not dropped")
	}
	if ok, _ := db.HasPartitions(ctx, pool, resultsTable, now.Add(-13*24*time.Hour)); !ok {
		t.Fatal("a 13-day-old raw partition was dropped")
	}
	if ok, _ := db.HasPartitions(ctx, pool, rollupsTable, time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)); !ok {
		t.Fatal("a rollup month inside 400 days was dropped")
	}
}

func TestMaintenance_RollupsAreIdempotentAndAbsorbLateResults(t *testing.T) {
	t.Parallel()
	pool := dbtest.New(t)
	ctx := context.Background()
	now := time.Date(2026, 12, 2, 10, 5, 0, 0, time.UTC)
	r, reg := maintenanceAt(pool, &now)
	if err := r.RunNow(ctx, TaskPartitions); err != nil {
		t.Fatal(err)
	}
	check := id.New()
	h9 := time.Date(2026, 12, 2, 9, 0, 0, 0, time.UTC)
	insertResult(t, pool, check, h9.Add(time.Minute), "ok", 10)
	insertResult(t, pool, check, h9.Add(2*time.Minute), "ok", 20)
	insertResult(t, pool, check, h9.Add(3*time.Minute), "fail", 0)
	insertResult(t, pool, check, h9.Add(65*time.Minute), "ok", 5) // open hour: not rolled up yet

	if err := r.RunNow(ctx, TaskRollups); err != nil {
		t.Fatal(err)
	}
	want := hourly{results: 3, ok: 2, fail: 1, avg: 10}
	if got, ok := readHourly(t, pool, check, h9); !ok || got != want {
		t.Fatalf("09:00 rollup = %+v, %v; want %+v", got, ok, want)
	}
	if _, ok := readHourly(t, pool, check, h9.Add(time.Hour)); ok {
		t.Fatal("the open 10:00 hour was rolled up")
	}
	if got, _ := reg.Value("goops_rollup_lag_seconds", nil); got != (5 * time.Minute).Seconds() {
		t.Fatalf("rollup lag = %v, want 300", got)
	}

	// Re-running in the same hour changes nothing.
	if err := r.RunNow(ctx, TaskRollups); err != nil {
		t.Fatal(err)
	}
	if got, _ := readHourly(t, pool, check, h9); got != want {
		t.Fatalf("09:00 after re-run = %+v, want %+v", got, want)
	}

	// A late 09:xx result arrives; when 10:00 closes, 09:00 is re-done once.
	insertResult(t, pool, check, h9.Add(59*time.Minute), "ok", 30)
	now = time.Date(2026, 12, 2, 11, 1, 0, 0, time.UTC)
	if err := r.RunNow(ctx, TaskRollups); err != nil {
		t.Fatal(err)
	}
	if got, _ := readHourly(t, pool, check, h9); got.results != 4 || got.ok != 3 {
		t.Fatalf("09:00 after late result = %+v, want 4 results / 3 ok", got)
	}
	if got, ok := readHourly(t, pool, check, h9.Add(time.Hour)); !ok || got.results != 1 {
		t.Fatalf("10:00 rollup = %+v, %v; want 1 result", got, ok)
	}
}
