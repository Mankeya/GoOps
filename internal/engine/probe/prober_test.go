package probe

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/netip"
	"sync"
	"testing"
	"time"

	"github.com/Mankeya/goops/internal/checks"
	"github.com/Mankeya/goops/internal/engine"
	"github.com/Mankeya/goops/internal/platform/id"
	"github.com/Mankeya/goops/internal/platform/metrics"
)

var now0 = time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)

// fakeResolver answers from a queue of responses per host.
type fakeResolver struct {
	mu      sync.Mutex
	answers map[string][]any // netip.Addr or error
}

func (f *fakeResolver) LookupNetIP(_ context.Context, _, host string) ([]netip.Addr, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	q := f.answers[host]
	if len(q) == 0 {
		return nil, &net.DNSError{Err: "no answer configured", Name: host, IsTemporary: true}
	}
	a := q[0]
	if len(q) > 1 {
		f.answers[host] = q[1:]
	}
	if err, ok := a.(error); ok {
		return nil, err
	}
	return []netip.Addr{a.(netip.Addr)}, nil
}

// fakePinger returns fixed statistics or an error.
type fakePinger struct {
	stats PingStats
	err   error
	calls []netip.Addr
}

func (f *fakePinger) Ping(_ context.Context, addr netip.Addr, _ int) (PingStats, error) {
	f.calls = append(f.calls, addr)
	return f.stats, f.err
}

var (
	nxdomain = &net.DNSError{Err: "no such host", Name: "x", IsNotFound: true}
	servfail = &net.DNSError{Err: "server misbehaving", Name: "x", IsTemporary: true}
)

func newProber(res *fakeResolver, pinger Pinger) *Prober {
	if res == nil {
		res = &fakeResolver{}
	}
	return &Prober{Policy: Policy{AllowLoopback: true}, Resolver: res, Pinger: pinger, Now: func() time.Time { return now0 }}
}

func icmpJob(host string) engine.Job {
	return engine.Job{CheckID: id.New(), Type: checks.TypeICMP, Host: host, Echoes: 3, Timeout: time.Second}
}

func TestProbe_Resolution(t *testing.T) {
	t.Parallel()
	cached := netip.MustParseAddr("10.0.0.7")
	fresh := netip.MustParseAddr("10.0.0.8")
	tests := []struct {
		name        string
		answer      any
		cachedAt    time.Time
		wantOutcome string
		wantReason  string
		wantRes     engine.Resolution
		wantAddr    netip.Addr
	}{
		{"fresh answer", fresh, time.Time{}, checks.OutcomeOK, "", engine.ResolvedFresh, fresh},
		{"nxdomain is fail/dns and drops the cache", nxdomain, now0.Add(-time.Hour), checks.OutcomeFail, checks.ReasonDNS, engine.ResolveNotFound, netip.Addr{}},
		{"resolver down: cache under 24 h is used", servfail, now0.Add(-23 * time.Hour), checks.OutcomeOK, "", engine.ResolvedStale, cached},
		{"resolver down: cache over 24 h is refused", servfail, now0.Add(-25 * time.Hour), checks.OutcomeError, checks.ReasonDNSUnavailable, engine.ResolveFailed, netip.Addr{}},
		{"resolver down: no cache", servfail, time.Time{}, checks.OutcomeError, checks.ReasonDNSUnavailable, engine.ResolveFailed, netip.Addr{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			res := &fakeResolver{answers: map[string][]any{"db.example.com": {tt.answer}}}
			pinger := &fakePinger{stats: PingStats{Sent: 3, Received: 3, Rtts: []time.Duration{time.Millisecond}}}
			j := icmpJob("db.example.com")
			if !tt.cachedAt.IsZero() {
				j.CachedIP, j.CachedAt = cached, tt.cachedAt
			}
			r := newProber(res, pinger).Probe(context.Background(), j)
			if r.Outcome != tt.wantOutcome || r.Reason != tt.wantReason || r.Resolution != tt.wantRes || r.Address != tt.wantAddr {
				t.Fatalf("result = %s/%s res %d addr %s; want %s/%s res %d addr %s",
					r.Outcome, r.Reason, r.Resolution, r.Address, tt.wantOutcome, tt.wantReason, tt.wantRes, tt.wantAddr)
			}
			if r.CheckID != j.CheckID || !r.At.Equal(now0) {
				t.Fatalf("result id/time = %s %s", r.CheckID, r.At)
			}
			if tt.wantAddr.IsValid() && (len(pinger.calls) != 1 || pinger.calls[0] != tt.wantAddr) {
				t.Fatalf("pinged %v, want only the IP literal %s", pinger.calls, tt.wantAddr)
			}
		})
	}
}

