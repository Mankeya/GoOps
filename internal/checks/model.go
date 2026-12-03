// Package checks owns the checks of a device and their current state
// (ADR 0017). The API writes check configuration; the state is written only
// by the Monitor Engine (ADR 0018) and read here.
package checks

import (
	"errors"
	"net/url"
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
	// same type, port and path.
	ErrDuplicate = errors.New("check already exists for this device, type, port and path")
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
	TypeHTTP = "http"
)

// Schemes of http checks (ADR 0020).
const (
	SchemeHTTP  = "http"
	SchemeHTTPS = "https"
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
	DefaultPath             = "/"
	DefaultStatusMin        = 200
	DefaultStatusMax        = 399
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
	maxPathLen         = 1024
	minStatus          = 100
	maxStatus          = 599
)

// HTTPSpec is the request of an http check (ADR 0020); the zero value for
// other types. The host is always the device host.
type HTTPSpec struct {
	Scheme string
	// Path is the request path with an optional query.
	Path string
	// TLSVerify verifies the certificate chain and name (https only).
	TLSVerify bool
	// StatusMin and StatusMax bound the status codes that count as ok.
	StatusMin int
	StatusMax int
}

// Check is a configured measurement of a device. Port is set only for tcp
// and http, Echoes only for icmp and HTTP only for http; zero means absent.
type Check struct {
	ID               uuid.UUID
	DeviceID         uuid.UUID
	Type             string
	Port             int
	Echoes           int
	HTTP             HTTPSpec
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
	HTTP             HTTPInput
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
	HTTP             HTTPInput
	IntervalSeconds  *int
	TimeoutSeconds   *int
	FailThreshold    *int
	RecoverThreshold *int
	Enabled          *bool
}

// HTTPInput holds the optional http fields of a create or update request.
type HTTPInput struct {
	Scheme    *string
	Path      *string
	TLSVerify *bool
	StatusMin *int
	StatusMax *int
}

// present tells which type-specific fields a request carried, so a field
// that does not belong to the type is reported instead of silently ignored.
type present struct {
	port, echoes, scheme, path, tlsVerify, status bool
}

func presence(port, echoes *int, h HTTPInput) present {
	return present{
		port: port != nil, echoes: echoes != nil, scheme: h.Scheme != nil, path: h.Path != nil,
		tlsVerify: h.TLSVerify != nil, status: h.StatusMin != nil || h.StatusMax != nil,
	}
}

func (in CreateInput) present() present { return presence(in.Port, in.Echoes, in.HTTP) }

func (in UpdateInput) present() present { return presence(in.Port, in.Echoes, in.HTTP) }

// build returns the check described by in, filling defaults from d. An http
// check without a port gets the default port of its scheme.
func (in CreateInput) build(d Device) Check {
	c := Check{
		DeviceID: d.ID, Type: in.Type, IntervalSeconds: d.IntervalSeconds, TimeoutSeconds: d.TimeoutSeconds,
		FailThreshold: DefaultFailThreshold, RecoverThreshold: DefaultRecoverThreshold, Enabled: true,
	}
	switch in.Type {
	case TypeICMP:
		c.Echoes = DefaultEchoes
	case TypeHTTP:
		c.HTTP = HTTPSpec{Path: DefaultPath, TLSVerify: true, StatusMin: DefaultStatusMin, StatusMax: DefaultStatusMax}
		if in.Port == nil && in.HTTP.Scheme != nil {
			c.Port = defaultPort(*in.HTTP.Scheme)
		}
	}
	return UpdateInput{
		Port: in.Port, Echoes: in.Echoes, HTTP: in.HTTP, IntervalSeconds: in.IntervalSeconds, TimeoutSeconds: in.TimeoutSeconds,
		FailThreshold: in.FailThreshold, RecoverThreshold: in.RecoverThreshold, Enabled: in.Enabled,
	}.apply(c)
}

