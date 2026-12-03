package engine

import (
	"io"
	"log/slog"
	"net/netip"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Mankeya/goops/internal/checks"
	"github.com/Mankeya/goops/internal/platform/id"
	"github.com/Mankeya/goops/internal/platform/metrics"
)

var t0 = time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)

// testEngine returns an engine with a registry to assert metrics.
func testEngine(cfg Config, guard Guard) (*Engine, *metrics.Registry) {
	reg := metrics.New("test")
	return New(cfg, nil, nil, guard, reg, slog.New(slog.NewTextHandler(io.Discard, nil)), func() time.Time { return t0 }), reg
}

func smallConfig() Config {
	cfg := DefaultConfig()
	cfg.Workers, cfg.QueueSize, cfg.FlushSize, cfg.BufferSize = 4, 10, 1000, 1000
	return cfg
}

// fakeLease records nothing; core tests only need Epoch.
type fakeLease struct{ Lease }

func (fakeLease) Epoch() int64 { return 1 }

func newTestCore(e *Engine) *core {
	c := newCore(e, fakeLease{}, t0)
	c.batches = make(chan Batch, 10)
	return c
}

func check(dev uuid.UUID, typ string, interval time.Duration) CheckConfig {
	return CheckConfig{
		ID: id.New(), DeviceID: dev, Type: typ, Host: "10.0.0.1", Port: 443, Interval: interval, Timeout: time.Second,
		Thresholds: checks.Thresholds{Fail: 3, Recover: 2}, Enabled: true, State: checks.NewMachine(t0.Add(-time.Hour)),
	}
}

func device(id uuid.UUID, status string) DeviceRow { return DeviceRow{ID: id, Status: status} }

func result(c CheckConfig, at time.Time, outcome string) Result {
	reason := ""
	if outcome == checks.OutcomeFail {
		reason = "refused"
	}
	return Result{CheckID: c.ID, At: at, Outcome: outcome, Reason: reason}
}

func metric(t *testing.T, reg *metrics.Registry, name string, labels map[string]string) float64 {
	t.Helper()
	v, _ := reg.Value(name, labels)
	return v
}

func TestCore_StaggeredStartJitterAndOverlap(t *testing.T) {
	t.Parallel()
	e, reg := testEngine(smallConfig(), nil)
	c := newTestCore(e)
	dev := id.New()
	chk := check(dev, checks.TypeTCP, 10*time.Second)
	c.merge(Snapshot{Checks: []CheckConfig{chk}, Devices: []DeviceRow{device(dev, checks.StatusUnknown)}}, t0)
	if st := e.Status(); !st.Leader || st.Checks != 1 {
		t.Fatalf("status after merge = %+v, want leader with 1 check (published at once, not at the next sweep)", st)
	}

	_, due, ok := c.sched.peek()
	if !ok || due.Before(t0) || !due.Before(t0.Add(10*time.Second)) {
		t.Fatalf("first run at %s, want inside the first interval", due)
	}
	c.dispatch(due)
	if len(c.jobs) != 1 || !c.checks[chk.ID].inFlight {
		t.Fatalf("queued %d jobs, want 1 in flight", len(c.jobs))
	}
	_, next, _ := c.sched.peek()
	if gap := next.Sub(due); gap < 10*time.Second || gap >= 11*time.Second {
		t.Fatalf("next run %s after the previous, want interval + 0..10%% jitter", gap)
	}
	// Still running at the next due time: skipped as overlap, rescheduled.
	c.dispatch(next)
	if len(c.jobs) != 1 || metric(t, reg, "goops_check_runs_skipped_total", map[string]string{"reason": "overlap"}) != 1 {
		t.Fatal("an overlapping run was not skipped and counted")
	}
	if _, after, _ := c.sched.peek(); !after.After(next) {
		t.Fatal("skipped run was not rescheduled")
	}
}

