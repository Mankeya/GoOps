//go:build integration

package engine

import (
	"context"
	"errors"
	"net/netip"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Mankeya/goops/internal/checks"
	"github.com/Mankeya/goops/internal/platform/db"
	"github.com/Mankeya/goops/internal/platform/db/dbtest"
	"github.com/Mankeya/goops/internal/platform/id"
)

var defaultNetwork = uuid.MustParse("00000000-0000-7000-8000-000000000001")

// seed inserts a device with one tcp check and its initial state.
func seed(t *testing.T, pool *pgxpool.Pool, host string) (device, check uuid.UUID) {
	t.Helper()
	ctx := context.Background()
	device, check = id.New(), id.New()
	if _, err := pool.Exec(ctx, `INSERT INTO devices (id, network_id, name, host, type, method)
		VALUES ($1, $2, $3, $3, 'server', 'agentless')`, device, defaultNetwork, host); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO checks (id, device_id, type, port, interval_seconds, timeout_seconds)
		VALUES ($1, $2, 'tcp', 443, 30, 5)`, check, device); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO check_state (check_id, since) VALUES ($1, $2)`, check, t0); err != nil {
		t.Fatal(err)
	}
	return device, check
}

func gaps(t *testing.T, pool *pgxpool.Pool) [][2]time.Time {
	t.Helper()
	rows, err := pool.Query(context.Background(), `SELECT started_at, ended_at FROM engine_gaps ORDER BY started_at`)
	if err != nil {
		t.Fatal(err)
	}
	var out [][2]time.Time
	for rows.Next() {
		var g [2]time.Time
		if err := rows.Scan(&g[0], &g[1]); err != nil {
			t.Fatal(err)
		}
		out = append(out, [2]time.Time{g[0].UTC(), g[1].UTC()})
	}
	return out
}

