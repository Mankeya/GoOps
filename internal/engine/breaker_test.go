package engine

import (
	"io"
	"log/slog"
	"net/netip"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Mankeya/goops/internal/checks"
	"github.com/Mankeya/goops/internal/platform/id"
	"github.com/Mankeya/goops/internal/platform/metrics"
)

func newTestBreakers() (*Breakers, *metrics.Registry) {
	reg := metrics.New("test")
	return NewBreakers(reg, slog.New(slog.NewTextHandler(io.Discard, nil)), t0), reg
}

func yes() *bool { v := true; return &v }
func no() *bool  { v := false; return &v }

// rounds runs one Round every 30 s starting at start.
func rounds(b *Breakers, start time.Time, rs ...CanaryRound) time.Time {
	now := start
	for _, r := range rs {
		b.Round(now, r)
		now = now.Add(30 * time.Second)
	}
	return now
}

func TestBreaker_CanaryOpenHoldExpireRecover(t *testing.T) {
	t.Parallel()
	b, reg := newTestBreakers()
	fail, ok := CanaryRound{DNSAllFailed: yes()}, CanaryRound{DNSAllFailed: no()}

	// One failing round is not enough (a single rebooting canary).
	next := rounds(b, t0, fail, ok)
	if s := b.Status()[DependencyDNS].State; s != BreakerClosed {
		t.Fatalf("after a single failing round: %s, want closed", s)
	}
	// Two consecutive failing rounds open it.
	next = rounds(b, next, fail, fail)
	openedAt := next.Add(-30 * time.Second)
	if s := b.Status()[DependencyDNS]; s.State != BreakerOpen || !s.Since.Equal(openedAt) {
		t.Fatalf("after two failing rounds: %+v, want open since %s", s, openedAt)
	}
	if v, _ := reg.Value("goops_probe_breaker_state", map[string]string{"dependency": "dns"}); v != 1 {
		t.Fatalf("breaker gauge = %v, want 1", v)
	}
	// Still failing for 5 minutes: expires once, with the opening time.
	for now := next; now.Sub(openedAt) < breakerHold; now = now.Add(30 * time.Second) {
		b.Round(now, fail)
		if len(b.Expired(now)) != 0 {
			t.Fatalf("expired before the hold at %s", now)
		}
	}
	b.Round(openedAt.Add(breakerHold), fail)
	exp := b.Expired(t0)
	if len(exp) != 1 || !exp[0].OpenedAt.Equal(openedAt) || b.Status()[DependencyDNS].State != BreakerExpired {
		t.Fatalf("expiries = %+v, state %s; want one at the opening", exp, b.Status()[DependencyDNS].State)
	}
	if len(b.Expired(t0)) != 0 {
		t.Fatal("expiry reported twice")
	}
	// Recovery needs two healthy rounds.
	end := openedAt.Add(breakerHold + time.Minute)
	rounds(b, end, ok)
	if b.Status()[DependencyDNS].State != BreakerExpired {
		t.Fatal("closed after one healthy round")
	}
	rounds(b, end.Add(30*time.Second), ok)
	if b.Status()[DependencyDNS].State != BreakerClosed {
		t.Fatal("not closed after two healthy rounds")
	}
}

func TestBreaker_FlappingCanaryDoesNotOpen(t *testing.T) {
	t.Parallel()
	b, _ := newTestBreakers()
	fail, ok := CanaryRound{ICMPAllFailed: yes()}, CanaryRound{ICMPAllFailed: no()}
	rounds(b, t0, fail, ok, fail, ok, fail, ok)
	if s := b.Status()[DependencyICMP].State; s != BreakerClosed {
		t.Fatalf("alternating canary opened the breaker: %s", s)
	}
}

func tcpCheck(dev uuid.UUID) CheckConfig {
	return CheckConfig{ID: id.New(), DeviceID: dev, Type: checks.TypeTCP, Host: "10.0.0.1"}
}
func icmpCheck(dev uuid.UUID) CheckConfig {
	return CheckConfig{ID: id.New(), DeviceID: dev, Type: checks.TypeICMP, Host: "10.0.0.1"}
}

func TestBreaker_ICMPEvidenceAndHold(t *testing.T) {
	t.Parallel()
	b, _ := newTestBreakers()
	var icmps []CheckConfig
	// 5 devices where ICMP fails while TCP is up (egress firewall drops ICMP).
	for range 5 {
		dev := id.New()
		ic, tc := icmpCheck(dev), tcpCheck(dev)
		icmps = append(icmps, ic)
		b.Adjust(tc, Result{CheckID: tc.ID, At: t0, Outcome: checks.OutcomeOK})
		b.Adjust(ic, Result{CheckID: ic.ID, At: t0, Outcome: checks.OutcomeFail, Reason: checks.ReasonNoReply})
	}
	b.Round(t0.Add(time.Second), CanaryRound{})
	if s := b.Status()[DependencyICMP].State; s != BreakerOpen {
		t.Fatalf("ICMP-vs-TCP evidence: %s, want open", s)
	}
	// While open, ICMP failures are held as probe_degraded; ok passes; tcp is untouched.
	r, hold := b.Adjust(icmps[0], Result{At: t0, Outcome: checks.OutcomeTimeout})
	if !hold || r.Outcome != checks.OutcomeError || r.Reason != checks.ReasonProbeDegraded {
		t.Fatalf("icmp timeout while open = %+v, hold %v", r, hold)
	}
	if r, hold := b.Adjust(icmps[0], Result{At: t0, Outcome: checks.OutcomeOK}); hold || r.Outcome != checks.OutcomeOK {
		t.Fatal("an ok was changed while the breaker was open")
	}
	tc := tcpCheck(id.New())
	if _, hold := b.Adjust(tc, Result{At: t0, Outcome: checks.OutcomeFail}); hold {
		t.Fatal("a tcp failure was held by the icmp breaker")
	}
	exp := func() Expiry {
		b.Round(t0.Add(breakerHold+time.Second), CanaryRound{})
		e := b.Expired(t0)
		if len(e) != 1 {
			t.Fatalf("expiries = %d, want 1", len(e))
		}
		return e[0]
	}()
	if !exp.Affects(icmps[0], checks.Machine{}) || exp.Affects(tc, checks.Machine{}) {
		t.Fatal("icmp expiry must affect icmp checks only")
	}
}