func TestCore_QueueFullSkips(t *testing.T) {
	t.Parallel()
	cfg := smallConfig()
	cfg.QueueSize, cfg.NoStagger = 1, true
	e, reg := testEngine(cfg, nil)
	c := newTestCore(e)
	dev := id.New()
	a, b := check(dev, checks.TypeTCP, 10*time.Second), check(dev, checks.TypeICMP, 10*time.Second)
	c.merge(Snapshot{Checks: []CheckConfig{a, b}, Devices: []DeviceRow{device(dev, checks.StatusUnknown)}}, t0)
	c.dispatch(t0)
	if len(c.jobs) != 1 || metric(t, reg, "goops_check_runs_skipped_total", map[string]string{"reason": "queue_full"}) != 1 {
		t.Fatalf("queue %d, want 1 queued and 1 skipped as queue_full", len(c.jobs))
	}
	if c.inFlight != 1 {
		t.Fatalf("in flight = %d, want 1 (the skipped run is not running)", c.inFlight)
	}
}

func TestCore_ApplyTransitionsAndDeviceStatus(t *testing.T) {
	t.Parallel()
	cfg := smallConfig()
	cfg.NoStagger = true
	e, reg := testEngine(cfg, nil)
	c := newTestCore(e)
	dev := id.New()
	icmp, tcp := check(dev, checks.TypeICMP, 10*time.Second), check(dev, checks.TypeTCP, 10*time.Second)
	c.merge(Snapshot{Checks: []CheckConfig{icmp, tcp}, Devices: []DeviceRow{device(dev, checks.StatusUnknown)}}, t0)

	c.apply(result(tcp, t0, checks.OutcomeOK))
	c.apply(result(icmp, t0, checks.OutcomeOK))
	b := c.take()
	if len(b.Results) != 2 || len(b.States) != 2 || len(b.Transitions) != 2 {
		t.Fatalf("batch = %d results, %d states, %d transitions; want 2/2/2", len(b.Results), len(b.States), len(b.Transitions))
	}
	// unknown -> unknown (tcp up, icmp unknown) -> up (both up).
	if len(b.Devices) != 1 || b.Devices[0].Status != checks.StatusUp || b.Devices[0].Transition.From != checks.StatusUnknown {
		t.Fatalf("device changes = %+v, want one unknown -> up", b.Devices)
	}

	// ICMP down while TCP is up: device stays up, flagged icmp_blocked, no device transition.
	for i := 1; i <= 3; i++ {
		c.apply(result(icmp, t0.Add(time.Duration(i)*10*time.Second), checks.OutcomeFail))
	}
	b = c.take()
	if len(b.Transitions) != 1 || b.Transitions[0].To != checks.StatusDown || !b.Transitions[0].At.Equal(t0.Add(10*time.Second)) {
		t.Fatalf("icmp transitions = %+v, want down at the first fail", b.Transitions)
	}
	if len(b.Devices) != 1 || b.Devices[0].Status != checks.StatusUp || !b.Devices[0].ICMPBlocked || b.Devices[0].Transition != nil {
		t.Fatalf("device change = %+v, want up + icmp_blocked without transition", b.Devices)
	}
	if got := metric(t, reg, "goops_check_runs_total", map[string]string{"type": "icmp", "outcome": "fail"}); got != 3 {
		t.Fatalf("icmp fail runs = %v, want 3", got)
	}
	// A result for an unknown (deleted) check is ignored.
	c.apply(Result{CheckID: id.New(), At: t0, Outcome: checks.OutcomeOK})
	if b := c.take(); !b.empty() {
		t.Fatalf("batch after a result of an unknown check = %+v", b)
	}
}