func TestProbe_PolicyAppliesToEveryResolution(t *testing.T) {
	t.Parallel()
	// DNS rebinding: an allowed address first, then the metadata address.
	res := &fakeResolver{answers: map[string][]any{"evil.example.com": {
		netip.MustParseAddr("10.0.0.5"), netip.MustParseAddr("169.254.169.254"),
	}}}
	pinger := &fakePinger{stats: PingStats{Sent: 3, Received: 3}}
	p := newProber(res, pinger)
	p.Policy = Policy{}
	if r := p.Probe(context.Background(), icmpJob("evil.example.com")); r.Outcome != checks.OutcomeOK {
		t.Fatalf("first run = %s/%s, want ok", r.Outcome, r.Reason)
	}
	r := p.Probe(context.Background(), icmpJob("evil.example.com"))
	if r.Outcome != checks.OutcomeError || r.Reason != checks.ReasonTargetDenied || len(pinger.calls) != 1 {
		t.Fatalf("rebound run = %s/%s after %d pings; want error/target_denied without probing", r.Outcome, r.Reason, len(pinger.calls))
	}
	// A cached address is re-checked too, and loopback outside development is denied.
	j := icmpJob("gone.example.com")
	j.CachedIP, j.CachedAt = netip.MustParseAddr("127.0.0.1"), now0.Add(-time.Minute)
	if r := p.Probe(context.Background(), j); r.Reason != checks.ReasonTargetDenied {
		t.Fatalf("stale loopback = %s/%s, want target_denied", r.Outcome, r.Reason)
	}
	if r := p.Probe(context.Background(), icmpJob("::ffff:169.254.169.254")); r.Reason != checks.ReasonTargetDenied {
		t.Fatalf("mapped metadata literal = %s, want target_denied", r.Reason)
	}
}

