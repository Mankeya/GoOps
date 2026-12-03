//go:build integration

package db_test

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Mankeya/goops/internal/platform/db"
	"github.com/Mankeya/goops/internal/platform/db/dbtest"
)

func parent(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	if _, err := pool.Exec(context.Background(),
		`CREATE TABLE samples (id int NOT NULL, ts timestamptz NOT NULL, PRIMARY KEY (id, ts)) PARTITION BY RANGE (ts)`); err != nil {
		t.Fatal(err)
	}
}

func names(t *testing.T, pool *pgxpool.Pool) []string {
	t.Helper()
	rows, err := pool.Query(context.Background(), `
		SELECT c.relname FROM pg_inherits i JOIN pg_class c ON c.oid = i.inhrelid
		WHERE i.inhparent = 'samples'::regclass ORDER BY 1`)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			t.Fatal(err)
		}
		out = append(out, n)
	}
	return out
}

func TestPartitions_DailyAcrossMonthBoundary(t *testing.T) {
	t.Parallel()
	pool := dbtest.New(t)
	parent(t, pool)
	ctx := context.Background()
	rt := db.RangeTable{Parent: "samples", Period: db.Daily}
	from := time.Date(2026, 11, 29, 23, 30, 0, 0, time.UTC)

	created, err := db.EnsurePartitions(ctx, pool, rt, from, 4)
	if err != nil || created != 4 {
		t.Fatalf("EnsurePartitions = %d, %v; want 4", created, err)
	}
	want := []string{"samples_p20261129", "samples_p20261130", "samples_p20261201", "samples_p20261202"}
	if got := names(t, pool); !slices.Equal(got, want) {
		t.Fatalf("partitions = %v, want %v", got, want)
	}
	// Idempotent: a re-run creates only the missing tail.
	if created, err := db.EnsurePartitions(ctx, pool, rt, from.AddDate(0, 0, 1), 4); err != nil || created != 1 {
		t.Fatalf("second EnsurePartitions = %d, %v; want 1", created, err)
	}
	// Rows land by UTC day; a row outside every partition fails (no default).
	if _, err := pool.Exec(ctx, `INSERT INTO samples VALUES (1, '2026-11-30T23:59:59Z'), (1, '2026-12-01T00:00:00Z')`); err != nil {
		t.Fatalf("insert inside partitions: %v", err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO samples VALUES (1, '2027-01-01T00:00:00Z')`); err == nil {
		t.Fatal("insert outside partitions succeeded; want an error")
	}
	if n, err := db.PartitionsFrom(ctx, pool, rt, time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)); err != nil || n != 3 {
		t.Fatalf("PartitionsFrom = %d, %v; want 3", n, err)
	}
	ok, err := db.HasPartitions(ctx, pool, rt, time.Date(2026, 12, 2, 1, 0, 0, 0, time.UTC), time.Date(2026, 12, 3, 0, 0, 0, 0, time.UTC))
	if err != nil || !ok {
		t.Fatalf("HasPartitions(12-02, 12-03) = %v, %v; want true", ok, err)
	}
	if ok, _ := db.HasPartitions(ctx, pool, rt, time.Date(2026, 12, 4, 0, 0, 0, 0, time.UTC)); ok {
		t.Fatal("HasPartitions(12-04) = true; want false")
	}

	// Bounded range scans prune to the partitions they touch.
	rows, err := pool.Query(ctx, `EXPLAIN (COSTS OFF) SELECT count(*) FROM samples
		WHERE ts >= '2026-11-30T00:00:00Z' AND ts < '2026-12-01T00:00:00Z'`)
	if err != nil {
		t.Fatal(err)
	}
	var text string
	for rows.Next() {
		var line string
		_ = rows.Scan(&line)
		text += line + "\n"
	}
	for name, want := range map[string]bool{"samples_p20261130": true, "samples_p20261129": false, "samples_p20261201": false} {
		if got := strings.Contains(text, name); got != want {
			t.Errorf("plan touches %s = %v, want %v\n%s", name, got, want, text)
		}
	}

	// Retention: partitions whose whole range ends at or before the cutoff go.
	dropped, err := db.DropPartitionsBefore(ctx, pool, rt, time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	if len(dropped) != 2 {
		t.Fatalf("dropped %v, want the 11-29 and 11-30 partitions", dropped)
	}
	want = []string{"samples_p20261201", "samples_p20261202", "samples_p20261203"}
	if got := names(t, pool); !slices.Equal(got, want) {
		t.Fatalf("after retention = %v, want %v", got, want)
	}
}

func TestPartitions_Monthly(t *testing.T) {
	t.Parallel()
	pool := dbtest.New(t)
	parent(t, pool)
	ctx := context.Background()
	rt := db.RangeTable{Parent: "samples", Period: db.Monthly}
	if _, err := db.EnsurePartitions(ctx, pool, rt, time.Date(2026, 12, 31, 23, 0, 0, 0, time.UTC), 3); err != nil {
		t.Fatal(err)
	}
	want := []string{"samples_p202612", "samples_p202701", "samples_p202702"}
	if got := names(t, pool); !slices.Equal(got, want) {
		t.Fatalf("partitions = %v, want %v", got, want)
	}
	// A partition not following the naming pattern is never dropped.
	if _, err := pool.Exec(ctx, `CREATE TABLE samples_manual PARTITION OF samples FOR VALUES FROM ('2020-01-01') TO ('2020-02-01')`); err != nil {
		t.Fatal(err)
	}
	dropped, err := db.DropPartitionsBefore(ctx, pool, rt, time.Date(2027, 1, 15, 0, 0, 0, 0, time.UTC))
	if err != nil || len(dropped) != 1 || dropped[0].Name != "samples_p202612" {
		t.Fatalf("DropPartitionsBefore = %v, %v; want only samples_p202612", dropped, err)
	}
	if got := names(t, pool); !slices.Contains(got, "samples_manual") {
		t.Fatalf("manual partition was dropped: %v", got)
	}
}

func TestDeleteBatched_KeepsRowsInsideRetention(t *testing.T) {
	t.Parallel()
	pool := dbtest.New(t)
	ctx := context.Background()
	if _, err := pool.Exec(ctx, `CREATE TABLE events (id int PRIMARY KEY, at timestamptz NOT NULL)`); err != nil {
		t.Fatal(err)
	}
	// 25,000 old rows (three batches) and 10 recent ones.
	if _, err := pool.Exec(ctx, `
		INSERT INTO events SELECT g, '2025-01-01T00:00:00Z' FROM generate_series(1, 25000) g;
		INSERT INTO events SELECT g, '2026-12-01T00:00:00Z' FROM generate_series(25001, 25010) g`); err != nil {
		t.Fatal(err)
	}
	n, err := db.DeleteBatched(ctx, pool, "events", "at", time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC))
	if err != nil || n != 25000 {
		t.Fatalf("DeleteBatched = %d, %v; want 25000", n, err)
	}
	var left int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM events`).Scan(&left); err != nil || left != 10 {
		t.Fatalf("rows left = %d, %v; want 10", left, err)
	}
}
