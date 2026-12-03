package engine

import (
	"log/slog"
	"net/netip"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/Mankeya/goops/internal/checks"
	"github.com/Mankeya/goops/internal/platform/metrics"
)

// Probe dependencies guarded by a circuit breaker (ADR 0019).
const (
	DependencyDNS  = "dns"
	DependencyICMP = "icmp"
)

// Breaker states (also the values of goops_probe_breaker_state).
const (
	BreakerClosed  = "closed"
	BreakerOpen    = "open"
	BreakerExpired = "expired"
)

// ADR 0019 named defaults.
const (
	breakerHold      = 5 * time.Minute
	healthyToClose   = 2
	failingToOpen    = 2 // consecutive canary rounds
	dnsWindow        = time.Minute
	dnsMinHosts      = 5
	icmpWindow       = 2 * time.Minute
	icmpMinDevices   = 5
	icmpOpenRatio    = 0.8
	icmpCloseRatio   = 0.5
	staleDNSValidity = 24 * time.Hour
)

// CanaryRound is what one 30 s health round measured. A nil pointer means
// no canaries of that kind are configured.
type CanaryRound struct {
	// DNSAllFailed: every DNS canary failed with a temporary error.
	DNSAllFailed *bool
	// ICMPAllFailed: no ICMP canary answered.
	ICMPAllFailed *bool
}

// BreakerStatus is the state of one breaker for the status API.
type BreakerStatus struct {
	State string
	Since time.Time
}

// breaker is the state machine of one dependency.
type breaker struct {
	state    string
	since    time.Time
	openedAt time.Time
	failing  int // consecutive failing canary rounds
	healthy  int // consecutive healthy rounds while not closed
}

// round advances the breaker. open is the opening condition of this round;
// healthy says the dependency looks fine. It returns true when the breaker
// just expired.
func (b *breaker) round(now time.Time, open, healthy bool) (changed, expired bool) {
	switch b.state {
	case BreakerClosed:
		if open {
			b.state, b.since, b.openedAt, b.healthy = BreakerOpen, now, now, 0
			return true, false
		}
	default:
		if healthy {
			b.healthy++
			if b.healthy >= healthyToClose {
				b.state, b.since, b.healthy = BreakerClosed, now, 0
				return true, false
			}
		} else {
			b.healthy = 0
		}
		if b.state == BreakerOpen && now.Sub(b.openedAt) >= breakerHold {
			b.state, b.since = BreakerExpired, now
			return true, true
		}
	}
	return false, false
}

// Breakers guards check state against DNS and ICMP failures of the probe
// itself (ADR 0019). The engine core calls Adjust and Expired; the probe
// health loop calls Round every 30 s. Safe for concurrent use.
type Breakers struct {
	mu       sync.Mutex
	logger   *slog.Logger
	gauge    metrics.GaugeVec
	stale    metrics.Counter
	breakers map[string]*breaker
	expired  []Expiry

	// Evidence from results, for installs without canaries.
	dnsFail map[string]time.Time // host -> last temporary resolver failure
	dnsOK   time.Time            // last successful resolution
	icmp    map[uuid.UUID]evidence
	tcp     map[uuid.UUID]evidence
}

type evidence struct {
	at time.Time
	ok bool
}

// NewBreakers returns closed breakers.
func NewBreakers(reg *metrics.Registry, logger *slog.Logger, now time.Time) *Breakers {
	b := &Breakers{
		logger: logger,
		gauge: reg.NewGaugeVec("goops_probe_breaker_state",
			"Probe dependency breaker: 0 closed, 1 open, 2 expired.", "dependency"),
		stale: reg.NewCounter("goops_dns_stale_results_total",
			"Results measured on a cached address while the resolver failed (serve-stale)."),
		breakers: map[string]*breaker{
			DependencyDNS:  {state: BreakerClosed, since: now},
			DependencyICMP: {state: BreakerClosed, since: now},
		},
		dnsFail: map[string]time.Time{}, icmp: map[uuid.UUID]evidence{}, tcp: map[uuid.UUID]evidence{},
	}
	for dep := range b.breakers {
		b.gauge.Set(0, dep)
	}
	return b
}

// Adjust records evidence and, while a breaker affecting c is not closed,
// turns a negative outcome into error/probe_degraded and holds the state.
// An ok is never changed: a reply is never false.
func (b *Breakers) Adjust(c CheckConfig, r Result) (Result, bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	switch r.Resolution {
	case ResolvedFresh, ResolveNotFound: // NXDOMAIN is an answer: the resolver works
		b.dnsOK = r.At
	case ResolvedStale, ResolveFailed:
		b.dnsFail[c.Host] = r.At
	}
	if r.Resolution == ResolvedStale {
		b.stale.Inc()
	}
	// Only measured outcomes are evidence: an error (icmp_unavailable,
	// dns_unavailable, probe_error) says nothing about the network path.
	if r.Outcome != checks.OutcomeError {
		e := evidence{at: r.At, ok: r.Outcome == checks.OutcomeOK}
		switch c.Type {
		case checks.TypeICMP:
			b.icmp[c.DeviceID] = e
		case checks.TypeTCP:
			b.tcp[c.DeviceID] = e
		}
	}

	negative := r.Outcome == checks.OutcomeFail || r.Outcome == checks.OutcomeTimeout
	degrade := (b.breakers[DependencyICMP].state != BreakerClosed && c.Type == checks.TypeICMP && negative) ||
		(b.breakers[DependencyDNS].state != BreakerClosed && r.Resolution == ResolveFailed)
	if !degrade {
		return r, false
	}
	r.Outcome, r.Reason = checks.OutcomeError, checks.ReasonProbeDegraded
	return r, true
}

