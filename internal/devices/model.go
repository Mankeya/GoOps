// Package devices owns device registration. A device is unique per
// (network, host) (ADR 0013); its status is owned by the Monitor Engine.
package devices

import (
	"errors"
	"net/netip"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/Mankeya/goops/internal/platform/validation"
)

// Domain errors. The HTTP layer maps them to problem responses (404, 409, 400).
var (
	// ErrNotFound is returned when no device has the requested id.
	ErrNotFound = errors.New("device not found")
	// ErrHostConflict is returned when the host is already registered in the
	// same network (unique (network_id, host), ADR 0013).
	ErrHostConflict = errors.New("host already registered in this network")
	// ErrNetworkNotFound is returned when networkId references no network.
	ErrNetworkNotFound = errors.New("network not found")
)

// Enumerations (mirror the OpenAPI enums and table CHECK constraints).
var (
	validTypes   = map[string]bool{"server": true, "switch": true, "router": true, "firewall": true, "other": true}
	validMethods = map[string]bool{"agentless": true, "agent": true}
)

// Defaults and limits.
const (
	StatusUnknown          = "unknown"
	DefaultIntervalSeconds = 60
	DefaultTimeoutSeconds  = 5
	minIntervalSeconds     = 10
	maxIntervalSeconds     = 86400
	maxTimeoutSeconds      = 60
)

// Device is a monitored host or network equipment.
type Device struct {
	ID              uuid.UUID
	NetworkID       uuid.UUID
	Name            string
	Host            string
	Type            string
	Group           string
	Method          string
	IntervalSeconds int
	TimeoutSeconds  int
	Status          string
	// ICMPBlocked: an icmp check is down while a tcp check is up (engine-written, ADR 0017).
	ICMPBlocked bool
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

// CreateInput is the data needed to register a device.
type CreateInput struct {
	NetworkID       uuid.UUID
	Name            string
	Host            string
	Type            string
	Group           string
	Method          string
	IntervalSeconds *int
	TimeoutSeconds  *int
}

// UpdateInput is a partial update; nil fields stay unchanged.
type UpdateInput struct {
	Name            *string
	Host            *string
	Type            *string
	Group           *string
	Method          *string
	IntervalSeconds *int
	TimeoutSeconds  *int
}

// ListFilter narrows a device listing; nil fields do not filter.
type ListFilter struct {
	NetworkID *uuid.UUID
	Group     *string
	Status    *string
}

// apply merges a partial update into d.
func (in UpdateInput) apply(d Device) Device {
	set := func(dst *string, v *string) {
		if v != nil {
			*dst = *v
		}
	}
	set(&d.Name, in.Name)
	set(&d.Host, in.Host)
	set(&d.Type, in.Type)
	set(&d.Group, in.Group)
	set(&d.Method, in.Method)
	if in.IntervalSeconds != nil {
		d.IntervalSeconds = *in.IntervalSeconds
	}
	if in.TimeoutSeconds != nil {
		d.TimeoutSeconds = *in.TimeoutSeconds
	}
	return d
}

// normalize trims text fields and puts host in canonical form. It returns
// the field errors of the resulting device; the same rules apply to create
// and to the merged result of an update.
func (d *Device) normalize() error {
	var errs validation.Errors
	d.Name = strings.TrimSpace(d.Name)
	d.Group = strings.TrimSpace(d.Group)
	if n := utf8.RuneCountInString(d.Name); n < 1 || n > 100 {
		errs.Add("name", "name.length", "name must have 1 to 100 characters")
	}
	if host, ok := NormalizeHost(d.Host); ok {
		d.Host = host
	} else {
		errs.Add("host", "host.invalid", "host must be an IP address or a valid DNS hostname")
	}
	if !validTypes[d.Type] {
		errs.Add("type", "type.invalid", "type must be one of server, switch, router, firewall, other")
	}
	if utf8.RuneCountInString(d.Group) > 100 {
		errs.Add("group", "group.length", "group must have at most 100 characters")
	}
	if !validMethods[d.Method] {
		errs.Add("method", "method.invalid", "method must be agentless or agent")
	}
	if d.IntervalSeconds < minIntervalSeconds || d.IntervalSeconds > maxIntervalSeconds {
		errs.Add("intervalSeconds", "interval.out_of_range", "intervalSeconds must be between 10 and 86400")
	}
	switch {
	case d.TimeoutSeconds < 1 || d.TimeoutSeconds > maxTimeoutSeconds:
		errs.Add("timeoutSeconds", "timeout.out_of_range", "timeoutSeconds must be between 1 and 60")
	case d.TimeoutSeconds >= d.IntervalSeconds:
		errs.Add("timeoutSeconds", "timeout.not_below_interval", "timeoutSeconds must be lower than intervalSeconds")
	}
	return errs.Err()
}

var hostLabel = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$`)

// NormalizeHost returns the canonical form of an IP address (no zone) or a
// lower-case RFC 1123 hostname, and false when host is neither.
func NormalizeHost(host string) (string, bool) {
	host = strings.TrimSpace(host)
	if addr, err := netip.ParseAddr(host); err == nil {
		if addr.Zone() != "" {
			return "", false
		}
		return addr.Unmap().String(), true
	}
	host = strings.TrimSuffix(strings.ToLower(host), ".")
	if host == "" || len(host) > 253 {
		return "", false
	}
	allNumeric := true
	for _, label := range strings.Split(host, ".") {
		if !hostLabel.MatchString(label) {
			return "", false
		}
		if strings.Trim(label, "0123456789") != "" {
			allNumeric = false
		}
	}
	// "10.0.0.256" is a mistyped address, not a hostname.
	if allNumeric {
		return "", false
	}
	return host, true
}
