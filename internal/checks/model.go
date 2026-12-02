// Package checks owns the checks of a device and their current state
// (ADR 0017). The API writes check configuration; the state is written only
// by the Monitor Engine (ADR 0018) and read here.
package checks

import (
	"errors"
	"time"

	"github.com/google/uuid"

	"github.com/Mankeya/goops/internal/platform/validation"
)

// Domain errors. The HTTP layer maps them to problem responses.
var (
	// ErrNotFound is returned when no check has the requested id.
	ErrNotFound = errors.New("check not found")
	// ErrDeviceNotFound is returned when the device of a check does not exist.
	ErrDeviceNotFound = errors.New("device not found")
	// ErrDuplicate is returned when the device already has a check with the
	// same type and port.
	ErrDuplicate = errors.New("check already exists for this device, type and port")
	// ErrDeviceLimit is returned when the device already has MaxPerDevice checks.
	ErrDeviceLimit = errors.New("device check limit reached")
	// ErrCapacityExceeded is returned when the enabled checks would plan more
	// results per second than the design limit (ADR 0014).
	ErrCapacityExceeded = errors.New("planned check load exceeds the design limit")
	// ErrTargetDenied is returned when the device host is an IP address that
	// the outbound policy denies.
	ErrTargetDenied = errors.New("device address is denied by the outbound policy")
)

// Check types.
const (
	TypeICMP = "icmp"
	TypeTCP  = "tcp"
)

// State statuses and the reason used for read-time staleness.
const (
	StatusUp      = "up"
	StatusDown    = "down"
	StatusUnknown = "unknown"
	ReasonStale   = "stale"
)

// Defaults and limits (ADR 0014, 0016, 0017).
const (
	DefaultEchoes           = 3
	DefaultFailThreshold    = 3
	DefaultRecoverThreshold = 2
	// MaxPerDevice caps the checks of one device.
	MaxPerDevice = 20
	// MaxResultsPerSecond caps the planned load of all enabled checks.
	MaxResultsPerSecond = 300
	// staleIntervals is how many intervals without a result make a check stale.
	staleIntervals = 3
	// echoSpacing is the delay between echoes of one ICMP run (ADR 0016).
	echoSpacing = 200 * time.Millisecond

	minIntervalSeconds = 10
	maxIntervalSeconds = 86400
	maxTimeoutSeconds  = 60
	maxEchoes          = 10
	maxThreshold       = 10
	maxPort            = 65535
)

// Check is a configured measurement of a device. Port is set only for tcp
// and Echoes only for icmp; zero means absent.
type Check struct {
	ID               uuid.UUID
	DeviceID         uuid.UUID
	Type             string
	Port             int
	Echoes           int
	IntervalSeconds  int
	TimeoutSeconds   int
	FailThreshold    int
	RecoverThreshold int
	Enabled          bool
	CreatedAt        time.Time
	UpdatedAt        time.Time
	State            State
}

// State is the engine-owned current state of a check. Optional values are
// nil until the first result.
type State struct {
	Status       string
	Reason       *string
	Since        time.Time
	LastResultAt *time.Time
	LastOutcome  *string
	LatencyMs    *float64
	Flapping     bool
}

// Device is what checks need from the device a check belongs to.
type Device struct {
	ID              uuid.UUID
	Host            string
	IntervalSeconds int
	TimeoutSeconds  int
}

// CreateInput is the data for a new check; nil fields take their default
// (interval and timeout from the device).
type CreateInput struct {
	Type             string
	Port             *int
	Echoes           *int
	IntervalSeconds  *int
	TimeoutSeconds   *int
	FailThreshold    *int
	RecoverThreshold *int
	Enabled          *bool
}

// UpdateInput is a partial update; nil fields stay unchanged. The type of a
// check cannot change.
type UpdateInput struct {
	Port             *int
	Echoes           *int
	IntervalSeconds  *int
	TimeoutSeconds   *int
	FailThreshold    *int
	RecoverThreshold *int
	Enabled          *bool
}

