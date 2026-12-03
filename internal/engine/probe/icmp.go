package probe

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"runtime"
	"strings"
	"syscall"
	"time"

	probing "github.com/prometheus-community/pro-bing"

	"github.com/Mankeya/goops/internal/checks"
	"github.com/Mankeya/goops/internal/engine"
)

// echoSpacing is the delay between the echoes of one run (ADR 0016).
const echoSpacing = 200 * time.Millisecond

// PingStats are the measurements of one ICMP run.
type PingStats struct {
	Sent     int
	Received int
	// Rtts are the round-trip times of the replies, in arrival order.
	Rtts          []time.Duration
	Min, Avg, Max time.Duration
}

// Pinger sends echoes to an IP literal within ctx.
type Pinger interface {
	Ping(ctx context.Context, addr netip.Addr, echoes int) (PingStats, error)
}

// ProBing is the pro-bing Pinger (ADR 0016). The mode is fixed by the OS:
// privileged on Windows (development only), unprivileged datagram sockets
// everywhere else; no setting turns on raw sockets on Linux.
type ProBing struct {
	privileged bool
}

// NewProBing returns the pinger for the current OS.
func NewProBing() ProBing { return ProBing{privileged: runtime.GOOS == "windows"} }

// Ping sends echoes 200 ms apart and waits for replies until ctx ends. The
// address is set directly, so pro-bing never resolves a name.
func (pb ProBing) Ping(ctx context.Context, addr netip.Addr, echoes int) (PingStats, error) {
	p := probing.New("")
	p.SetIPAddr(&net.IPAddr{IP: addr.AsSlice(), Zone: addr.Zone()})
	p.SetPrivileged(pb.privileged)
	p.SetLogger(probing.NoopLogger{})
	p.Count, p.Interval = echoes, echoSpacing
	if deadline, ok := ctx.Deadline(); ok {
		p.Timeout = time.Until(deadline)
	}
	err := p.RunWithContext(ctx)
	st := p.Statistics()
	stats := PingStats{Sent: st.PacketsSent, Received: st.PacketsRecv, Rtts: st.Rtts, Min: st.MinRtt, Avg: st.AvgRtt, Max: st.MaxRtt}
	if err != nil && ctx.Err() != nil && errors.Is(err, ctx.Err()) {
		err = nil // the run ended at the check timeout: the statistics are the result
	}
	return stats, err
}

// icmp runs one ICMP check: ok when at least one echo returns, fail/no_reply
// when all are lost. A socket that cannot be opened is error/icmp_unavailable,
// so missing privileges never mark devices down (ADR 0016).
func (p *Prober) icmp(ctx context.Context, addr netip.Addr, echoes int) engine.Result {
	st, err := p.Pinger.Ping(ctx, addr, echoes)
	if err != nil {
		outcome, reason := classifyICMP(err)
		return engine.Result{Outcome: outcome, Reason: reason}
	}
	sent := max(st.Sent, echoes)
	loss := 100 * float64(sent-st.Received) / float64(sent)
	r := engine.Result{LossPct: &loss}
	if st.Received == 0 {
		r.Outcome, r.Reason = checks.OutcomeFail, checks.ReasonNoReply
		return r
	}
	r.Outcome = checks.OutcomeOK
	r.LatencyMs, r.RTTMinMs, r.RTTMaxMs = ms(st.Avg), ms(st.Min), ms(st.Max)
	r.JitterMs = jitterMs(st.Rtts)
	return r
}

func classifyICMP(err error) (outcome, reason string) {
	// Errors seen when ICMP sockets are not allowed (measured in ADR 0016),
	// matched when no errno is available.
	privilegeMessages := []string{
		"operation not permitted", "permission denied", "protocol not configured",
		"has not been configured into the system", "access is denied",
	}
	var errno syscall.Errno
	if errors.As(err, &errno) {
		switch {
		case isPrivilege(errno):
			return checks.OutcomeError, checks.ReasonICMPUnavailable
		case isUnreachable(errno):
			return checks.OutcomeFail, checks.ReasonUnreachable
		case isLocalResource(errno):
			return checks.OutcomeError, checks.ReasonProbeError
		}
	}
	msg := strings.ToLower(err.Error())
	for _, m := range privilegeMessages {
		if strings.Contains(msg, m) {
			return checks.OutcomeError, checks.ReasonICMPUnavailable
		}
	}
	return checks.OutcomeError, checks.ReasonProbeError
}

// jitterMs is the mean absolute difference between consecutive RTTs
// (network-monitoring skill), nil with fewer than two replies.
func jitterMs(rtts []time.Duration) *float64 {
	if len(rtts) < 2 {
		return nil
	}
	var sum time.Duration
	for i := 1; i < len(rtts); i++ {
		d := rtts[i] - rtts[i-1]
		if d < 0 {
			d = -d
		}
		sum += d
	}
	return ms(sum / time.Duration(len(rtts)-1))
}
