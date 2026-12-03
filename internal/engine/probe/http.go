package probe

import (
	"context"
	"crypto/tls"
	"errors"
	"net"
	"net/http"
	"net/netip"
	"strconv"
	"time"

	"github.com/Mankeya/goops/internal/checks"
	"github.com/Mankeya/goops/internal/engine"
)

const (
	// userAgent identifies probe requests in the target's access logs.
	userAgent = "GoOps-Probe"
	// maxHeaderBytes caps the response headers; the body is never read.
	maxHeaderBytes = 64 << 10
)

// http sends one GET to the device host over a connection to the
// policy-checked address only (ADR 0020). No proxy, cookies, compression,
// keep-alive or redirects; latency is the time to the response headers,
// connect and TLS included.
func (p *Prober) http(ctx context.Context, j engine.Job, addr netip.Addr) engine.Result {
	dial := p.Dial
	if dial == nil {
		dial = p.dialPolicy
	}
	target := netip.AddrPortFrom(addr, uint16(j.Port)) //nolint:gosec // port validated 1..65535
	transport := &http.Transport{
		Proxy: nil, // environment proxies would send the request elsewhere
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return dial(ctx, target)
		},
		TLSClientConfig: &tls.Config{
			ServerName: j.Host, MinVersion: tls.VersionTLS12, RootCAs: p.RootCAs,
			InsecureSkipVerify: !j.HTTP.TLSVerify, //nolint:gosec // per-check admin opt-out, audited (ADR 0020)
		},
		DisableKeepAlives:      true,
		DisableCompression:     true,
		MaxResponseHeaderBytes: maxHeaderBytes,
	}
	defer transport.CloseIdleConnections()
	client := &http.Client{
		Transport:     transport,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, requestURL(j), http.NoBody)
	if err != nil {
		return engine.Result{Outcome: checks.OutcomeError, Reason: checks.ReasonProbeError}
	}
	req.Header.Set("User-Agent", userAgent)

	start := p.Now()
	resp, err := client.Do(req)
	elapsed := p.Now().Sub(start)
	if err != nil {
		return classifyHTTP(ctx, err)
	}
	_ = resp.Body.Close()
	status := resp.StatusCode
	r := engine.Result{Outcome: checks.OutcomeOK, LatencyMs: ms(elapsed), HTTPStatus: &status}
	if status < j.HTTP.StatusMin || status > j.HTTP.StatusMax {
		r.Outcome, r.Reason = checks.OutcomeFail, checks.ReasonHTTPStatus
	}
	if resp.TLS != nil && len(resp.TLS.PeerCertificates) > 0 {
		r.TLSCertExpiresAt = utcPtr(resp.TLS.PeerCertificates[0].NotAfter)
	}
	return r
}

// requestURL is scheme://host[:port]path. The port is left out when it is the
// scheme's default, so the Host header matches what browsers send.
func requestURL(j engine.Job) string {
	host := j.Host
	if addr, err := netip.ParseAddr(host); err == nil && addr.Is6() {
		host = "[" + host + "]"
	}
	if (j.HTTP.Scheme == checks.SchemeHTTP && j.Port != 80) || (j.HTTP.Scheme == checks.SchemeHTTPS && j.Port != 443) {
		host = net.JoinHostPort(j.Host, strconv.Itoa(j.Port))
	}
	return j.HTTP.Scheme + "://" + host + j.HTTP.Path
}

// classifyHTTP maps a request error. A failed handshake or certificate is
// fail/tls (the service is unusable for its clients); the certificate expiry
// is kept when the server sent one. Everything else maps as for TCP.
func classifyHTTP(ctx context.Context, err error) engine.Result {
	var (
		verify *tls.CertificateVerificationError
		header tls.RecordHeaderError
		alert  tls.AlertError
	)
	switch {
	case errors.Is(err, errDenied):
		return engine.Result{Outcome: checks.OutcomeError, Reason: checks.ReasonTargetDenied}
	case errors.As(err, &verify):
		r := engine.Result{Outcome: checks.OutcomeFail, Reason: checks.ReasonTLS}
		if len(verify.UnverifiedCertificates) > 0 {
			r.TLSCertExpiresAt = utcPtr(verify.UnverifiedCertificates[0].NotAfter)
		}
		return r
	case errors.As(err, &header), errors.As(err, &alert), errors.Is(err, http.ErrSchemeMismatch):
		return engine.Result{Outcome: checks.OutcomeFail, Reason: checks.ReasonTLS}
	}
	outcome, reason := classifyTCP(ctx, err)
	return engine.Result{Outcome: outcome, Reason: reason}
}

func utcPtr(t time.Time) *time.Time {
	t = t.UTC()
	return &t
}
