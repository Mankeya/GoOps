package engine

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Mankeya/goops/internal/checks"
	"github.com/Mankeya/goops/internal/platform/id"
	"github.com/Mankeya/goops/internal/platform/metrics"
)

// memLease records what the engine writes.
type memLease struct {
	mu        sync.Mutex
	epoch     int64
	batches   []Batch
	released  chan bool
	beatErr   error
	writeErrs []error
	wrote     chan struct{}
}

func newMemLease(epoch int64) *memLease {
	return &memLease{epoch: epoch, released: make(chan bool, 1), wrote: make(chan struct{}, 100)}
}

func (l *memLease) Epoch() int64 { return l.epoch }
func (l *memLease) Heartbeat(context.Context, time.Time) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.beatErr
}
func (l *memLease) Write(_ context.Context, b Batch) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if len(l.writeErrs) > 0 {
		err := l.writeErrs[0]
		l.writeErrs = l.writeErrs[1:]
		return err
	}
	l.batches = append(l.batches, b)
	select {
	case l.wrote <- struct{}{}:
	default:
	}
	return nil
}
func (l *memLease) Release(_ context.Context, _ time.Time, stopped bool) { l.released <- stopped }

func (l *memLease) written() (results, transitions int) {
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, b := range l.batches {
		results += len(b.Results)
		transitions += len(b.Transitions)
	}
	return results, transitions
}

// memStore hands out leases in order.
type memStore struct {
	mu     sync.Mutex
	snap   Snapshot
	leases []*memLease
	leads  int
}

func (s *memStore) Load(context.Context) (Snapshot, error) { return s.snap, nil }
func (s *memStore) Lead(context.Context, string, time.Time) (Lease, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.leads++
	if len(s.leases) == 0 {
		return nil, ErrNotLeader
	}
	l := s.leases[0]
	s.leases = s.leases[1:]
	return l, nil
}

// okProber answers ok immediately.
type okProber struct{}

func (okProber) Probe(_ context.Context, j Job) Result {
	return Result{CheckID: j.CheckID, At: time.Now(), Outcome: checks.OutcomeOK}
}

func fastConfig() Config {
	return Config{
		Workers: 4, QueueSize: 10, FlushInterval: 10 * time.Millisecond, FlushSize: 100, BufferSize: 1000,
		ReconcileEvery: time.Hour, SweepEvery: time.Hour, HeartbeatEvery: 10 * time.Millisecond,
		LeaderRetry: 10 * time.Millisecond, DrainTimeout: time.Second, NoStagger: true,
	}
}

func fastSnapshot() Snapshot {
	dev := id.New()
	c := CheckConfig{
		ID: id.New(), DeviceID: dev, Type: checks.TypeTCP, Host: "10.0.0.1", Port: 22, Interval: 20 * time.Millisecond,
		Timeout: 10 * time.Millisecond, Thresholds: checks.Thresholds{Fail: 3, Recover: 2}, Enabled: true,
		State: checks.NewMachine(time.Now()),
	}
	return Snapshot{Checks: []CheckConfig{c}, Devices: []DeviceRow{{ID: dev, Status: checks.StatusUnknown}}}
}

func waitFor(t *testing.T, what string, ch <-chan struct{}, n int) {
	t.Helper()
	for range n {
		select {
		case <-ch:
		case <-time.After(10 * time.Second):
			t.Fatalf("timed out waiting for %s", what)
		}
	}
}

func TestEngine_GracefulStopWritesAndReleases(t *testing.T) {
	t.Parallel()
	lease := newMemLease(7)
	store := &memStore{snap: fastSnapshot(), leases: []*memLease{lease}}
	reg := metrics.New("test")
	e := New(fastConfig(), store, okProber{}, nil, reg, slog.New(slog.NewTextHandler(io.Discard, nil)), time.Now)

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { e.Run(ctx); close(done) }()
	waitFor(t, "batches", lease.wrote, 3)
	if st := e.Status(); !st.Leader || st.Epoch != 7 {
		t.Fatalf("status while leading = %+v", st)
	}
	if v, _ := reg.Value("goops_engine_leader", nil); v != 1 {
		t.Fatalf("leader gauge = %v, want 1", v)
	}
	cancel()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("Run did not return after cancel")
	}
	if stopped := <-lease.released; !stopped {
		t.Fatal("graceful stop released without recording stopped_at")
	}
	results, transitions := lease.written()
	if results < 3 || transitions != 1 {
		t.Fatalf("written %d results, %d transitions; want >= 3 and exactly 1 (unknown -> up)", results, transitions)
	}
	if v, _ := reg.Value("goops_engine_leader", nil); v != 0 || e.Status().Leader {
		t.Fatal("still marked leader after stopping")
	}
}