func TestProbe_ICMPMapping(t *testing.T) {
	t.Parallel()
	rtts := []time.Duration{10 * time.Millisecond, 14 * time.Millisecond, 12 * time.Millisecond}
	tests := []struct {
		name        string
		stats       PingStats
		err         error
		wantOutcome string
		wantReason  string
		wantLoss    float64
	}{
		{"all replies", PingStats{Sent: 3, Received: 3, Rtts: rtts, Min: 10 * time.Millisecond, Avg: 12 * time.Millisecond, Max: 14 * time.Millisecond}, nil, checks.OutcomeOK, "", 0},
		{"one reply is ok", PingStats{Sent: 3, Received: 1, Rtts: rtts[:1], Avg: 10 * time.Millisecond}, nil, checks.OutcomeOK, "", 200.0 / 3},
		{"all lost", PingStats{Sent: 3}, nil, checks.OutcomeFail, checks.ReasonNoReply, 100},
		{"nothing sent before the timeout", PingStats{}, nil, checks.OutcomeFail, checks.ReasonNoReply, 100},
		{"linux: no privilege for raw", PingStats{}, errors.New("listen ip4:icmp 0.0.0.0: socket: operation not permitted"), checks.OutcomeError, checks.ReasonICMPUnavailable, -1},
		{"linux: ping_group_range closed", PingStats{}, errors.New("socket: permission denied"), checks.OutcomeError, checks.ReasonICMPUnavailable, -1},
		{"windows: unprivileged", PingStats{}, errors.New("socket: The requested protocol has not been configured into the system, or no implementation for it exists."), checks.OutcomeError, checks.ReasonICMPUnavailable, -1},
		{"errno privilege", PingStats{}, &net.OpError{Op: "listen", Err: privilegeErrno()}, checks.OutcomeError, checks.ReasonICMPUnavailable, -1},
		{"network unreachable", PingStats{}, &net.OpError{Op: "write", Err: unreachableErrno()}, checks.OutcomeFail, checks.ReasonUnreachable, -1},
		{"other socket error", PingStats{}, errors.New("boom"), checks.OutcomeError, checks.ReasonProbeError, -1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			r := newProber(nil, &fakePinger{stats: tt.stats, err: tt.err}).Probe(context.Background(), icmpJob("10.0.0.1"))
			if r.Outcome != tt.wantOutcome || r.Reason != tt.wantReason {
				t.Fatalf("result = %s/%s, want %s/%s", r.Outcome, r.Reason, tt.wantOutcome, tt.wantReason)
			}
			if tt.wantLoss >= 0 && (r.LossPct == nil || fmt.Sprintf("%.3f", *r.LossPct) != fmt.Sprintf("%.3f", tt.wantLoss)) {
				t.Fatalf("loss = %v, want %v", r.LossPct, tt.wantLoss)
			}
		})
	}
	r := newProber(nil, &fakePinger{stats: PingStats{Sent: 3, Received: 3, Rtts: rtts, Min: 10 * time.Millisecond, Avg: 12 * time.Millisecond, Max: 14 * time.Millisecond}}).
		Probe(context.Background(), icmpJob("10.0.0.1"))
	if *r.LatencyMs != 12 || *r.RTTMinMs != 10 || *r.RTTMaxMs != 14 || *r.JitterMs != 3 {
		t.Fatalf("stats = avg %v min %v max %v jitter %v; want 12/10/14/3", *r.LatencyMs, *r.RTTMinMs, *r.RTTMaxMs, *r.JitterMs)
	}
	if j := jitterMs(rtts[:1]); j != nil {
		t.Fatalf("jitter of one reply = %v, want nil", *j)
	}
}

func tcpJob(port int) engine.Job {
	return engine.Job{CheckID: id.New(), Type: checks.TypeTCP, Host: "127.0.0.1", Port: port, Timeout: 5 * time.Second}
}

func TestProbe_TCPRealListener(t *testing.T) {
	t.Parallel()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = ln.Close() }()
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			_ = c.Close()
		}
	}()
	port := ln.Addr().(*net.TCPAddr).Port
	p := newProber(nil, nil)
	p.Now = time.Now
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	r := p.Probe(ctx, tcpJob(port))
	if r.Outcome != checks.OutcomeOK || r.LatencyMs == nil {
		t.Fatalf("open port = %s/%s, want ok with latency", r.Outcome, r.Reason)
	}

	// A port with nothing listening answers with RST: fail/refused (host reachable).
	closed, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	closedPort := closed.Addr().(*net.TCPAddr).Port
	_ = closed.Close()
	if r := p.Probe(ctx, tcpJob(closedPort)); r.Outcome != checks.OutcomeFail || r.Reason != checks.ReasonRefused {
		t.Fatalf("closed port = %s/%s, want fail/refused", r.Outcome, r.Reason)
	}
}