func TestCore_DNSCache(t *testing.T) {
	t.Parallel()
	e, _ := testEngine(smallConfig(), nil)
	c := newTestCore(e)
	dev := id.New()
	chk := check(dev, checks.TypeTCP, 10*time.Second)
	chk.Host = "db.example.com"
	c.merge(Snapshot{Checks: []CheckConfig{chk}, Devices: []DeviceRow{device(dev, checks.StatusUnknown)}}, t0)

	addr := netip.MustParseAddr("10.1.2.3")
	r := result(chk, t0, checks.OutcomeOK)
	r.Address, r.Resolution = addr, ResolvedFresh
	c.apply(r)
	if s := c.checks[chk.ID].state; s.ResolvedIP != addr || !s.ResolvedAt.Equal(t0) {
		t.Fatalf("cache = %s at %s, want %s at t0", s.ResolvedIP, s.ResolvedAt, addr)
	}
	r = result(chk, t0.Add(time.Minute), checks.OutcomeOK)
	r.Address, r.Resolution = addr, ResolvedStale
	c.apply(r)
	if s := c.checks[chk.ID].state; !s.ResolvedAt.Equal(t0) {
		t.Fatal("a stale-served run refreshed the cache time")
	}
	r = result(chk, t0.Add(2*time.Minute), checks.OutcomeFail)
	r.Resolution = ResolveNotFound
	c.apply(r)
	if s := c.checks[chk.ID].state; s.ResolvedIP.IsValid() {
		t.Fatal("NXDOMAIN did not drop the cache")
	}
	// A host change drops the cache too.
	c.checks[chk.ID].state.ResolvedIP = addr
	chk.Host = "db2.example.com"
	c.merge(Snapshot{Checks: []CheckConfig{chk}, Devices: []DeviceRow{device(dev, checks.StatusUp)}}, t0)
	if c.checks[chk.ID].state.ResolvedIP.IsValid() {
		t.Fatal("host change kept the old cached address")
	}
}

func TestCore_SweepStaleFromGapEnd(t *testing.T) {
	t.Parallel()
	e, _ := testEngine(smallConfig(), nil)
	c := newTestCore(e) // gapEnd = t0 (lease start)
	dev := id.New()
	chk := check(dev, checks.TypeTCP, 10*time.Second)
	// Up before the engine restarted: last result long before the gap end.
	chk.State = checks.Machine{Status: checks.StatusUp, Since: t0.Add(-time.Hour), LastResultAt: t0.Add(-time.Hour), LastOutcome: checks.OutcomeOK}
	c.merge(Snapshot{Checks: []CheckConfig{chk}, Devices: []DeviceRow{device(dev, checks.StatusUp)}}, t0)

	c.sweep(t0.Add(30 * time.Second))
	if s := c.checks[chk.ID].state.Status; s != checks.StatusUp {
		t.Fatalf("restart made the check %s; want up kept across the gap", s)
	}
	c.sweep(t0.Add(31 * time.Second))
	b := c.take()
	if len(b.Transitions) != 1 || b.Transitions[0].Reason != checks.ReasonStale || !b.Transitions[0].At.Equal(t0.Add(10*time.Second)) {
		t.Fatalf("transitions = %+v, want stale at gap end + 1 interval", b.Transitions)
	}
	if len(b.Devices) != 1 || b.Devices[0].Status != checks.StatusUnknown {
		t.Fatalf("device = %+v, want unknown", b.Devices)
	}
	if st := e.Status(); !st.Leader || st.Checks != 1 {
		t.Fatalf("status = %+v", st)
	}
}

func TestCore_MergeRemovesAndDisables(t *testing.T) {
	t.Parallel()
	e, _ := testEngine(smallConfig(), nil)
	c := newTestCore(e)
	dev := id.New()
	a, b := check(dev, checks.TypeTCP, 10*time.Second), check(dev, checks.TypeICMP, 10*time.Second)
	a.State = checks.Machine{Status: checks.StatusUp, Since: t0}
	b.State = checks.Machine{Status: checks.StatusDown, Since: t0}
	c.merge(Snapshot{Checks: []CheckConfig{a, b}, Devices: []DeviceRow{device(dev, checks.StatusDown)}}, t0)
	if c.sched.Len() != 2 {
		t.Fatalf("scheduled %d, want 2", c.sched.Len())
	}
	if first := c.take(); len(first.Devices) != 1 || !first.Devices[0].ICMPBlocked {
		t.Fatalf("first merge = %+v, want up with icmp_blocked (tcp up, icmp down)", first.Devices)
	}
	c.dispatch(t0.Add(time.Minute)) // b is in flight
	b.Enabled = false
	c.merge(Snapshot{Checks: []CheckConfig{a, b}, Devices: []DeviceRow{device(dev, checks.StatusDown)}}, t0.Add(time.Minute))
	if _, ok := c.checks[b.ID]; ok || c.sched.Len() != 1 || c.inFlight != 1 {
		t.Fatalf("disabled check kept: %v, scheduled %d, in flight %d", ok, c.sched.Len(), c.inFlight)
	}
	batch := c.take()
	if len(batch.Devices) != 1 || batch.Devices[0].Status != checks.StatusUp || batch.Devices[0].ICMPBlocked {
		t.Fatalf("device after disabling the down check = %+v, want up without icmp_blocked", batch.Devices)
	}
	// Deleting every check leaves the device unknown; a deleted device is forgotten.
	c.merge(Snapshot{Devices: []DeviceRow{device(dev, checks.StatusUp)}}, t0.Add(2*time.Minute))
	if batch := c.take(); len(batch.Devices) != 1 || batch.Devices[0].Status != checks.StatusUnknown {
		t.Fatalf("device without checks = %+v, want unknown", batch.Devices)
	}
	c.merge(Snapshot{}, t0.Add(3*time.Minute))
	if len(c.devices) != 0 {
		t.Fatal("deleted device still tracked")
	}
}