func TestEngine_LeaseLostStartsOver(t *testing.T) {
	t.Parallel()
	first, second := newMemLease(1), newMemLease(2)
	first.beatErr = ErrFenced
	store := &memStore{snap: fastSnapshot(), leases: []*memLease{first, second}}
	e := New(fastConfig(), store, okProber{}, nil, metrics.New("test"), slog.New(slog.NewTextHandler(io.Discard, nil)), time.Now)

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { e.Run(ctx); close(done) }()
	select {
	case stopped := <-first.released:
		if stopped {
			t.Fatal("lost lease released as a graceful stop")
		}
	case <-time.After(10 * time.Second):
		t.Fatal("lost lease was not released")
	}
	waitFor(t, "writes under the second lease", second.wrote, 1)
	cancel()
	<-done
	if <-second.released != true {
		t.Fatal("second lease not released gracefully")
	}
}

func TestEngine_NotLeaderWaits(t *testing.T) {
	t.Parallel()
	store := &memStore{}
	e := New(fastConfig(), store, okProber{}, nil, metrics.New("test"), slog.New(slog.NewTextHandler(io.Discard, nil)), time.Now)
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	e.Run(ctx)
	store.mu.Lock()
	defer store.mu.Unlock()
	if store.leads < 2 || e.Status().Leader {
		t.Fatalf("leads = %d, leader %v; want retries and never leader", store.leads, e.Status().Leader)
	}
}

func TestWrite_RetriesDropsAndFences(t *testing.T) {
	t.Parallel()
	batch := Batch{
		Results: []Result{{CheckID: id.New(), Outcome: checks.OutcomeOK}, {CheckID: id.New(), Outcome: checks.OutcomeOK}},
		States:  []StateRow{{CheckID: id.New()}},
	}
	tests := []struct {
		name        string
		errs        []error
		wantErr     error
		wantResults int // results in the stored batch, -1 when nothing stored
		wantReason  string
	}{
		{"connection error is retried", []error{&pgconn.PgError{Code: "08006"}}, nil, 2, ""},
		{"serialization failure is retried", []error{&pgconn.PgError{Code: "40001"}}, nil, 2, ""},
		{"missing partition drops results, keeps state", []error{&pgconn.PgError{Code: "23514", Message: `no partition of relation "check_results" found for row`}}, nil, 0, "no_partition"},
		{"bad data drops results, keeps state", []error{&pgconn.PgError{Code: "22P02"}}, nil, 0, "bad_data"},
		{"state also failing drops the batch", []error{&pgconn.PgError{Code: "22P02"}, &pgconn.PgError{Code: "22P02"}}, nil, -1, "bad_data"},
		{"fenced is returned", []error{ErrFenced}, ErrFenced, -1, "leadership_lost"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			reg := metrics.New("test")
			e := New(fastConfig(), nil, nil, nil, reg, slog.New(slog.NewTextHandler(io.Discard, nil)), time.Now)
			lease := newMemLease(1)
			lease.writeErrs = tt.errs
			if err := e.write(context.Background(), lease, batch); !errors.Is(err, tt.wantErr) {
				t.Fatalf("write() = %v, want %v", err, tt.wantErr)
			}
			if tt.wantResults < 0 {
				if len(lease.batches) != 0 {
					t.Fatalf("stored %d batches, want none", len(lease.batches))
				}
			} else if len(lease.batches) != 1 || len(lease.batches[0].Results) != tt.wantResults || len(lease.batches[0].States) != 1 {
				t.Fatalf("stored %+v, want %d results and the state", lease.batches, tt.wantResults)
			}
			if tt.wantReason != "" {
				if v, _ := reg.Value("goops_check_result_write_errors_total", map[string]string{"reason": tt.wantReason}); v != 2 {
					t.Fatalf("write errors{%s} = %v, want 2", tt.wantReason, v)
				}
			}
		})
	}
}

func TestSchedule_OrderSetRemove(t *testing.T) {
	t.Parallel()
	s := newSchedule()
	a, b, c := id.New(), id.New(), id.New()
	s.set(a, t0.Add(3*time.Second))
	s.set(b, t0.Add(1*time.Second))
	s.set(c, t0.Add(2*time.Second))
	s.set(a, t0) // move a to the front
	s.remove(c)
	var got []string
	for s.Len() > 0 {
		id, due := s.pop()
		got = append(got, id.String()+"@"+due.Format("05"))
	}
	want := []string{a.String() + "@00", b.String() + "@01"}
	if len(got) != 2 || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("order = %v, want %v", got, want)
	}
	if _, _, ok := s.peek(); ok {
		t.Fatal("peek on an empty schedule")
	}
	s.remove(a) // removing a missing id is a no-op
}