// build returns the check described by in, filling defaults from d.
func (in CreateInput) build(d Device) Check {
	c := Check{
		DeviceID: d.ID, Type: in.Type, IntervalSeconds: d.IntervalSeconds, TimeoutSeconds: d.TimeoutSeconds,
		FailThreshold: DefaultFailThreshold, RecoverThreshold: DefaultRecoverThreshold, Enabled: true,
	}
	if in.Type == TypeICMP {
		c.Echoes = DefaultEchoes
	}
	return UpdateInput{
		Port: in.Port, Echoes: in.Echoes, IntervalSeconds: in.IntervalSeconds, TimeoutSeconds: in.TimeoutSeconds,
		FailThreshold: in.FailThreshold, RecoverThreshold: in.RecoverThreshold, Enabled: in.Enabled,
	}.apply(c)
}

// apply merges a partial update into c.
func (in UpdateInput) apply(c Check) Check {
	set := func(dst *int, v *int) {
		if v != nil {
			*dst = *v
		}
	}
	set(&c.Port, in.Port)
	set(&c.Echoes, in.Echoes)
	set(&c.IntervalSeconds, in.IntervalSeconds)
	set(&c.TimeoutSeconds, in.TimeoutSeconds)
	set(&c.FailThreshold, in.FailThreshold)
	set(&c.RecoverThreshold, in.RecoverThreshold)
	if in.Enabled != nil {
		c.Enabled = *in.Enabled
	}
	return c
}

// validate returns the field errors of c. portSet and echoesSet tell whether
// the request carried those fields, so a field that does not belong to the
// type is reported instead of silently ignored.
func (c Check) validate(portSet, echoesSet bool) error {
	var errs validation.Errors
	switch c.Type {
	case TypeTCP:
		if c.Port < 1 || c.Port > maxPort {
			errs.Add("port", "port.out_of_range", "port is required for tcp checks and must be between 1 and 65535")
		}
		if echoesSet {
			errs.Add("echoes", "echoes.not_allowed", "echoes applies only to icmp checks")
		}
	case TypeICMP:
		if portSet {
			errs.Add("port", "port.not_allowed", "port applies only to tcp checks")
		}
		if c.Echoes < 1 || c.Echoes > maxEchoes {
			errs.Add("echoes", "echoes.out_of_range", "echoes must be between 1 and 10")
		}
	default:
		errs.Add("type", "type.invalid", "type must be icmp or tcp")
	}
	if c.IntervalSeconds < minIntervalSeconds || c.IntervalSeconds > maxIntervalSeconds {
		errs.Add("intervalSeconds", "interval.out_of_range", "intervalSeconds must be between 10 and 86400")
	}
	switch {
	case c.TimeoutSeconds < 1 || c.TimeoutSeconds > maxTimeoutSeconds:
		errs.Add("timeoutSeconds", "timeout.out_of_range", "timeoutSeconds must be between 1 and 60")
	case c.TimeoutSeconds >= c.IntervalSeconds:
		errs.Add("timeoutSeconds", "timeout.not_below_interval", "timeoutSeconds must be lower than intervalSeconds")
	case c.Type == TypeICMP && c.Echoes >= 1 &&
		time.Duration(c.Echoes-1)*echoSpacing >= time.Duration(c.TimeoutSeconds)*time.Second:
		errs.Add("echoes", "echoes.exceed_timeout", "(echoes - 1) x 200 ms must be lower than timeoutSeconds")
	}
	if c.FailThreshold < 1 || c.FailThreshold > maxThreshold {
		errs.Add("failThreshold", "fail_threshold.out_of_range", "failThreshold must be between 1 and 10")
	}
	if c.RecoverThreshold < 1 || c.RecoverThreshold > maxThreshold {
		errs.Add("recoverThreshold", "recover_threshold.out_of_range", "recoverThreshold must be between 1 and 10")
	}
	return errs.Err()
}

// Effective returns the state to report at now: a check without a result for
// 3 intervals is unknown/stale even before the engine writes it (ADR 0017),
// for example while the engine is down. The stored state is not changed.
func (c Check) Effective(now time.Time) State {
	s := c.State
	if s.Status == StatusUnknown {
		return s
	}
	last := c.CreatedAt
	if s.LastResultAt != nil {
		last = *s.LastResultAt
	}
	window := time.Duration(staleIntervals*c.IntervalSeconds) * time.Second
	if now.Sub(last) > window {
		reason := ReasonStale
		s.Status, s.Reason, s.Since = StatusUnknown, &reason, last.Add(time.Duration(c.IntervalSeconds)*time.Second)
	}
	return s
}
