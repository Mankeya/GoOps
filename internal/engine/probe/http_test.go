package probe

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Mankeya/goops/internal/checks"
	"github.com/Mankeya/goops/internal/engine"
	"github.com/Mankeya/goops/internal/platform/id"
)

var loopback = netip.MustParseAddr("127.0.0.1")

func httpJob(host, scheme string, port int, path string) engine.Job {
	return engine.Job{
		CheckID: id.New(), Type: checks.TypeHTTP, Host: host, Port: port, Timeout: 5 * time.Second,
		HTTP: checks.HTTPSpec{Scheme: scheme, Path: path, TLSVerify: true, StatusMin: 200, StatusMax: 399},
	}
}

func serverPort(t *testing.T, s *httptest.Server) int {
	t.Helper()
	u, err := url.Parse(s.URL)
	if err != nil {
		t.Fatal(err)
	}
	port, err := strconv.Atoi(u.Port())
	if err != nil {
		t.Fatal(err)
	}
	return port
}

// realProber resolves "app.test" and "other.test" to loopback and trusts the
// test server certificate when roots is set.
func realProber(roots *x509.CertPool) *Prober {
	p := newProber(&fakeResolver{answers: map[string][]any{"app.test": {loopback}, "other.test": {loopback}}}, nil)
	p.Now, p.RootCAs = time.Now, roots
	return p
}

func TestProbe_HTTPStatusRedirectAndRequest(t *testing.T) {
	t.Parallel()
	var targetHits atomic.Int32
	var seen atomic.Value // *http.Request
	mux := http.NewServeMux()
	mux.HandleFunc("/ok", func(w http.ResponseWriter, r *http.Request) {
		seen.Store(r.Clone(context.Background()))
		w.WriteHeader(http.StatusOK)
	})
	mux.HandleFunc("/unavailable", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusServiceUnavailable) })
	mux.HandleFunc("/moved", func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, "/target", http.StatusFound) })
	mux.HandleFunc("/target", func(w http.ResponseWriter, _ *http.Request) { targetHits.Add(1) })
	srv := httptest.NewServer(mux)
	defer srv.Close()
	port := serverPort(t, srv)
	p := realProber(nil)
	ctx := context.Background()

	r := p.Probe(ctx, httpJob("app.test", checks.SchemeHTTP, port, "/ok?probe=1"))
	if r.Outcome != checks.OutcomeOK || r.HTTPStatus == nil || *r.HTTPStatus != 200 || r.LatencyMs == nil || r.Address != loopback {
		t.Fatalf("200 = %+v, want ok with status, latency and the resolved address", r)
	}
	if r.TLSCertExpiresAt != nil {
		t.Fatal("plain http must not report a certificate")
	}
	req := seen.Load().(*http.Request)
	if want := "app.test:" + strconv.Itoa(port); req.Host != want {
		t.Fatalf("Host = %q, want %q (device host, non-default port kept)", req.Host, want)
	}
	if req.Method != http.MethodGet || req.URL.RequestURI() != "/ok?probe=1" || req.UserAgent() != userAgent {
		t.Fatalf("request = %s %s UA %q", req.Method, req.URL.RequestURI(), req.UserAgent())
	}
	if ae := req.Header.Get("Accept-Encoding"); ae != "" {
		t.Fatalf("Accept-Encoding = %q, want none (compression disabled)", ae)
	}

	r = p.Probe(ctx, httpJob("app.test", checks.SchemeHTTP, port, "/unavailable"))
	if r.Outcome != checks.OutcomeFail || r.Reason != checks.ReasonHTTPStatus || *r.HTTPStatus != 503 || r.LatencyMs == nil {
		t.Fatalf("503 = %+v, want fail/http_status with status and latency", r)
	}

	r = p.Probe(ctx, httpJob("app.test", checks.SchemeHTTP, port, "/moved"))
	if r.Outcome != checks.OutcomeOK || *r.HTTPStatus != http.StatusFound || targetHits.Load() != 0 {
		t.Fatalf("302 = %+v, target hits %d; want ok with 302 and the redirect not followed", r, targetHits.Load())
	}
	strict := httpJob("app.test", checks.SchemeHTTP, port, "/moved")
	strict.HTTP.StatusMax = 299
	if r := p.Probe(ctx, strict); r.Outcome != checks.OutcomeFail || r.Reason != checks.ReasonHTTPStatus {
		t.Fatalf("302 with range 200-299 = %s/%s, want fail/http_status", r.Outcome, r.Reason)
	}
}

func TestProbe_HTTPSVerification(t *testing.T) {
	t.Parallel()
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) }))
	defer srv.Close()
	port := serverPort(t, srv)
	notAfter := srv.Certificate().NotAfter.UTC()
	roots := x509.NewCertPool()
	roots.AddCert(srv.Certificate())
	ctx := context.Background()

	// httptest's certificate is valid for example.com and 127.0.0.1, not app.test.
	tests := []struct {
		name    string
		roots   *x509.CertPool
		host    string
		verify  bool
		outcome string
		reason  string
	}{
		{"trusted, name matches IP", roots, "127.0.0.1", true, checks.OutcomeOK, ""},
		{"trusted, name mismatch", roots, "app.test", true, checks.OutcomeFail, checks.ReasonTLS},
		{"unknown authority", nil, "127.0.0.1", true, checks.OutcomeFail, checks.ReasonTLS},
		{"unknown authority, verification off", nil, "app.test", false, checks.OutcomeOK, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			j := httpJob(tt.host, checks.SchemeHTTPS, port, "/")
			j.HTTP.TLSVerify = tt.verify
			r := realProber(tt.roots).Probe(ctx, j)
			if r.Outcome != tt.outcome || r.Reason != tt.reason {
				t.Fatalf("outcome = %s/%s, want %s/%s", r.Outcome, r.Reason, tt.outcome, tt.reason)
			}
			if r.TLSCertExpiresAt == nil || !r.TLSCertExpiresAt.Equal(notAfter) {
				t.Fatalf("certificate expiry = %v, want %s (recorded even when verification fails)", r.TLSCertExpiresAt, notAfter)
			}
			if tt.outcome == checks.OutcomeOK && (r.HTTPStatus == nil || *r.HTTPStatus != http.StatusNoContent) {
				t.Fatalf("status = %v, want 204", r.HTTPStatus)
			}
		})
	}

	// https against a plain http server: the handshake fails, fail/tls.
	plain := httptest.NewServer(http.NotFoundHandler())
	defer plain.Close()
	if r := realProber(nil).Probe(ctx, httpJob("127.0.0.1", checks.SchemeHTTPS, serverPort(t, plain), "/")); r.Outcome != checks.OutcomeFail || r.Reason != checks.ReasonTLS {
		t.Fatalf("https to plain http = %s/%s, want fail/tls", r.Outcome, r.Reason)
	}
}

