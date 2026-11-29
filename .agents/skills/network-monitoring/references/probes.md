# Probe notes

## ICMP privilege matrix (verify on your targets in CI or a manual checklist)
| Environment | Mechanism |
|---|---|
| Linux, root or `CAP_NET_RAW` | raw ICMP socket |
| Linux, unprivileged | ICMP datagram socket if the process group is inside `net.ipv4.ping_group_range` (distro defaults vary) |
| Container | hardened setups drop `NET_RAW`; either `cap_add: [NET_RAW]` (root in container) or set the namespaced sysctl `net.ipv4.ping_group_range` for a non-root user |
| Windows | typically needs elevated/privileged mode with raw sockets; libraries expose a "privileged" switch. Test as the real service account |
Candidate libraries (decision for the profile): `golang.org/x/net/icmp` (low-level), `github.com/prometheus-community/pro-bing` (higher-level). Self-test at startup; report capability in the probe's status.

## TCP sketch
```go
func probeTCP(ctx context.Context, addr string, timeout time.Duration) Result {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	start := time.Now()
	var d net.Dialer
	conn, err := d.DialContext(ctx, "tcp", addr)
	elapsed := time.Since(start)
	if err != nil {
		return classify(err, elapsed)
	}
	_ = conn.Close()
	return Result{Outcome: OutcomeOK, Latency: elapsed}
}

func classify(err error, elapsed time.Duration) Result {
	var dnsErr *net.DNSError
	var nerr net.Error
	switch {
	case errors.As(err, &dnsErr):
		return Result{Outcome: OutcomeFail, Reason: "dns", Latency: elapsed}
	case errors.Is(err, syscall.ECONNREFUSED):
		return Result{Outcome: OutcomeFail, Reason: "refused", Latency: elapsed}
	case errors.Is(err, context.DeadlineExceeded) || (errors.As(err, &nerr) && nerr.Timeout()):
		return Result{Outcome: OutcomeTimeout, Reason: "timeout", Latency: elapsed}
	default:
		return Result{Outcome: OutcomeError, Reason: "other", Latency: elapsed}
	}
}
```
Check the "refused" mapping on Windows in a test; error mapping differs by OS. Keep `classify` in one place with tests.

## HTTP phases (httptrace)
Create `httptrace.ClientTrace` with `DNSStart/DNSDone`, `ConnectStart/ConnectDone`, `TLSHandshakeStart/Done`, `GotFirstResponseByte`; record durations per phase. Reuse one `http.Transport` per probe worker pool (connection reuse can hide DNS/connect time: disable keep-alives for latency checks, or record `GotConnInfo.Reused`).

## Self-test checklist (probe startup)
ICMP capability, DNS resolution works, clock sane, outbound policy loaded, result sink reachable. Failures are reported as probe status, not as target status.
