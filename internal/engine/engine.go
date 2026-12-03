package engine

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math/rand/v2"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Mankeya/goops/internal/platform/metrics"
)

// Config holds the engine's runtime parameters (ADR 0018 defaults).
type Config struct {
	// Workers is the size of the probe pool (GOOPS_ENGINE_WORKERS, 16..2048).
	Workers int
	// QueueSize bounds runs waiting for a worker; a full queue skips the run.
	QueueSize int
	// FlushInterval and FlushSize: a batch is written every interval or when
	// this many results are pending, whichever comes first.
	FlushInterval time.Duration
	FlushSize     int
	// BufferSize bounds results waiting to be written; beyond it new results
	// are not stored (their effect on state is kept).
	BufferSize int
	// ReconcileEvery reloads the configuration even without notifications.
	ReconcileEvery time.Duration
	// SweepEvery runs the stale/flapping sweep.
	SweepEvery time.Duration
	// HeartbeatEvery refreshes the lease heartbeat.
	HeartbeatEvery time.Duration
	// LeaderRetry is the wait between attempts to become leader.
	LeaderRetry time.Duration
	// DrainTimeout bounds the wait for in-flight runs and the final write on
	// graceful shutdown.
	DrainTimeout time.Duration
	// Holder identifies this process in engine_lease.
	Holder string
	// NoStagger starts every check immediately instead of at a random offset
	// inside its interval (tests).
	NoStagger bool
}

// DefaultConfig returns the ADR 0018 values.
func DefaultConfig() Config {
	return Config{
		Workers: 256, QueueSize: 1000, FlushInterval: time.Second, FlushSize: 500, BufferSize: 10000,
		ReconcileEvery: time.Minute, SweepEvery: 10 * time.Second, HeartbeatEvery: 10 * time.Second,
		LeaderRetry: 5 * time.Second, DrainTimeout: 10 * time.Second,
	}
}

// Status is a snapshot of the engine for the status API.
type Status struct {
	Leader      bool
	Epoch       int64
	LeaderSince time.Time
	Checks      int
}

// Engine is the Monitor Engine. Run it once per process.
type Engine struct {
	cfg    Config
	store  Store
	prober Prober
	guard  Guard
	now    func() time.Time
	logger *slog.Logger
	m      engineMetrics
	reload chan struct{}
	status atomic.Pointer[Status]
}

// New returns an engine. guard may be nil (no probe health guards).
func New(cfg Config, store Store, prober Prober, guard Guard, reg *metrics.Registry, logger *slog.Logger, now func() time.Time) *Engine {
	if guard == nil {
		guard = noGuard{}
	}
	e := &Engine{
		cfg: cfg, store: store, prober: prober, guard: guard, now: now, logger: logger,
		m: newEngineMetrics(reg), reload: make(chan struct{}, 1),
	}
	e.status.Store(&Status{})
	return e
}

// ChecksChanged asks the leader to reload the configuration now. It never
// blocks; notifications arriving during a reload are coalesced.
func (e *Engine) ChecksChanged() {
	select {
	case e.reload <- struct{}{}:
	default:
	}
}

// Status returns the latest engine status.
func (e *Engine) Status() Status { return *e.status.Load() }