func TestProbe_HTTPConnectionFailures(t *testing.T) {
	t.Parallel()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	closedPort := ln.Addr().(*net.TCPAddr).Port
	_ = ln.Close()
	p := realProber(nil)
	if r := p.Probe(context.Background(), httpJob("127.0.0.1", checks.SchemeHTTP, closedPort, "/")); r.Outcome != checks.OutcomeFail || r.Reason != checks.ReasonRefused {
		t.Fatalf("closed port = %s/%s, want fail/refused", r.Outcome, r.Reason)
	}

	release := make(chan struct{})
	slow := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-release:
		}
	}))
	defer slow.Close()
	defer close(release)
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	if r := p.Probe(ctx, httpJob("127.0.0.1", checks.SchemeHTTP, serverPort(t, slow), "/")); r.Outcome != checks.OutcomeTimeout || r.Reason != checks.ReasonTimeout {
		t.Fatalf("no response before the deadline = %s/%s, want timeout", r.Outcome, r.Reason)
	}

	// Loopback outside development: denied before any connection.
	deny := &Prober{Policy: Policy{}, Resolver: &fakeResolver{}, Now: time.Now}
	if r := deny.Probe(context.Background(), httpJob("127.0.0.1", checks.SchemeHTTP, closedPort, "/")); r.Outcome != checks.OutcomeError || r.Reason != checks.ReasonTargetDenied {
		t.Fatalf("denied target = %s/%s, want error/target_denied", r.Outcome, r.Reason)
	}
}

func TestClassifyHTTP(t *testing.T) {
	t.Parallel()
	expiry := time.Date(2027, 1, 2, 3, 4, 5, 0, time.UTC)
	verify := &tls.CertificateVerificationError{
		UnverifiedCertificates: []*x509.Certificate{{NotAfter: expiry}}, Err: x509.UnknownAuthorityError{},
	}
	tests := []struct {
		name            string
		err             error
		outcome, reason string
		expiry          bool
	}{
		{"denied by the dialer", &url.Error{Op: "Get", Err: &net.OpError{Op: "dial", Err: errDenied}}, checks.OutcomeError, checks.ReasonTargetDenied, false},
		{"certificate verification", &url.Error{Op: "Get", Err: verify}, checks.OutcomeFail, checks.ReasonTLS, true},
		{"server alert", &url.Error{Op: "Get", Err: fmt.Errorf("remote error: %w", tls.AlertError(40))}, checks.OutcomeFail, checks.ReasonTLS, false},
		{"not TLS", &url.Error{Op: "Get", Err: tls.RecordHeaderError{Msg: "first record does not look like a TLS handshake"}}, checks.OutcomeFail, checks.ReasonTLS, false},
		{"plain HTTP answer", &url.Error{Op: "Get", Err: http.ErrSchemeMismatch}, checks.OutcomeFail, checks.ReasonTLS, false},
		{"other", &url.Error{Op: "Get", Err: errors.New("malformed HTTP response")}, checks.OutcomeFail, checks.ReasonOther, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			r := classifyHTTP(context.Background(), tt.err)
			if r.Outcome != tt.outcome || r.Reason != tt.reason || (r.TLSCertExpiresAt != nil) != tt.expiry {
				t.Fatalf("= %s/%s expiry %v, want %s/%s expiry %v", r.Outcome, r.Reason, r.TLSCertExpiresAt, tt.outcome, tt.reason, tt.expiry)
			}
		})
	}
}

func TestRequestURL(t *testing.T) {
	t.Parallel()
	tests := []struct {
		host, scheme string
		port         int
		path, want   string
	}{
		{"app.test", checks.SchemeHTTPS, 443, "/", "https://app.test/"},
		{"app.test", checks.SchemeHTTP, 80, "/h?x=1", "http://app.test/h?x=1"},
		{"app.test", checks.SchemeHTTP, 443, "/", "http://app.test:443/"},
		{"app.test", checks.SchemeHTTPS, 8443, "/", "https://app.test:8443/"},
		{"10.0.0.7", checks.SchemeHTTP, 8080, "/", "http://10.0.0.7:8080/"},
		{"2001:db8::7", checks.SchemeHTTPS, 443, "/", "https://[2001:db8::7]/"},
		{"2001:db8::7", checks.SchemeHTTPS, 8443, "/", "https://[2001:db8::7]:8443/"},
	}
	for _, tt := range tests {
		if got := requestURL(httpJob(tt.host, tt.scheme, tt.port, tt.path)); got != tt.want {
			t.Errorf("requestURL(%s %s %d %s) = %s, want %s", tt.host, tt.scheme, tt.port, tt.path, got, tt.want)
		}
	}
}