func TestProbe_TCPTimeoutAndControlHook(t *testing.T) {
	t.Parallel()
	p := newProber(nil, nil)
	p.Dial = func(ctx context.Context, _ netip.AddrPort) (net.Conn, error) {
		<-ctx.Done()
		return nil, &net.OpError{Op: "dial", Err: ctx.Err()}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	if r := p.Probe(ctx, tcpJob(443)); r.Outcome != checks.OutcomeTimeout || r.Reason != checks.ReasonTimeout {
		t.Fatalf("filtered port = %s/%s, want timeout", r.Outcome, r.Reason)
	}
	// The dialer re-checks the address right before connecting.
	deny := &Prober{Policy: Policy{}, Now: time.Now}
	if _, err := deny.dialPolicy(context.Background(), netip.MustParseAddrPort("127.0.0.1:9")); !errors.Is(err, errDenied) {
		t.Fatalf("dial to loopback outside development = %v, want errDenied", err)
	}
}

func TestClassifyTCP(t *testing.T) {
	t.Parallel()
	bg := context.Background()
	tests := []struct {
		err         error
		wantOutcome string
		wantReason  string
	}{
		{&net.OpError{Op: "dial", Err: refusedErrno()}, checks.OutcomeFail, checks.ReasonRefused},
		{&net.OpError{Op: "dial", Err: unreachableErrno()}, checks.OutcomeFail, checks.ReasonUnreachable},
		{&net.OpError{Op: "dial", Err: resourceErrno()}, checks.OutcomeError, checks.ReasonProbeError},
		{fmt.Errorf("wrap: %w", errDenied), checks.OutcomeError, checks.ReasonTargetDenied},
		{context.DeadlineExceeded, checks.OutcomeTimeout, checks.ReasonTimeout},
		{timeoutErr{}, checks.OutcomeTimeout, checks.ReasonTimeout},
		{errors.New("weird"), checks.OutcomeFail, checks.ReasonOther},
	}
	for _, tt := range tests {
		if o, r := classifyTCP(bg, tt.err); o != tt.wantOutcome || r != tt.wantReason {
			t.Errorf("classifyTCP(%v) = %s/%s, want %s/%s", tt.err, o, r, tt.wantOutcome, tt.wantReason)
		}
	}
}

type timeoutErr struct{}

func (timeoutErr) Error() string   { return "i/o timeout" }
func (timeoutErr) Timeout() bool   { return true }
func (timeoutErr) Temporary() bool { return true }

var _ net.Error = timeoutErr{}

// sink records rounds.
type sink struct{ rounds []engine.CanaryRound }

func (s *sink) Round(_ time.Time, r engine.CanaryRound) { s.rounds = append(s.rounds, r) }

func TestHealth_SelfTestAndRounds(t *testing.T) {
	t.Parallel()
	reg := metrics.New("test")
	pinger := &fakePinger{err: errors.New("socket: operation not permitted")}
	res := &fakeResolver{answers: map[string][]any{"a.example": {servfail}, "b.example": {nxdomain}}}
	h := NewHealth(HealthConfig{}, pinger, res, &sink{}, reg, slog.New(slog.NewTextHandler(io.Discard, nil)), func() time.Time { return now0 })
	if _, known, _ := h.ICMPAvailable(); known {
		t.Fatal("known before the first self-test")
	}
	if h.SelfTest(context.Background()) {
		t.Fatal("self-test passed with a privilege error")
	}
	if ok, known, at := h.ICMPAvailable(); ok || !known || !at.Equal(now0) {
		t.Fatalf("ICMPAvailable = %v %v %s", ok, known, at)
	}
	if v, _ := reg.Value("goops_probe_icmp_available", nil); v != 0 {
		t.Fatalf("gauge = %v, want 0", v)
	}
	pinger.err, pinger.stats = nil, PingStats{Sent: 1, Received: 1}
	if !h.SelfTest(context.Background()) {
		t.Fatal("self-test failed with a reply")
	}
	if v, _ := reg.Value("goops_probe_icmp_available", nil); v != 1 {
		t.Fatalf("gauge = %v, want 1", v)
	}
	// No canaries: nil signals (the breakers use result evidence instead).
	if r := h.Round(context.Background()); r.DNSAllFailed != nil || r.ICMPAllFailed != nil {
		t.Fatalf("round without canaries = %+v", r)
	}
	// One canary answering NXDOMAIN means the resolver works.
	h.dnsCanaries = []string{"a.example", "b.example"}
	h.icmpCanaries = []netip.Addr{netip.MustParseAddr("10.0.0.1")}
	r := h.Round(context.Background())
	if r.DNSAllFailed == nil || *r.DNSAllFailed || r.ICMPAllFailed == nil || *r.ICMPAllFailed {
		t.Fatalf("round = dns %v icmp %v; want both healthy", r.DNSAllFailed, r.ICMPAllFailed)
	}
	h.dnsCanaries = []string{"a.example"}
	pinger.stats = PingStats{Sent: 1}
	r = h.Round(context.Background())
	if !*r.DNSAllFailed || !*r.ICMPAllFailed {
		t.Fatalf("round = dns %v icmp %v; want both failing", *r.DNSAllFailed, *r.ICMPAllFailed)
	}
}
