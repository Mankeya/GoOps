package engine

import (
	"context"
	"math/rand/v2"
	"net/netip"
	"time"

	"github.com/google/uuid"

	"github.com/Mankeya/goops/internal/checks"
)

// run is the in-memory record of one enabled check.
type run struct {
	cfg      CheckConfig
	state    checks.Machine
	inFlight bool
}

// deviceState is the engine's view of a device status.
type deviceState struct {
	status      string
	icmpBlocked bool
}

// core owns all check states, the schedule and the pending batch. Only the
// loop goroutine touches it, so it needs no locks (ADR 0018).
type core struct {
	e     *Engine
	lease Lease
	rand  *rand.Rand
	// gapEnd is when this lease started: the stale sweep measures from it, so
	// engine downtime never makes checks stale (ADR 0018).
	gapEnd time.Time

	checks   map[uuid.UUID]*run
	devices  map[uuid.UUID]*deviceState
	byDevice map[uuid.UUID][]uuid.UUID
	sched    *schedule
	inFlight int

	pending    Batch
	dirty      map[uuid.UUID]struct{}
	writerBusy bool

	jobs      chan Job
	results   chan Result
	batches   chan Batch
	written   chan error
	snapshots chan Snapshot
}

func newCore(e *Engine, lease Lease, start time.Time) *core {
	seed := uint64(start.UnixNano())
	return &core{
		e: e, lease: lease, gapEnd: start,
		rand:   rand.New(rand.NewPCG(seed, seed>>1|1)), //nolint:gosec // scheduling jitter, not security
		checks: map[uuid.UUID]*run{}, devices: map[uuid.UUID]*deviceState{}, byDevice: map[uuid.UUID][]uuid.UUID{},
		sched: newSchedule(), dirty: map[uuid.UUID]struct{}{},
		jobs:      make(chan Job, e.cfg.QueueSize),
		results:   make(chan Result, e.cfg.Workers),
		batches:   make(chan Batch),
		written:   make(chan error, 1),
		snapshots: make(chan Snapshot),
	}
}

// loop runs until ctx is cancelled.
func (c *core) loop(ctx context.Context) {
	timer := time.NewTimer(time.Hour)
	defer timer.Stop()
	flush := time.NewTicker(c.e.cfg.FlushInterval)
	defer flush.Stop()
	sweep := time.NewTicker(c.e.cfg.SweepEvery)
	defer sweep.Stop()
	for {
		if _, due, ok := c.sched.peek(); ok {
			timer.Reset(max(due.Sub(c.e.now()), 0))
		} else {
			timer.Reset(time.Hour)
		}
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
			c.dispatch(c.e.now())
		case r := <-c.results:
			c.apply(r)
		case err := <-c.written:
			c.writeDone(err)
		case <-flush.C:
			c.flush()
		case <-sweep.C:
			c.sweep(c.e.now())
		case snap := <-c.snapshots:
			c.merge(snap, c.e.now())
		}
		c.e.m.buffer.Set(float64(len(c.pending.Results)))
	}
}

// dispatch queues every run that is due at now and plans its next run at
// one interval plus 0..10 % jitter after the planned time.
func (c *core) dispatch(now time.Time) {
	for {
		id, due, ok := c.sched.peek()
		if !ok || due.After(now) {
			break
		}
		c.sched.pop()
		r, ok := c.checks[id]
		if !ok {
			continue
		}
		next := due.Add(r.cfg.Interval + jitter(c.rand, r.cfg.Interval/10))
		if !next.After(now) {
			// Far behind (for example after a long pause): plan from now.
			next = now.Add(r.cfg.Interval)
		}
		c.sched.set(id, next)
		if r.inFlight {
			c.e.m.skipped.Inc(skipOverlap)
			continue
		}
		job := Job{
			CheckID: id, DeviceID: r.cfg.DeviceID, Type: r.cfg.Type, Host: r.cfg.Host, Port: r.cfg.Port,
			Echoes: r.cfg.Echoes, HTTP: r.cfg.HTTP, Timeout: r.cfg.Timeout, CachedIP: r.state.ResolvedIP, CachedAt: r.state.ResolvedAt,
		}
		select {
		case c.jobs <- job:
			r.inFlight = true
			c.inFlight++
			c.e.m.scheduleDelay.Observe(now.Sub(due).Seconds())
		default:
			c.e.m.skipped.Inc(skipQueueFull)
		}
	}
	c.e.m.queueDepth.Set(float64(len(c.jobs)))
}