// Run tries to become the leader and runs the engine while it leads, until
// ctx is cancelled. Losing the lease drops the buffered results and starts
// over from the database.
func (e *Engine) Run(ctx context.Context) {
	for {
		lease, err := e.store.Lead(ctx, e.cfg.Holder, e.now())
		switch {
		case err == nil:
			e.lead(ctx, lease)
		case errors.Is(err, ErrNotLeader) || ctx.Err() != nil:
		default:
			e.logger.ErrorContext(ctx, "engine: cannot take the lease", "error", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(e.cfg.LeaderRetry):
		}
	}
}

// errLeaseLost is the cancellation cause when the lease is lost.
var errLeaseLost = errors.New("engine: lease lost")

// lead runs the engine for one lease until ctx is cancelled (graceful) or
// the lease is lost.
func (e *Engine) lead(ctx context.Context, lease Lease) {
	start := e.now()
	snap, err := e.store.Load(ctx)
	if err != nil {
		e.logger.ErrorContext(ctx, "engine: load configuration", "error", err)
		lease.Release(context.WithoutCancel(ctx), e.now(), false)
		return
	}
	e.m.leader.Set(1)
	e.status.Store(&Status{Leader: true, Epoch: lease.Epoch(), LeaderSince: start})
	e.logger.InfoContext(ctx, "engine: leading", "epoch", lease.Epoch(), "checks", len(snap.Checks))
	defer func() {
		e.m.leader.Set(0)
		e.status.Store(&Status{})
	}()

	leadCtx, cancelLead := context.WithCancelCause(ctx)
	defer cancelLead(nil)
	// Runs outlive leadCtx during the graceful drain; cancelled after it.
	runCtx, cancelRuns := context.WithCancel(context.WithoutCancel(ctx))
	defer cancelRuns()
	// The writer must finish the final flush after ctx is cancelled.
	writeCtx, cancelWrites := context.WithCancel(context.WithoutCancel(ctx))
	defer cancelWrites()

	c := newCore(e, lease, start)
	c.merge(snap, start)

	var wg sync.WaitGroup
	for range e.cfg.Workers {
		wg.Go(func() { e.worker(runCtx, c.jobs, c.results) })
	}
	var bg sync.WaitGroup
	bg.Go(func() { e.writer(writeCtx, lease, c.batches, c.written) })
	bg.Go(func() { e.heartbeat(leadCtx, lease, cancelLead) })
	bg.Go(func() { e.reconcile(leadCtx, c.snapshots) })

	c.loop(leadCtx)

	lost := errors.Is(context.Cause(leadCtx), errLeaseLost)
	if lost {
		e.logger.ErrorContext(ctx, "engine: lease lost; dropping buffered results", "cause", context.Cause(leadCtx))
		cancelRuns()
		cancelWrites()
		c.dropPending(writeLeadershipLost)
	} else {
		c.drain(cancelRuns)
		// The writer finishes what was handed to it, but never past the drain timeout.
		stop := time.AfterFunc(e.cfg.DrainTimeout, cancelWrites)
		defer stop.Stop()
	}
	close(c.jobs)
	wg.Wait()
	close(c.batches)
	bg.Wait()
	lease.Release(context.WithoutCancel(ctx), e.now(), !lost)
	e.logger.InfoContext(ctx, "engine: stopped leading", "epoch", lease.Epoch(), "graceful", !lost)
}

// worker runs jobs until jobs is closed. A run cancelled by shutdown is
// discarded, never reported as a timeout.
func (e *Engine) worker(ctx context.Context, jobs <-chan Job, results chan<- Result) {
	for j := range jobs {
		if ctx.Err() != nil {
			continue
		}
		runCtx, cancel := context.WithTimeout(ctx, j.Timeout)
		r := e.prober.Probe(runCtx, j)
		cancel()
		if ctx.Err() != nil {
			continue
		}
		select {
		case results <- r:
		case <-ctx.Done():
		}
	}
}

// heartbeat keeps the lease alive; a failure cancels the lead.
func (e *Engine) heartbeat(ctx context.Context, lease Lease, cancel context.CancelCauseFunc) {
	t := time.NewTicker(e.cfg.HeartbeatEvery)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if err := lease.Heartbeat(ctx, e.now()); err != nil && ctx.Err() == nil {
				cancel(fmt.Errorf("%w: heartbeat: %w", errLeaseLost, err))
				return
			}
		}
	}
}

// reconcile reloads the configuration periodically and on ChecksChanged.
func (e *Engine) reconcile(ctx context.Context, out chan<- Snapshot) {
	t := time.NewTicker(e.cfg.ReconcileEvery)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		case <-e.reload:
		}
		snap, err := e.store.Load(ctx)
		if err != nil {
			if ctx.Err() == nil {
				e.logger.ErrorContext(ctx, "engine: reload configuration", "error", err)
			}
			continue
		}
		select {
		case out <- snap:
		case <-ctx.Done():
			return
		}
	}
}

// jitter returns a random duration in [0, max).
func jitter(r *rand.Rand, maxD time.Duration) time.Duration {
	if maxD <= 0 {
		return 0
	}
	return time.Duration(r.Int64N(int64(maxD)))
}
