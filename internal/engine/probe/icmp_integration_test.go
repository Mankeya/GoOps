//go:build integration

package probe

import (
	"context"
	"io"
	"log/slog"
	"net/netip"
	"testing"
	"time"

	"github.com/Mankeya/goops/internal/checks"
	"github.com/Mankeya/goops/internal/platform/metrics"
)

// TestProBing_RealLoopback sends real echoes to 127.0.0.1 through pro-bing
// (ADR 0016). It skips, with the reason, where the self-test reports ICMP
// unavailable (for example a sandbox without ICMP sockets).
func TestProBing_RealLoopback(t *testing.T) {
	pinger := NewProBing()
	h := NewHealth(HealthConfig{}, pinger, nil, nil, metrics.New("test"), slog.New(slog.NewTextHandler(io.Discard, nil)), time.Now)
	if !h.SelfTest(context.Background()) {
		_, err := pinger.Ping(context.Background(), netip.MustParseAddr("127.0.0.1"), 1)
		t.Skipf("ICMP self-test reports icmp_unavailable here (%v); real ping not verified", err)
	}
	p := &Prober{Policy: Policy{AllowLoopback: true}, Pinger: pinger, Now: time.Now}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	r := p.icmp(ctx, netip.MustParseAddr("127.0.0.1"), 3)
	if r.Outcome != checks.OutcomeOK || r.LossPct == nil || *r.LossPct != 0 || r.LatencyMs == nil {
		t.Fatalf("ping 127.0.0.1 = %s/%s loss %v; want ok with 0 %% loss", r.Outcome, r.Reason, r.LossPct)
	}
	// Loopback RTTs are at the timer resolution on Windows: assert presence, not values.
	t.Logf("127.0.0.1: avg %.3f ms, loss %.0f %%", *r.LatencyMs, *r.LossPct)
}
