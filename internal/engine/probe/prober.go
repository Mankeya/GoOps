package probe

import (
	"context"
	"crypto/x509"
	"errors"
	"net"
	"net/netip"
	"time"

	"github.com/Mankeya/goops/internal/checks"
	"github.com/Mankeya/goops/internal/engine"
)

// staleValidity is how long a cached resolution may be used while the
// resolver fails (ADR 0019, serve-stale).
const staleValidity = 24 * time.Hour

// Resolver looks up the addresses of a host. *net.Resolver satisfies it.
type Resolver interface {
	LookupNetIP(ctx context.Context, network, host string) ([]netip.Addr, error)
}

// Prober runs TCP, ICMP and HTTP checks for the Monitor Engine. It resolves the
// device host itself, applies the outbound policy to the resolved address
// and hands only that IP literal to the probe, so DNS cannot change the
// target between check and use (ADR 0016/0017).
type Prober struct {
	Policy   Policy
	Resolver Resolver
	Pinger   Pinger
	// Dial connects to a TCP address; nil means a net.Dialer that re-checks
	// the address with Policy before connecting.
	Dial func(ctx context.Context, addr netip.AddrPort) (net.Conn, error)
	// RootCAs verifies HTTPS certificates; nil means the system roots.
	RootCAs *x509.CertPool
	Now     func() time.Time
}

// Probe runs one job. It never fails: every problem is an outcome.
func (p *Prober) Probe(ctx context.Context, j engine.Job) engine.Result {
	start := p.Now()
	r := p.probe(ctx, j, start)
	r.CheckID, r.At, r.Duration = j.CheckID, start, p.Now().Sub(start)
	return r
}

func (p *Prober) probe(ctx context.Context, j engine.Job, start time.Time) engine.Result {
	addr, res, failure := p.resolve(ctx, j, start)
	if failure != nil {
		failure.Resolution = res
		return *failure
	}
	var r engine.Result
	if !p.Policy.Allowed(addr) {
		r = engine.Result{Outcome: checks.OutcomeError, Reason: checks.ReasonTargetDenied}
	} else {
		switch j.Type {
		case checks.TypeTCP:
			r = p.tcp(ctx, netip.AddrPortFrom(addr, uint16(j.Port))) //nolint:gosec // port validated 1..65535
		case checks.TypeICMP:
			r = p.icmp(ctx, addr, j.Echoes)
		case checks.TypeHTTP:
			r = p.http(ctx, j, addr)
		default:
			r = engine.Result{Outcome: checks.OutcomeError, Reason: checks.ReasonProbeError}
		}
	}
	r.Address, r.Resolution = addr, res
	return r
}

// resolve returns the address to probe. A temporary resolver failure uses
// the cached address if it is younger than 24 h; NXDOMAIN is authoritative
// (fail/dns). The first address returned is used, with no fallback, so the
// result is predictable (ADR 0017).
func (p *Prober) resolve(ctx context.Context, j engine.Job, now time.Time) (netip.Addr, engine.Resolution, *engine.Result) {
	if addr, err := netip.ParseAddr(j.Host); err == nil {
		return addr, engine.ResolvedLiteral, nil
	}
	addrs, err := p.Resolver.LookupNetIP(ctx, "ip", j.Host)
	if err == nil && len(addrs) > 0 {
		return addrs[0].Unmap(), engine.ResolvedFresh, nil
	}
	var dnsErr *net.DNSError
	if errors.As(err, &dnsErr) && dnsErr.IsNotFound {
		return netip.Addr{}, engine.ResolveNotFound, &engine.Result{Outcome: checks.OutcomeFail, Reason: checks.ReasonDNS}
	}
	if j.CachedIP.IsValid() && now.Sub(j.CachedAt) < staleValidity {
		return j.CachedIP, engine.ResolvedStale, nil
	}
	return netip.Addr{}, engine.ResolveFailed, &engine.Result{Outcome: checks.OutcomeError, Reason: checks.ReasonDNSUnavailable}
}

// ms converts a duration to float milliseconds.
func ms(d time.Duration) *float64 {
	v := float64(d) / float64(time.Millisecond)
	return &v
}
