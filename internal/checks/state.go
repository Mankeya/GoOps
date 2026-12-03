package checks

import (
	"net/netip"
	"time"
)

// Result outcomes (ADR 0017). Only ok, fail and timeout move a check
// between up and down; error never does.
const (
	OutcomeOK      = "ok"
	OutcomeFail    = "fail"
	OutcomeTimeout = "timeout"
	OutcomeError   = "error"
)

// Reasons of results and states (ADR 0017/0019/0020; ReasonStale is in model.go).
const (
	ReasonNoReply         = "no_reply"
	ReasonRefused         = "refused"
	ReasonUnreachable     = "unreachable"
	ReasonTimeout         = "timeout"
	ReasonDNS             = "dns"
	ReasonDNSUnavailable  = "dns_unavailable"
	ReasonICMPUnavailable = "icmp_unavailable"
	ReasonTargetDenied    = "target_denied"
	ReasonProbeError      = "probe_error"
	ReasonProbeDegraded   = "probe_degraded"
	ReasonHTTPStatus      = "http_status"
	ReasonTLS             = "tls"
	ReasonOther           = "other"
)

// State machine constants (ADR 0017).
const (
	// errorsToUnknown consecutive errors make a check unknown.
	errorsToUnknown = 3
	// recentTransitions is how many transition times are kept for flapping.
	recentTransitions = 5
	// flapWindow: 5 transitions inside it set flapping; that long without a
	// transition clears it.
	flapWindow = 10 * time.Minute
)

// Machine is the full engine-owned state of a check (table check_state).
// Zero times mean "none".
type Machine struct {
	Status            string
	Reason            string
	Since             time.Time
	FailStreak        int
	OkStreak          int
	ErrorStreak       int
	StreakStartedAt   time.Time
	LastResultAt      time.Time
	LastOutcome       string
	LastLatencyMs     *float64
	ResolvedIP        netip.Addr
	ResolvedAt        time.Time
	Flapping          bool
	RecentTransitions []time.Time
}

// NewMachine returns the state of a new check: unknown since at.
func NewMachine(at time.Time) Machine {
	return Machine{Status: StatusUnknown, Since: at}
}

// Thresholds are the confirmation streaks of a check.
type Thresholds struct {
	Fail    int
	Recover int
}

// Observation is one result as the state machine sees it.
type Observation struct {
	At        time.Time
	Outcome   string
	Reason    string
	LatencyMs *float64
}

// Transition is a change of status, stamped at the first result of the
// confirming streak.
type Transition struct {
	At     time.Time
	From   string
	To     string
	Reason string
}

// Apply returns the state after o and the transition it caused, if any.
//   - unknown: the first ok makes it up; Fail consecutive fail/timeout make it down.
//   - up: Fail consecutive fail/timeout make it down.
//   - down: Recover consecutive ok make it up.
//   - error neither advances nor resets the ok/fail streaks; errorsToUnknown
//     consecutive errors make the check unknown (probe_error), after which the
//     rules for a new check apply.
func (m Machine) Apply(o Observation, th Thresholds) (Machine, *Transition) {
	m = m.observe(o)
	var tr *Transition
	switch o.Outcome {
	case OutcomeOK:
		if m.OkStreak == 0 {
			m.StreakStartedAt = o.At
		}
		m.OkStreak++
		m.FailStreak, m.ErrorStreak = 0, 0
		switch {
		case m.Status == StatusUnknown:
			tr = m.transition(StatusUp, "", m.StreakStartedAt)
		case m.Status == StatusDown && m.OkStreak >= th.Recover:
			tr = m.transition(StatusUp, "", m.StreakStartedAt)
		}
	case OutcomeFail, OutcomeTimeout:
		if m.FailStreak == 0 {
			m.StreakStartedAt = o.At
		}
		m.FailStreak++
		m.OkStreak, m.ErrorStreak = 0, 0
		if m.Status != StatusDown && m.FailStreak >= th.Fail {
			reason := o.Reason
			if reason == "" {
				reason = ReasonTimeout
			}
			tr = m.transition(StatusDown, reason, m.StreakStartedAt)
		}
	case OutcomeError:
		m.ErrorStreak++
		if m.Status != StatusUnknown && m.ErrorStreak >= errorsToUnknown {
			tr = m.transition(StatusUnknown, ReasonProbeError, o.At)
		}
	}
	if tr != nil {
		m = m.record(*tr)
		if tr.To == StatusUnknown {
			m.FailStreak, m.OkStreak, m.StreakStartedAt = 0, 0, time.Time{}
		}
	}
	m.Flapping = m.flapping(o.At)
	return m, tr
}

