// Package engine is the Monitor Engine (ADR 0018): one active instance per
// installation (PostgreSQL advisory lock plus a fencing epoch) schedules the
// enabled checks, runs them on a bounded worker pool, evaluates their state
// in one goroutine with the ADR 0017 state machine and writes results, state
// changes and transitions in batches.
package engine

import (
	"context"
	"errors"
	"net/netip"
	"time"

	"github.com/google/uuid"

	"github.com/Mankeya/goops/internal/checks"
)

// ErrNotLeader is returned by Store.Lead while another engine holds the lock.
var ErrNotLeader = errors.New("engine: another engine is the leader")

// ErrFenced is returned by a Lease when a newer leader took over.
var ErrFenced = errors.New("engine: lease epoch changed (fenced)")

// Job is one run of a check, handed to a Prober.
type Job struct {
	CheckID  uuid.UUID
	DeviceID uuid.UUID
	Type     string
	Host     string
	Port     int
	Echoes   int
	HTTP     checks.HTTPSpec
	Timeout  time.Duration
	// CachedIP is the last good resolution of Host and when it was made
	// (serve-stale DNS, ADR 0019); invalid when none.
	CachedIP netip.Addr
	CachedAt time.Time
}

// Resolution says how the address of a run was obtained.
type Resolution int

// Resolutions.
const (
	// ResolvedLiteral: the host is an IP address.
	ResolvedLiteral Resolution = iota
	// ResolvedFresh: the resolver answered; the engine caches the address.
	ResolvedFresh
	// ResolvedStale: the resolver failed temporarily and the cached address was used.
	ResolvedStale
	// ResolveFailed: the resolver failed temporarily and no usable cache existed.
	ResolveFailed
	// ResolveNotFound: the name does not exist (authoritative); the cache is dropped.
	ResolveNotFound
)

// Result is the outcome of one run. Probers never return errors: every
// failure is an outcome with a reason (ADR 0017).
type Result struct {
	CheckID   uuid.UUID
	At        time.Time
	Outcome   string
	Reason    string
	LatencyMs *float64
	RTTMinMs  *float64
	RTTMaxMs  *float64
	JitterMs  *float64
	LossPct   *float64
	// HTTPStatus and TLSCertExpiresAt are measured by http checks (ADR 0020).
	HTTPStatus       *int
	TLSCertExpiresAt *time.Time
	Address          netip.Addr
	Resolution       Resolution
	Duration         time.Duration
}

// Prober runs one job within ctx (bounded by the check timeout).
type Prober interface {
	Probe(ctx context.Context, j Job) Result
}

// CheckConfig is an enabled or disabled check as loaded from the database,
// with its stored state.
type CheckConfig struct {
	ID         uuid.UUID
	DeviceID   uuid.UUID
	Type       string
	Host       string
	Port       int
	Echoes     int
	HTTP       checks.HTTPSpec
	Interval   time.Duration
	Timeout    time.Duration
	Thresholds checks.Thresholds
	Enabled    bool
	State      checks.Machine
}

// DeviceRow is the stored engine-owned status of a device.
type DeviceRow struct {
	ID          uuid.UUID
	Status      string
	ICMPBlocked bool
}

// Snapshot is the configuration the engine runs: every check and device.
type Snapshot struct {
	Checks  []CheckConfig
	Devices []DeviceRow
}

// StateRow is the state of one check to write.
type StateRow struct {
	CheckID uuid.UUID
	State   checks.Machine
}

// CheckTransition is one row of check_transitions.
type CheckTransition struct {
	CheckID uuid.UUID
	checks.Transition
}

// DeviceChange is a new device status and, when the status changed, its transition.
type DeviceChange struct {
	DeviceID    uuid.UUID
	Status      string
	ICMPBlocked bool
	// Transition is nil when only ICMPBlocked changed.
	Transition *checks.Transition
}

// Batch is what one flush writes in one transaction.
type Batch struct {
	Results     []Result
	States      []StateRow
	Transitions []CheckTransition
	Devices     []DeviceChange
}

func (b Batch) empty() bool {
	return len(b.Results) == 0 && len(b.States) == 0 && len(b.Transitions) == 0 && len(b.Devices) == 0
}

// Store is the engine's persistence. Implemented by PgStore.
type Store interface {
	// Load returns every check (with its state) and device.
	Load(ctx context.Context) (Snapshot, error)
	// Lead takes the leader lock or returns ErrNotLeader. On success it bumps
	// the epoch and records the gap since the previous leader stopped.
	Lead(ctx context.Context, holder string, now time.Time) (Lease, error)
}

// Lease is held by the active engine until Release.
type Lease interface {
	Epoch() int64
	// Heartbeat records liveness; ErrFenced or a connection error means the
	// lease is lost.
	Heartbeat(ctx context.Context, now time.Time) error
	// Write stores b in one transaction after checking the epoch (ErrFenced).
	Write(ctx context.Context, b Batch) error
	// Release records a graceful stop at now (when stopped is true) and
	// frees the lock.
	Release(ctx context.Context, now time.Time, stopped bool)
}
