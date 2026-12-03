package probe

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"os"
	"syscall"

	"github.com/Mankeya/goops/internal/checks"
	"github.com/Mankeya/goops/internal/engine"
)

// errDenied is returned by the dialer's Control hook for a denied address.
var errDenied = errors.New("probe: address denied by the outbound policy")

// tcp connects and closes; connect time is the latency. No payload is sent
// and no banner is read (network-monitoring skill).
func (p *Prober) tcp(ctx context.Context, addr netip.AddrPort) engine.Result {
	dial := p.Dial
	if dial == nil {
		dial = p.dialPolicy
	}
	start := p.Now()
	conn, err := dial(ctx, addr)
	elapsed := p.Now().Sub(start)
	if err == nil {
		_ = conn.Close()
		return engine.Result{Outcome: checks.OutcomeOK, LatencyMs: ms(elapsed)}
	}
	outcome, reason := classifyTCP(ctx, err)
	return engine.Result{Outcome: outcome, Reason: reason}
}

// dialPolicy dials with a Control hook that re-checks the address right
// before connect (defense in depth against rebinding, ADR 0017).
func (p *Prober) dialPolicy(ctx context.Context, addr netip.AddrPort) (net.Conn, error) {
	d := net.Dialer{Control: func(_, address string, _ syscall.RawConn) error {
		ap, err := netip.ParseAddrPort(address)
		if err != nil || !p.Policy.Allowed(ap.Addr()) {
			return errDenied
		}
		return nil
	}}
	return d.DialContext(ctx, "tcp", addr.String())
}

// classifyTCP maps a dial error to an outcome: refused means the host
// answered (service closed); a deadline is a timeout (filtered or
// unreachable); local resource problems are probe errors, never down.
func classifyTCP(ctx context.Context, err error) (outcome, reason string) {
	var errno syscall.Errno
	switch {
	case errors.Is(err, errDenied):
		return checks.OutcomeError, checks.ReasonTargetDenied
	case ctx.Err() != nil || errors.Is(err, context.DeadlineExceeded) || errors.Is(err, os.ErrDeadlineExceeded):
		return checks.OutcomeTimeout, checks.ReasonTimeout
	case errors.As(err, &errno) && isRefused(errno):
		return checks.OutcomeFail, checks.ReasonRefused
	case errors.As(err, &errno) && isUnreachable(errno):
		return checks.OutcomeFail, checks.ReasonUnreachable
	case errors.As(err, &errno) && isLocalResource(errno):
		return checks.OutcomeError, checks.ReasonProbeError
	}
	var netErr net.Error
	if errors.As(err, &netErr) && netErr.Timeout() {
		return checks.OutcomeTimeout, checks.ReasonTimeout
	}
	return checks.OutcomeFail, checks.ReasonOther
}