// Hold records o as the last result without touching streaks or status. The
// engine uses it while a probe circuit breaker is open (ADR 0019).
func (m Machine) Hold(o Observation) Machine {
	return m.observe(o)
}

// Stale makes a check unknown/stale when no result arrived for 3 intervals,
// measured from the later of its last result and ref (the end of an engine
// gap, ADR 0018), stamped one interval after that point (when the missing
// result was due). Unknown checks and checks without results are unchanged.
func (m Machine) Stale(now time.Time, interval time.Duration, ref time.Time) (Machine, *Transition) {
	m.Flapping = m.flapping(now)
	if m.Status == StatusUnknown || m.LastResultAt.IsZero() {
		return m, nil
	}
	last := m.LastResultAt
	if ref.After(last) {
		last = ref
	}
	if now.Sub(last) <= staleIntervals*interval {
		return m, nil
	}
	tr := m.transition(StatusUnknown, ReasonStale, last.Add(interval))
	m = m.record(*tr)
	m.FailStreak, m.OkStreak, m.ErrorStreak, m.StreakStartedAt = 0, 0, 0, time.Time{}
	return m, tr
}

// Degrade makes a check unknown/probe_degraded stamped at openedAt, unless it
// is already unknown or got an ok since then (ADR 0019 breaker expiry).
func (m Machine) Degrade(openedAt time.Time) (Machine, *Transition) {
	if m.Status == StatusUnknown || (m.LastOutcome == OutcomeOK && !m.LastResultAt.Before(openedAt)) {
		return m, nil
	}
	tr := m.transition(StatusUnknown, ReasonProbeDegraded, openedAt)
	m = m.record(*tr)
	m.FailStreak, m.OkStreak, m.ErrorStreak, m.StreakStartedAt = 0, 0, 0, time.Time{}
	return m, tr
}

func (m Machine) observe(o Observation) Machine {
	m.LastResultAt, m.LastOutcome, m.LastLatencyMs = o.At, o.Outcome, o.LatencyMs
	return m
}

// transition builds a change to status, never stamped before the previous one.
func (m Machine) transition(to, reason string, at time.Time) *Transition {
	if at.Before(m.Since) {
		at = m.Since
	}
	return &Transition{At: at, From: m.Status, To: to, Reason: reason}
}

func (m Machine) record(tr Transition) Machine {
	m.Status, m.Reason, m.Since = tr.To, tr.Reason, tr.At
	recent := append(append([]time.Time(nil), m.RecentTransitions...), tr.At)
	if len(recent) > recentTransitions {
		recent = recent[len(recent)-recentTransitions:]
	}
	m.RecentTransitions = recent
	return m
}

// flapping: 5 transitions within 10 minutes set it; it stays set until 10
// minutes pass without a transition.
func (m Machine) flapping(now time.Time) bool {
	n := len(m.RecentTransitions)
	if n == 0 {
		return false
	}
	last := m.RecentTransitions[n-1]
	if now.Sub(last) >= flapWindow {
		return false
	}
	if n == recentTransitions && last.Sub(m.RecentTransitions[0]) <= flapWindow {
		return true
	}
	return m.Flapping
}

// DeviceCheck is what the device status needs from one check.
type DeviceCheck struct {
	Type    string
	Status  string
	Enabled bool
}

// DeviceStatus is the worst status of the enabled checks (down > unknown >
// up), or unknown without enabled checks. An icmp check that is down while a
// tcp or http check of the device is up counts as up, and icmpBlocked reports it
// (ADR 0017: never decide a device from ICMP alone).
func DeviceStatus(cs []DeviceCheck) (status string, icmpBlocked bool) {
	reachable, hasEnabled := false, false
	for _, c := range cs {
		if c.Enabled && (c.Type == TypeTCP || c.Type == TypeHTTP) && c.Status == StatusUp {
			reachable = true
		}
	}
	rank := map[string]int{StatusUp: 0, StatusUnknown: 1, StatusDown: 2}
	worst := StatusUp
	for _, c := range cs {
		if !c.Enabled {
			continue
		}
		hasEnabled = true
		s := c.Status
		if c.Type == TypeICMP && s == StatusDown && reachable {
			s, icmpBlocked = StatusUp, true
		}
		if rank[s] > rank[worst] {
			worst = s
		}
	}
	if !hasEnabled {
		return StatusUnknown, false
	}
	return worst, icmpBlocked
}