// apply evaluates one result.
func (c *core) apply(res Result) {
	r, ok := c.checks[res.CheckID]
	if !ok {
		return // deleted or disabled while running
	}
	if r.inFlight {
		r.inFlight = false
		c.inFlight--
	}
	c.e.m.runs.Inc(r.cfg.Type, res.Outcome)
	c.e.m.runDuration.Observe(res.Duration.Seconds(), r.cfg.Type)

	switch res.Resolution {
	case ResolvedFresh:
		r.state.ResolvedIP, r.state.ResolvedAt = res.Address, res.At
	case ResolveNotFound:
		r.state.ResolvedIP, r.state.ResolvedAt = netip.Addr{}, time.Time{}
	}
	res, hold := c.e.guard.Adjust(r.cfg, res)
	o := checks.Observation{At: res.At, Outcome: res.Outcome, Reason: res.Reason, LatencyMs: res.LatencyMs}
	var tr *checks.Transition
	if hold {
		r.state = r.state.Hold(o)
	} else {
		r.state, tr = r.state.Apply(o, r.cfg.Thresholds)
	}
	c.dirty[res.CheckID] = struct{}{}
	if tr != nil {
		c.transition(r, *tr)
	}
	if len(c.pending.Results) >= c.e.cfg.BufferSize {
		c.e.m.writeErrors.Inc(writeBufferFull)
	} else {
		c.pending.Results = append(c.pending.Results, res)
	}
	if len(c.pending.Results) >= c.e.cfg.FlushSize {
		c.flush()
	}
}

// transition records a check transition and re-derives its device status.
func (c *core) transition(r *run, tr checks.Transition) {
	c.pending.Transitions = append(c.pending.Transitions, CheckTransition{CheckID: r.cfg.ID, Transition: tr})
	c.deviceChanged(r.cfg.DeviceID, tr.At)
}

// deviceChanged recomputes a device status from its enabled checks.
func (c *core) deviceChanged(id uuid.UUID, at time.Time) {
	d, ok := c.devices[id]
	if !ok {
		return
	}
	var cs []checks.DeviceCheck
	for _, cid := range c.byDevice[id] {
		if r, ok := c.checks[cid]; ok {
			cs = append(cs, checks.DeviceCheck{Type: r.cfg.Type, Status: r.state.Status, Enabled: true})
		}
	}
	status, blocked := checks.DeviceStatus(cs)
	if status == d.status && blocked == d.icmpBlocked {
		return
	}
	ch := DeviceChange{DeviceID: id, Status: status, ICMPBlocked: blocked}
	if status != d.status {
		ch.Transition = &checks.Transition{At: at, From: d.status, To: status}
	}
	d.status, d.icmpBlocked = status, blocked
	c.pending.Devices = append(c.pending.Devices, ch)
}

// sweep marks checks without recent results stale, clears flapping and
// applies probe breaker expiries (ADR 0017/0019).
func (c *core) sweep(now time.Time) {
	for id, r := range c.checks {
		before := r.state
		var tr *checks.Transition
		r.state, tr = r.state.Stale(now, r.cfg.Interval, c.gapEnd)
		if tr != nil {
			c.transition(r, *tr)
		}
		if tr != nil || before.Flapping != r.state.Flapping {
			c.dirty[id] = struct{}{}
		}
	}
	for _, x := range c.e.guard.Expired(now) {
		for id, r := range c.checks {
			if !x.Affects(r.cfg, r.state) {
				continue
			}
			var tr *checks.Transition
			if r.state, tr = r.state.Degrade(x.OpenedAt); tr != nil {
				c.dirty[id] = struct{}{}
				c.transition(r, *tr)
			}
		}
	}
	c.publish()
}

// publish refreshes the snapshot served by Engine.Status.
func (c *core) publish() {
	c.e.status.Store(&Status{Leader: true, Epoch: c.lease.Epoch(), LeaderSince: c.gapEnd, Checks: len(c.checks)})
}