// leadAfterCrash retries Lead while the lock is still held: PostgreSQL frees a
// session's advisory lock only when its backend exits, which happens shortly
// after the client closes the connection (a follower retries on its next tick).
func leadAfterCrash(t *testing.T, s *PgStore, holder string, now time.Time) (Lease, error) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for {
		l, err := s.Lead(context.Background(), holder, now)
		if !errors.Is(err, ErrNotLeader) || time.Now().After(deadline) {
			return l, err
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// releaseOnCleanup returns the lease's connection to the pool even when the
// test fails early; otherwise the pool's Close waits for it forever.
func releaseOnCleanup(t *testing.T, l Lease) {
	t.Helper()
	if l != nil {
		t.Cleanup(func() { l.Release(context.Background(), t0, false) })
	}
}

func TestPgStore_LeadershipGapsAndFencing(t *testing.T) {
	t.Parallel()
	pool := dbtest.New(t)
	ctx := context.Background()
	s := NewPgStore(pool)

	a, err := s.Lead(ctx, "a", t0)
	releaseOnCleanup(t, a)
	if err != nil || a.Epoch() != 1 {
		t.Fatalf("first Lead = %v, %v; want epoch 1", a, err)
	}
	if g := gaps(t, pool); len(g) != 0 {
		t.Fatalf("gaps after the first start = %v, want none", g)
	}
	if _, err := s.Lead(ctx, "b", t0); !errors.Is(err, ErrNotLeader) {
		t.Fatalf("second Lead while held = %v, want ErrNotLeader", err)
	}
	if err := a.Heartbeat(ctx, t0.Add(10*time.Second)); err != nil {
		t.Fatal(err)
	}

	// Graceful stop at +1 min, next leader at +3 min: gap = [stop, start].
	a.Release(ctx, t0.Add(time.Minute), true)
	b, err := s.Lead(ctx, "b", t0.Add(3*time.Minute))
	releaseOnCleanup(t, b)
	if err != nil || b.Epoch() != 2 {
		t.Fatalf("Lead after release = %v, %v; want epoch 2", b, err)
	}
	if g := gaps(t, pool); len(g) != 1 || !g[0][0].Equal(t0.Add(time.Minute)) || !g[0][1].Equal(t0.Add(3*time.Minute)) {
		t.Fatalf("gaps = %v, want [+1m, +3m]", g)
	}
	// The former leader cannot beat or write anymore.
	if err := a.Heartbeat(ctx, t0.Add(4*time.Minute)); !errors.Is(err, ErrFenced) {
		t.Fatalf("former leader heartbeat = %v, want ErrFenced", err)
	}
	if err := a.Write(ctx, Batch{States: []StateRow{{CheckID: id.New(), State: checks.NewMachine(t0)}}}); !errors.Is(err, ErrFenced) {
		t.Fatalf("former leader write = %v, want ErrFenced", err)
	}

	// Crash: the lock connection dies after a heartbeat at +4 min; the next
	// leader at +6 min records the gap from the last heartbeat.
	if err := b.Heartbeat(ctx, t0.Add(4*time.Minute)); err != nil {
		t.Fatal(err)
	}
	bl := b.(*pgLease)
	if err := bl.conn.Conn().Close(ctx); err != nil {
		t.Fatal(err)
	}
	c, err := leadAfterCrash(t, s, "c", t0.Add(6*time.Minute))
	releaseOnCleanup(t, c)
	if err != nil || c.Epoch() != 3 {
		t.Fatalf("Lead after crash = %v, %v; want epoch 3", c, err)
	}
	if g := gaps(t, pool); len(g) != 2 || !g[1][0].Equal(t0.Add(4*time.Minute)) || !g[1][1].Equal(t0.Add(6*time.Minute)) {
		t.Fatalf("gaps = %v, want a second gap [+4m, +6m]", g)
	}
	// The crashed leader's pending batch is fenced.
	if err := b.Write(ctx, Batch{States: []StateRow{{CheckID: id.New(), State: checks.NewMachine(t0)}}}); !errors.Is(err, ErrFenced) {
		t.Fatalf("Write by the former leader = %v, want ErrFenced", err)
	}
	b.Release(ctx, t0, false) // returns the dead connection to the pool, which discards it
	c.Release(ctx, t0.Add(7*time.Minute), true)
}

func TestPgStore_WriteAndLoad(t *testing.T) {
	t.Parallel()
	pool := dbtest.New(t)
	ctx := context.Background()
	if _, err := db.EnsurePartitions(ctx, pool, db.RangeTable{Parent: "check_results", Period: db.Daily}, t0, 2); err != nil {
		t.Fatal(err)
	}
	dev, chk := seed(t, pool, "db.example.com")
	s := NewPgStore(pool)

	snap, err := s.Load(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(snap.Checks) != 1 || snap.Checks[0].Host != "db.example.com" || snap.Checks[0].Interval != 30*time.Second ||
		snap.Checks[0].Thresholds != (checks.Thresholds{Fail: 3, Recover: 2}) || snap.Checks[0].State.Status != checks.StatusUnknown {
		t.Fatalf("loaded checks = %+v", snap.Checks)
	}

	lease, err := s.Lead(ctx, "test", t0)
	if err != nil {
		t.Fatal(err)
	}
	defer lease.Release(ctx, t0, true)

	latency := 12.5
	addr := netip.MustParseAddr("10.9.8.7")
	m := checks.Machine{
		Status: checks.StatusUp, Since: t0, OkStreak: 1, StreakStartedAt: t0, LastResultAt: t0,
		LastOutcome: checks.OutcomeOK, LastLatencyMs: &latency, ResolvedIP: addr, ResolvedAt: t0,
		RecentTransitions: []time.Time{t0},
	}
	tr := checks.Transition{At: t0, From: checks.StatusUnknown, To: checks.StatusUp}
	batch := Batch{
		Results: []Result{{CheckID: chk, At: t0, Outcome: checks.OutcomeOK, LatencyMs: &latency, Address: addr, Resolution: ResolvedStale}},
		States:  []StateRow{{CheckID: chk, State: m}, {CheckID: id.New(), State: m}}, // second: deleted meanwhile
		Transitions: []CheckTransition{
			{CheckID: chk, Transition: tr},
			{CheckID: id.New(), Transition: tr}, // deleted check: skipped, not an FK error
		},
		Devices: []DeviceChange{
			{DeviceID: dev, Status: checks.StatusDown, Transition: &checks.Transition{At: t0, From: "unknown", To: "down"}},
			{DeviceID: dev, Status: checks.StatusUp, ICMPBlocked: true, Transition: &checks.Transition{At: t0.Add(time.Second), From: "down", To: "up"}},
		},
	}
	if err := lease.Write(ctx, batch); err != nil {
		t.Fatalf("Write() = %v", err)
	}

	snap, err = s.Load(ctx)
	if err != nil {
		t.Fatal(err)
	}
	got := snap.Checks[0].State
	if got.Status != checks.StatusUp || got.OkStreak != 1 || got.ResolvedIP != addr || !got.ResolvedAt.Equal(t0) ||
		*got.LastLatencyMs != latency || len(got.RecentTransitions) != 1 || !got.RecentTransitions[0].Equal(t0) ||
		got.LastOutcome != checks.OutcomeOK || got.Reason != "" {
		t.Fatalf("state after write = %+v", got)
	}
	if len(snap.Devices) != 1 || snap.Devices[0].Status != checks.StatusUp || !snap.Devices[0].ICMPBlocked {
		t.Fatalf("device after write = %+v, want the last change (up, icmp_blocked)", snap.Devices)
	}
	var stale bool
	var ip netip.Addr
	if err := pool.QueryRow(ctx, `SELECT dns_stale, resolved_ip FROM check_results WHERE check_id = $1`, chk).Scan(&stale, &ip); err != nil || !stale || ip != addr {
		t.Fatalf("stored result = %v %v %v", stale, ip, err)
	}
	for table, want := range map[string]int{"check_transitions": 1, "device_transitions": 2} {
		var n int
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM `+table).Scan(&n); err != nil || n != want {
			t.Fatalf("%s rows = %d, %v; want %d", table, n, err, want)
		}
	}

	// A result outside every partition fails the batch with the no-partition error.
	err = lease.Write(ctx, Batch{Results: []Result{{CheckID: chk, At: t0.AddDate(1, 0, 0), Outcome: checks.OutcomeOK}}})
	if err == nil || writeReason(err) != writeNoPartition {
		t.Fatalf("Write outside partitions = %v, want a no_partition error", err)
	}
}

func TestPgStore_HTTPCheckAndResult(t *testing.T) {
	t.Parallel()
	pool := dbtest.New(t)
	ctx := context.Background()
	if _, err := db.EnsurePartitions(ctx, pool, db.RangeTable{Parent: "check_results", Period: db.Daily}, t0, 2); err != nil {
		t.Fatal(err)
	}
	dev, _ := seed(t, pool, "app.example.com")
	chk := id.New()
	if _, err := pool.Exec(ctx, `
		INSERT INTO checks (id, device_id, type, port, interval_seconds, timeout_seconds,
		                    scheme, path, tls_verify, status_min, status_max)
		VALUES ($1, $2, 'http', 8443, 30, 5, 'https', '/health', false, 200, 204)`, chk, dev); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO check_state (check_id, since) VALUES ($1, $2)`, chk, t0); err != nil {
		t.Fatal(err)
	}
	s := NewPgStore(pool)
	snap, err := s.Load(ctx)
	if err != nil {
		t.Fatal(err)
	}
	want := checks.HTTPSpec{Scheme: checks.SchemeHTTPS, Path: "/health", TLSVerify: false, StatusMin: 200, StatusMax: 204}
	for _, c := range snap.Checks {
		if c.Type == checks.TypeHTTP && (c.HTTP != want || c.Port != 8443) {
			t.Fatalf("loaded http check = port %d %+v, want 8443 %+v", c.Port, c.HTTP, want)
		}
		if c.Type == checks.TypeTCP && c.HTTP != (checks.HTTPSpec{}) {
			t.Fatalf("tcp check has http fields %+v", c.HTTP)
		}
	}

	lease, err := s.Lead(ctx, "test", t0)
	if err != nil {
		t.Fatal(err)
	}
	defer lease.Release(ctx, t0, true)
	status, expiry := 503, t0.AddDate(0, 3, 0)
	if err := lease.Write(ctx, Batch{Results: []Result{{
		CheckID: chk, At: t0, Outcome: checks.OutcomeFail, Reason: checks.ReasonHTTPStatus,
		HTTPStatus: &status, TLSCertExpiresAt: &expiry,
	}}}); err != nil {
		t.Fatalf("Write() = %v", err)
	}
	var gotStatus int
	var gotExpiry time.Time
	var reason string
	if err := pool.QueryRow(ctx, `SELECT http_status, tls_cert_expires_at, reason FROM check_results WHERE check_id = $1`, chk).
		Scan(&gotStatus, &gotExpiry, &reason); err != nil || gotStatus != status || !gotExpiry.Equal(expiry) || reason != checks.ReasonHTTPStatus {
		t.Fatalf("stored = %d %s %s %v", gotStatus, gotExpiry, reason, err)
	}
}
