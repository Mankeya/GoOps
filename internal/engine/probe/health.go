package probe

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/netip"
	"sync"
	"time"

	"github.com/Mankeya/goops/internal/engine"
	"github.com/Mankeya/goops/internal/platform/metrics"
)

// Health intervals and per-probe timeouts (ADR 0016/0019).
const (
	roundEvery    = 30 * time.Second
	selfTestEvery = 10 * time.Minute
	canaryTimeout = 2 * time.Second
)

// RoundSink receives one canary round (engine.Breakers).
type RoundSink interface {
	Round(now time.Time, r engine.CanaryRound)
}

// Health runs the ICMP self-test (startup and every 10 minutes) and the
// canary rounds that feed the probe breakers (every 30 s).
type Health struct {
	pinger       Pinger
	resolver     Resolver
	sink         RoundSink
	logger       *slog.Logger
	now          func() time.Time
	dnsCanaries  []string
	icmpCanaries []netip.Addr
	available    metrics.Gauge

	mu        sync.Mutex
	icmpState int // -1 not tested yet, 0 unavailable, 1 available
	testedAt  time.Time
}

// HealthConfig lists the canaries (GOOPS_PROBE_DNS_CANARIES,
// GOOPS_PROBE_ICMP_CANARIES). ICMP canaries must pass the outbound policy;
// main checks that at startup.
type HealthConfig struct {
	DNSCanaries  []string
	ICMPCanaries []netip.Addr
}

// NewHealth returns the probe health loop.
func NewHealth(cfg HealthConfig, pinger Pinger, resolver Resolver, sink RoundSink, reg *metrics.Registry, logger *slog.Logger, now func() time.Time) *Health {
	return &Health{
		pinger: pinger, resolver: resolver, sink: sink, logger: logger, now: now,
		dnsCanaries: cfg.DNSCanaries, icmpCanaries: cfg.ICMPCanaries, icmpState: -1,
		available: reg.NewGauge("goops_probe_icmp_available",
			"1 while the ICMP self-test (echo to loopback) succeeds."),
	}
}

// Run tests ICMP at once, then runs rounds until ctx is cancelled.
func (h *Health) Run(ctx context.Context) {
	h.SelfTest(ctx)
	rounds := time.NewTicker(roundEvery)
	defer rounds.Stop()
	tests := time.NewTicker(selfTestEvery)
	defer tests.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tests.C:
			h.SelfTest(ctx)
		case <-rounds.C:
			h.sink.Round(h.now(), h.Round(ctx))
		}
	}
}

// SelfTest pings 127.0.0.1 (and ::1 when the host has IPv6 loopback). It
// does not gate results; it drives goops_probe_icmp_available, a log line
// on each change and the probe status. Loopback is pinged on purpose, so
// the outbound policy does not apply here.
func (h *Health) SelfTest(ctx context.Context) bool {
	ok := h.ping(ctx, netip.MustParseAddr("127.0.0.1"))
	if ok && hasIPv6Loopback() && !h.ping(ctx, netip.IPv6Loopback()) {
		h.logger.WarnContext(ctx, "probe: ICMP self-test to ::1 failed; IPv6 targets may report icmp_unavailable")
	}
	h.mu.Lock()
	prev := h.icmpState
	h.icmpState, h.testedAt = 0, h.now()
	if ok {
		h.icmpState = 1
	}
	h.mu.Unlock()
	if ok {
		h.available.Set(1)
	} else {
		h.available.Set(0)
	}
	if prev != h.state() {
		if ok {
			h.logger.InfoContext(ctx, "probe: ICMP available")
		} else {
			h.logger.WarnContext(ctx, "probe: ICMP unavailable; icmp checks report error/icmp_unavailable, never down")
		}
	}
	return ok
}

func (h *Health) state() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.icmpState
}

// ICMPAvailable reports the last self-test: known is false before the first.
func (h *Health) ICMPAvailable() (available, known bool, at time.Time) {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.icmpState == 1, h.icmpState >= 0, h.testedAt
}

// Round measures the canaries. A kind without canaries is reported as nil,
// so the breakers fall back to the evidence from results.
func (h *Health) Round(ctx context.Context) engine.CanaryRound {
	var r engine.CanaryRound
	if len(h.dnsCanaries) > 0 {
		all := true
		for _, name := range h.dnsCanaries {
			if !h.resolverFailed(ctx, name) {
				all = false
				break
			}
		}
		r.DNSAllFailed = &all
	}
	if len(h.icmpCanaries) > 0 {
		all := true
		for _, addr := range h.icmpCanaries {
			if h.ping(ctx, addr) {
				all = false
				break
			}
		}
		r.ICMPAllFailed = &all
	}
	return r
}

// resolverFailed reports a temporary resolver failure. NXDOMAIN is an
// answer, so the resolver works.
func (h *Health) resolverFailed(ctx context.Context, name string) bool {
	ctx, cancel := context.WithTimeout(ctx, canaryTimeout)
	defer cancel()
	_, err := h.resolver.LookupNetIP(ctx, "ip", name)
	var dnsErr *net.DNSError
	notFound := errors.As(err, &dnsErr) && dnsErr.IsNotFound
	return err != nil && !notFound
}

func (h *Health) ping(ctx context.Context, addr netip.Addr) bool {
	ctx, cancel := context.WithTimeout(ctx, canaryTimeout)
	defer cancel()
	st, err := h.pinger.Ping(ctx, addr, 1)
	return err == nil && st.Received > 0
}

// hasIPv6Loopback reports whether an interface carries ::1.
func hasIPv6Loopback() bool {
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return false
	}
	for _, a := range addrs {
		if n, ok := a.(*net.IPNet); ok && n.IP.Equal(net.IPv6loopback) {
			return true
		}
	}
	return false
}