// Expired returns the breakers that expired since the last call.
func (b *Breakers) Expired(time.Time) []Expiry {
	b.mu.Lock()
	defer b.mu.Unlock()
	out := b.expired
	b.expired = nil
	return out
}

// Round advances both breakers with this round's canary results and the
// evidence gathered from results.
func (b *Breakers) Round(now time.Time, c CanaryRound) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.prune(now)

	// DNS: canaries, or without them >= 5 hosts failing and no success in 60 s.
	var dnsOpen, dnsHealthy bool
	if c.DNSAllFailed != nil {
		dnsOpen, dnsHealthy = b.canary(DependencyDNS, *c.DNSAllFailed), !*c.DNSAllFailed
	} else {
		failing := len(b.dnsFail) >= dnsMinHosts && now.Sub(b.dnsOK) > dnsWindow
		dnsOpen, dnsHealthy = failing, !failing
	}
	b.advance(DependencyDNS, now, dnsOpen, dnsHealthy)

	// ICMP: canaries, or >= 5 devices and >= 80 % of devices with both check
	// types showing ICMP failing while TCP is up; closes below 50 %.
	failing, both := 0, 0
	for dev, i := range b.icmp {
		t, ok := b.tcp[dev]
		if !ok {
			continue
		}
		both++
		if !i.ok && t.ok {
			failing++
		}
	}
	ratio := 0.0
	if both > 0 {
		ratio = float64(failing) / float64(both)
	}
	icmpOpen := failing >= icmpMinDevices && ratio >= icmpOpenRatio
	icmpHealthy := failing < icmpMinDevices || ratio < icmpCloseRatio
	if c.ICMPAllFailed != nil {
		icmpOpen = b.canary(DependencyICMP, *c.ICMPAllFailed) || icmpOpen
		icmpHealthy = icmpHealthy && !*c.ICMPAllFailed
	}
	b.advance(DependencyICMP, now, icmpOpen, icmpHealthy)
}

// canary counts consecutive failing canary rounds; 2 open the breaker.
func (b *Breakers) canary(dep string, failed bool) bool {
	br := b.breakers[dep]
	if !failed {
		br.failing = 0
		return false
	}
	br.failing++
	return br.failing >= failingToOpen
}

func (b *Breakers) advance(dep string, now time.Time, open, healthy bool) {
	br := b.breakers[dep]
	changed, expired := br.round(now, open, healthy)
	if !changed {
		return
	}
	b.gauge.Set(map[string]float64{BreakerClosed: 0, BreakerOpen: 1, BreakerExpired: 2}[br.state], dep)
	b.logger.Warn("probe breaker changed", "dependency", dep, "state", br.state)
	if expired {
		b.expired = append(b.expired, Expiry{OpenedAt: br.openedAt, Affects: affects(dep, now)})
	}
}

// affects selects the checks a breaker expiry makes unknown: all icmp
// checks, or hostname checks without a usable cached address.
func affects(dep string, now time.Time) func(CheckConfig, checks.Machine) bool {
	if dep == DependencyICMP {
		return func(c CheckConfig, _ checks.Machine) bool { return c.Type == checks.TypeICMP }
	}
	return func(c CheckConfig, s checks.Machine) bool {
		if _, err := netip.ParseAddr(c.Host); err == nil {
			return false
		}
		return !s.ResolvedIP.IsValid() || now.Sub(s.ResolvedAt) >= staleDNSValidity
	}
}

// prune forgets evidence outside the windows.
func (b *Breakers) prune(now time.Time) {
	for h, at := range b.dnsFail {
		if now.Sub(at) > dnsWindow {
			delete(b.dnsFail, h)
		}
	}
	for _, m := range []map[uuid.UUID]evidence{b.icmp, b.tcp} {
		for dev, e := range m {
			if now.Sub(e.at) > icmpWindow {
				delete(m, dev)
			}
		}
	}
}

// Status returns the state of each breaker.
func (b *Breakers) Status() map[string]BreakerStatus {
	b.mu.Lock()
	defer b.mu.Unlock()
	out := make(map[string]BreakerStatus, len(b.breakers))
	for dep, br := range b.breakers {
		out[dep] = BreakerStatus{State: br.state, Since: br.since}
	}
	return out
}