func TestBreaker_BranchOutageDoesNotOpen(t *testing.T) {
	t.Parallel()
	b, _ := newTestBreakers()
	// A whole branch is down: ICMP and TCP both fail. Canaries answer.
	for range 10 {
		dev := id.New()
		b.Adjust(tcpCheck(dev), Result{At: t0, Outcome: checks.OutcomeFail})
		b.Adjust(icmpCheck(dev), Result{At: t0, Outcome: checks.OutcomeFail})
	}
	rounds(b, t0, CanaryRound{ICMPAllFailed: no(), DNSAllFailed: no()}, CanaryRound{ICMPAllFailed: no(), DNSAllFailed: no()})
	for dep, s := range b.Status() {
		if s.State != BreakerClosed {
			t.Fatalf("%s breaker %s during a real outage; want closed", dep, s.State)
		}
	}
}

func TestBreaker_DNSEvidenceWithoutCanaries(t *testing.T) {
	t.Parallel()
	b, reg := newTestBreakers()
	host := func(i int) CheckConfig {
		c := tcpCheck(id.New())
		c.Host = "h" + string(rune('a'+i)) + ".example.com"
		return c
	}
	for i := range 4 {
		b.Adjust(host(i), Result{At: t0, Outcome: checks.OutcomeError, Reason: checks.ReasonDNSUnavailable, Resolution: ResolveFailed})
	}
	b.Round(t0.Add(time.Second), CanaryRound{})
	if b.Status()[DependencyDNS].State != BreakerClosed {
		t.Fatal("opened with 4 failing hosts")
	}
	stale := host(4)
	b.Adjust(stale, Result{At: t0, Outcome: checks.OutcomeOK, Resolution: ResolvedStale, Address: netip.MustParseAddr("10.0.0.9")})
	b.Round(t0.Add(2*time.Second), CanaryRound{})
	if b.Status()[DependencyDNS].State != BreakerOpen {
		t.Fatal("did not open with 5 hosts failing and no success")
	}
	if v, _ := reg.Value("goops_dns_stale_results_total", nil); v != 1 {
		t.Fatalf("stale results = %v, want 1", v)
	}
	// Hostname checks without cache are held; a fresh resolution elsewhere is evidence of recovery.
	if r, hold := b.Adjust(host(5), Result{At: t0, Outcome: checks.OutcomeError, Reason: checks.ReasonDNSUnavailable, Resolution: ResolveFailed}); !hold || r.Reason != checks.ReasonProbeDegraded {
		t.Fatalf("resolver failure while open = %+v, hold %v", r, hold)
	}
	// Expiry affects hostname checks without a usable cache, never IP literals.
	b.Round(t0.Add(breakerHold+3*time.Second), CanaryRound{})
	e := b.Expired(t0)
	if len(e) != 1 {
		t.Fatalf("expiries = %d", len(e))
	}
	now := t0.Add(breakerHold + 3*time.Second)
	cached := checks.Machine{ResolvedIP: netip.MustParseAddr("10.0.0.9"), ResolvedAt: now.Add(-time.Hour)}
	old := checks.Machine{ResolvedIP: netip.MustParseAddr("10.0.0.9"), ResolvedAt: now.Add(-25 * time.Hour)}
	if e[0].Affects(host(6), cached) || !e[0].Affects(host(6), old) || !e[0].Affects(host(6), checks.Machine{}) ||
		e[0].Affects(tcpCheck(id.New()), checks.Machine{}) {
		t.Fatal("dns expiry selection is wrong")
	}
}

func TestBreaker_ProbeErrorsAreNotEvidence(t *testing.T) {
	t.Parallel()
	b, _ := newTestBreakers()
	// No ICMP socket privilege: every icmp check is error/icmp_unavailable while
	// tcp is up. That is the self-test's job, not a network-path signal.
	for range 10 {
		dev := id.New()
		b.Adjust(tcpCheck(dev), Result{At: t0, Outcome: checks.OutcomeOK})
		b.Adjust(icmpCheck(dev), Result{At: t0, Outcome: checks.OutcomeError, Reason: checks.ReasonICMPUnavailable})
	}
	// Resolver answers NXDOMAIN for some names while others fail temporarily.
	for i := range 6 {
		c := tcpCheck(id.New())
		c.Host = "h" + string(rune('a'+i)) + ".example.com"
		b.Adjust(c, Result{At: t0, Outcome: checks.OutcomeError, Reason: checks.ReasonDNSUnavailable, Resolution: ResolveFailed})
	}
	b.Adjust(tcpCheck(id.New()), Result{At: t0.Add(time.Second), Outcome: checks.OutcomeFail, Reason: checks.ReasonDNS, Resolution: ResolveNotFound})
	b.Round(t0.Add(2*time.Second), CanaryRound{})
	for dep, s := range b.Status() {
		if s.State != BreakerClosed {
			t.Fatalf("%s breaker %s; want closed (errors are not evidence, NXDOMAIN proves the resolver works)", dep, s.State)
		}
	}
}
