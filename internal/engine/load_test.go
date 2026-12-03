//go:build integration

package engine

import (
	"context"
	"io"
	"log/slog"
	"math/rand/v2"
	"os"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/Mankeya/goops/internal/checks"
	"github.com/Mankeya/goops/internal/platform/db"
	"github.com/Mankeya/goops/internal/platform/db/dbtest"
	"github.com/Mankeya/goops/internal/platform/metrics"
)

// slowProber answers ok after 0..50 ms.
type slowProber struct{}

func (slowProber) Probe(ctx context.Context, j Job) Result {
	start := time.Now()
	select {
	case <-time.After(time.Duration(rand.IntN(50)) * time.Millisecond): //nolint:gosec // test latency
	case <-ctx.Done():
	}
	return Result{CheckID: j.CheckID, At: start, Outcome: checks.OutcomeOK, Duration: time.Since(start)}
}

// timingStore records, per stored result, the delay from probe to commit.
type timingStore struct {
	*PgStore
	mu     sync.Mutex
	delays []time.Duration
}

func (s *timingStore) Lead(ctx context.Context, holder string, now time.Time) (Lease, error) {
	l, err := s.PgStore.Lead(ctx, holder, now)
	if err != nil {
		return nil, err
	}
	return &timingLease{Lease: l, s: s}, nil
}

type timingLease struct {
	Lease
	s *timingStore
}

func (l *timingLease) Write(ctx context.Context, b Batch) error {
	if err := l.Lease.Write(ctx, b); err != nil {
		return err
	}
	now := time.Now()
	l.s.mu.Lock()
	for _, r := range b.Results {
		l.s.delays = append(l.s.delays, now.Sub(r.At))
	}
	l.s.mu.Unlock()
	return nil
}

// TestLoad_3000ChecksAt10s is the ADR 0018 load test: 3,000 checks at the
// 10 s floor (300 results/s) with a fake prober must run with 0 skipped runs
// and store results within 5 s at p95. It takes about a minute, so it runs
// only with GOOPS_LOAD_TEST=1.
func TestLoad_3000ChecksAt10s(t *testing.T) {
	if os.Getenv("GOOPS_LOAD_TEST") != "1" {
		t.Skip("set GOOPS_LOAD_TEST=1 to run the engine load test")
	}
	pool := dbtest.New(t)
	ctx := context.Background()
	if _, err := db.EnsurePartitions(ctx, pool, db.RangeTable{Parent: "check_results", Period: db.Daily}, time.Now(), 2); err != nil {
		t.Fatal(err)
	}
	_, err := pool.Exec(ctx, `
		INSERT INTO devices (id, network_id, name, host, type, method)
		SELECT gen_random_uuid(), '00000000-0000-7000-8000-000000000001', 'd' || g, '10.0.' || (g / 250) || '.' || (g % 250 + 1), 'server', 'agentless'
		FROM generate_series(1, 1000) g;
		INSERT INTO checks (id, device_id, type, port, interval_seconds, timeout_seconds)
		SELECT gen_random_uuid(), d.id, 'tcp', p, 10, 5 FROM devices d CROSS JOIN (VALUES (22), (80), (443)) AS ports(p);
		INSERT INTO check_state (check_id, since) SELECT id, now() FROM checks;`)
	if err != nil {
		t.Fatal(err)
	}

	reg := metrics.New("test")
	store := &timingStore{PgStore: NewPgStore(pool)}
	e := New(DefaultConfig(), store, slowProber{}, nil, reg, slog.New(slog.NewTextHandler(io.Discard, nil)), time.Now)
	runCtx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	e.Run(runCtx)

	skipped, _ := reg.Value("goops_check_runs_skipped_total", nil)
	written, _ := reg.Value("goops_check_results_written_total", nil)
	dropped, _ := reg.Value("goops_check_result_write_errors_total", nil)
	store.mu.Lock()
	delays := slices.Clone(store.delays)
	store.mu.Unlock()
	slices.Sort(delays)
	if len(delays) == 0 {
		t.Fatal("no results stored")
	}
	p95 := delays[len(delays)*95/100]
	t.Logf("written %v results in 45 s (%.0f/s), skipped %v, dropped %v, freshness p50 %s p95 %s max %s",
		written, written/45, skipped, dropped, delays[len(delays)/2], p95, delays[len(delays)-1])
	if skipped != 0 || dropped != 0 {
		t.Errorf("skipped %v, dropped %v; want 0", skipped, dropped)
	}
	if p95 > 5*time.Second {
		t.Errorf("freshness p95 = %s, want <= 5 s", p95)
	}
	// Staggered start spreads the first runs over 10 s; then 300/s.
	if written < 300*30 {
		t.Errorf("written %v results, want >= 9,000 (300/s after the stagger)", written)
	}
}