// merge applies a configuration snapshot: new checks are scheduled at a
// random offset inside their interval (staggered start), removed or disabled
// ones are dropped, changed ones keep their state. In-memory state is
// authoritative while leading; stored state is used only for new checks.
func (c *core) merge(snap Snapshot, now time.Time) {
	seen := make(map[uuid.UUID]bool, len(snap.Checks))
	byDevice := map[uuid.UUID][]uuid.UUID{}
	for _, cfg := range snap.Checks {
		if !cfg.Enabled {
			continue
		}
		seen[cfg.ID] = true
		byDevice[cfg.DeviceID] = append(byDevice[cfg.DeviceID], cfg.ID)
		r, ok := c.checks[cfg.ID]
		if !ok {
			c.checks[cfg.ID] = &run{cfg: cfg, state: cfg.State}
			c.sched.set(cfg.ID, now.Add(c.stagger(cfg.Interval)))
			continue
		}
		if cfg.Host != r.cfg.Host {
			// The cached address belongs to the old host.
			r.state.ResolvedIP, r.state.ResolvedAt = netip.Addr{}, time.Time{}
			c.dirty[cfg.ID] = struct{}{}
		}
		if cfg.Interval != r.cfg.Interval {
			c.sched.set(cfg.ID, now.Add(c.stagger(cfg.Interval)))
		}
		r.cfg = cfg
	}
	for id, r := range c.checks {
		if !seen[id] {
			if r.inFlight {
				c.inFlight--
			}
			delete(c.checks, id)
			c.sched.remove(id)
			delete(c.dirty, id)
		}
	}
	c.byDevice = byDevice
	present := make(map[uuid.UUID]bool, len(snap.Devices))
	for _, d := range snap.Devices {
		present[d.ID] = true
		if _, ok := c.devices[d.ID]; !ok {
			c.devices[d.ID] = &deviceState{status: d.Status, icmpBlocked: d.ICMPBlocked}
		}
	}
	for id := range c.devices {
		if !present[id] {
			delete(c.devices, id)
			continue
		}
		c.deviceChanged(id, now)
	}
	c.publish()
}

func (c *core) stagger(interval time.Duration) time.Duration {
	if c.e.cfg.NoStagger {
		return 0
	}
	return jitter(c.rand, interval)
}

// flush hands the pending batch to the writer when it is idle.
func (c *core) flush() {
	if c.writerBusy {
		return
	}
	b := c.take()
	if b.empty() {
		return
	}
	c.writerBusy = true
	c.batches <- b
}

// take moves the pending batch out, with the current state of dirty checks.
func (c *core) take() Batch {
	b := c.pending
	for id := range c.dirty {
		if r, ok := c.checks[id]; ok {
			b.States = append(b.States, StateRow{CheckID: id, State: r.state})
		}
	}
	c.pending = Batch{}
	c.dirty = map[uuid.UUID]struct{}{}
	return b
}

// writeDone handles the writer's answer for the last batch.
func (c *core) writeDone(err error) {
	c.writerBusy = false
	if err != nil {
		// Only fencing reaches here; the heartbeat will also fail, but stop now.
		c.e.logger.Error("engine: batch rejected", "error", err)
	}
	if len(c.pending.Results) >= c.e.cfg.FlushSize {
		c.flush()
	}
}

// drain finishes a graceful stop: no new runs, wait for in-flight runs up to
// DrainTimeout, then write what is pending (ADR 0018).
func (c *core) drain(cancelRuns context.CancelFunc) {
	until := time.Now().Add(c.e.cfg.DrainTimeout)
	deadline := func() <-chan time.Time { return time.After(time.Until(until)) }
	// Queued runs that did not start are dropped.
	for drained := false; !drained; {
		select {
		case j := <-c.jobs:
			if r, ok := c.checks[j.CheckID]; ok && r.inFlight {
				r.inFlight = false
				c.inFlight--
			}
		default:
			drained = true
		}
	}
	for c.inFlight > 0 {
		select {
		case r := <-c.results:
			c.apply(r)
		case err := <-c.written:
			c.writeDone(err)
		case <-deadline():
			c.inFlight = 0
		}
	}
	cancelRuns()
	if c.writerBusy {
		select {
		case err := <-c.written:
			c.writeDone(err)
		case <-deadline():
			return
		}
	}
	b := c.take()
	if b.empty() {
		return
	}
	c.batches <- b
	select {
	case err := <-c.written:
		c.writeDone(err)
	case <-deadline():
	}
}

// dropPending discards what was not written (lease lost).
func (c *core) dropPending(reason string) {
	if n := len(c.pending.Results); n > 0 {
		c.e.m.writeErrors.Add(float64(n), reason)
	}
	c.pending = Batch{}
}