func defaultPort(scheme string) int {
	switch scheme {
	case SchemeHTTP:
		return 80
	case SchemeHTTPS:
		return 443
	}
	return 0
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
	set(&c.HTTP.StatusMin, in.HTTP.StatusMin)
	set(&c.HTTP.StatusMax, in.HTTP.StatusMax)
	if in.HTTP.Scheme != nil {
		c.HTTP.Scheme = *in.HTTP.Scheme
		if c.HTTP.Scheme == SchemeHTTP {
			// tlsVerify is hidden on plain http; reset it so a later switch
			// back to https does not silently keep verification off.
			c.HTTP.TLSVerify = true
		}
	}
	if in.HTTP.Path != nil {
		c.HTTP.Path = *in.HTTP.Path
	}
	if in.HTTP.TLSVerify != nil {
		c.HTTP.TLSVerify = *in.HTTP.TLSVerify
	}
	if in.Enabled != nil {
		c.Enabled = *in.Enabled
	}
	return c
}

// validate returns the field errors of c; p tells which type-specific fields
// the request carried.
func (c Check) validate(p present) error {
	var errs validation.Errors
	notAllowed := func(set bool, field, code, msg string) {
		if set {
			errs.Add(field, code, msg)
		}
	}
	if c.Type != TypeHTTP {
		notAllowed(p.scheme, "scheme", "scheme.not_allowed", "scheme applies only to http checks")
		notAllowed(p.path, "path", "path.not_allowed", "path applies only to http checks")
		notAllowed(p.tlsVerify, "tlsVerify", "tls_verify.not_allowed", "tlsVerify applies only to https checks")
		notAllowed(p.status, "expectedStatus", "expected_status.not_allowed", "expected status applies only to http checks")
	}
	switch c.Type {
	case TypeTCP:
		if c.Port < 1 || c.Port > maxPort {
			errs.Add("port", "port.out_of_range", "port is required for tcp checks and must be between 1 and 65535")
		}
		notAllowed(p.echoes, "echoes", "echoes.not_allowed", "echoes applies only to icmp checks")
	case TypeICMP:
		notAllowed(p.port, "port", "port.not_allowed", "port applies only to tcp and http checks")
		if c.Echoes < 1 || c.Echoes > maxEchoes {
			errs.Add("echoes", "echoes.out_of_range", "echoes must be between 1 and 10")
		}
	case TypeHTTP:
		notAllowed(p.echoes, "echoes", "echoes.not_allowed", "echoes applies only to icmp checks")
		c.HTTP.validate(c.Port, p, &errs)
	default:
		errs.Add("type", "type.invalid", "type must be icmp, tcp or http")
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

// validate adds the field errors of an http check to errs.
func (h HTTPSpec) validate(port int, p present, errs *validation.Errors) {
	switch h.Scheme {
	case SchemeHTTP:
		if p.tlsVerify {
			errs.Add("tlsVerify", "tls_verify.not_allowed", "tlsVerify applies only to https checks")
		}
	case SchemeHTTPS:
	default:
		errs.Add("scheme", "scheme.invalid", "scheme is required for http checks and must be http or https")
	}
	if port < 1 || port > maxPort {
		errs.Add("port", "port.out_of_range", "port must be between 1 and 65535")
	}
	if !validPath(h.Path) {
		errs.Add("path", "path.invalid",
			"path must start with / and have at most 1024 printable ASCII characters, without spaces or #")
	}
	switch {
	case h.StatusMin < minStatus || h.StatusMin > maxStatus || h.StatusMax < minStatus || h.StatusMax > maxStatus:
		errs.Add("expectedStatus", "expected_status.out_of_range", "expected status codes must be between 100 and 599")
	case h.StatusMin > h.StatusMax:
		errs.Add("expectedStatus", "expected_status.inverted", "expectedStatusMin must not be above expectedStatusMax")
	}
}

// validPath accepts an origin-form request target: a leading slash, then
// printable ASCII without spaces; '#' is excluded because a fragment is never
// sent to the server.
func validPath(path string) bool {
	if len(path) == 0 || len(path) > maxPathLen || path[0] != '/' {
		return false
	}
	for i := range len(path) {
		if b := path[i]; b <= ' ' || b > '~' || b == '#' {
			return false
		}
	}
	// The probe builds its URL from the path; a bad escape such as "%zz" would
	// fail every run, so it is rejected here.
	_, err := url.ParseRequestURI(path)
	return err == nil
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
