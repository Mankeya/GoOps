package engine

import (
	"time"

	"github.com/Mankeya/goops/internal/checks"
)

// Guard protects check state from failures of the probe itself (ADR 0019).
// The core goroutine calls it; implementations that also receive signals
// from other goroutines must synchronize internally.
type Guard interface {
	// Adjust sees every result before evaluation. While a breaker that
	// affects c is open it turns a negative outcome into error/probe_degraded
	// and returns hold = true: the state keeps its status and counters.
	Adjust(c CheckConfig, r Result) (Result, bool)
	// Expired returns the breakers that expired since the last call.
	Expired(now time.Time) []Expiry
}

// Expiry is a breaker that stayed open past its hold: the checks it affects
// that got no ok since OpenedAt become unknown/probe_degraded from then.
type Expiry struct {
	OpenedAt time.Time
	Affects  func(c CheckConfig, s checks.Machine) bool
}

// noGuard is used when no probe health guards are configured.
type noGuard struct{}

// Adjust returns r unchanged.
func (noGuard) Adjust(_ CheckConfig, r Result) (Result, bool) { return r, false }

// Expired returns nothing.
func (noGuard) Expired(time.Time) []Expiry { return nil }