func TestCore_BufferFullAndFlushSize(t *testing.T) {
	t.Parallel()
	cfg := smallConfig()
	cfg.FlushSize, cfg.BufferSize = 2, 3
	e, reg := testEngine(cfg, nil)
	c := newTestCore(e)
	dev := id.New()
	chk := check(dev, checks.TypeTCP, 10*time.Second)
	c.merge(Snapshot{Checks: []CheckConfig{chk}, Devices: []DeviceRow{device(dev, checks.StatusUnknown)}}, t0)
	c.take()

	c.apply(result(chk, t0, checks.OutcomeOK))
	c.apply(result(chk, t0.Add(time.Second), checks.OutcomeOK)) // reaches FlushSize: handed to the writer
	if len(c.batches) != 1 || !c.writerBusy {
		t.Fatalf("batches = %d, busy %v; want one batch sent", len(c.batches), c.writerBusy)
	}
	// Writer busy: results accumulate up to BufferSize, then are dropped and counted.
	for i := range 5 {
		c.apply(result(chk, t0.Add(time.Duration(2+i)*time.Second), checks.OutcomeOK))
	}
	if len(c.pending.Results) != 3 || metric(t, reg, "goops_check_result_write_errors_total", map[string]string{"reason": "buffer_full"}) != 2 {
		t.Fatalf("pending %d, want 3 kept and 2 dropped", len(c.pending.Results))
	}
	c.writeDone(nil) // writer idle again: the backlog is flushed
	if len(c.batches) != 2 || len(c.pending.Results) != 0 {
		t.Fatalf("after write done: batches %d, pending %d", len(c.batches), len(c.pending.Results))
	}
}

// expiringGuard expires one breaker that affects every icmp check.
type expiringGuard struct {
	noGuard
	opened time.Time
	fired  bool
}

func (g *expiringGuard) Expired(time.Time) []Expiry {
	if g.fired {
		return nil
	}
	g.fired = true
	return []Expiry{{OpenedAt: g.opened, Affects: func(c CheckConfig, _ checks.Machine) bool { return c.Type == checks.TypeICMP }}}
}

func TestCore_GuardExpiryDegradesAffectedChecks(t *testing.T) {
	t.Parallel()
	opened := t0.Add(-5 * time.Minute)
	e, _ := testEngine(smallConfig(), &expiringGuard{opened: opened})
	c := newTestCore(e)
	dev := id.New()
	icmp, tcp := check(dev, checks.TypeICMP, 10*time.Second), check(dev, checks.TypeTCP, 10*time.Second)
	for _, x := range []*CheckConfig{&icmp, &tcp} {
		x.State = checks.Machine{Status: checks.StatusUp, Since: t0.Add(-time.Hour), LastResultAt: t0, LastOutcome: checks.OutcomeFail}
	}
	c.merge(Snapshot{Checks: []CheckConfig{icmp, tcp}, Devices: []DeviceRow{device(dev, checks.StatusUp)}}, t0)
	c.sweep(t0)
	b := c.take()
	if len(b.Transitions) != 1 || b.Transitions[0].CheckID != icmp.ID || b.Transitions[0].Reason != checks.ReasonProbeDegraded ||
		!b.Transitions[0].At.Equal(opened) {
		t.Fatalf("transitions = %+v, want the icmp check unknown/probe_degraded at the opening", b.Transitions)
	}
}
