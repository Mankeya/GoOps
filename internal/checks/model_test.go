package checks

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

var testDevice = Device{ID: uuid.MustParse("00000000-0000-7000-8000-0000000000d1"), Host: "10.0.0.1", IntervalSeconds: 60, TimeoutSeconds: 5}

func TestCreateInput_BuildDefaults(t *testing.T) {
	icmp := CreateInput{Type: TypeICMP}.build(testDevice)
	want := Check{
		DeviceID: testDevice.ID, Type: TypeICMP, Echoes: 3, IntervalSeconds: 60, TimeoutSeconds: 5,
		FailThreshold: 3, RecoverThreshold: 2, Enabled: true,
	}
	if icmp != (want) {
		t.Fatalf("icmp defaults = %+v, want %+v", icmp, want)
	}
	tcp := CreateInput{Type: TypeTCP, Port: ptr(443), IntervalSeconds: ptr(30), Enabled: ptr(false)}.build(testDevice)
	if tcp.Echoes != 0 || tcp.Port != 443 || tcp.IntervalSeconds != 30 || tcp.TimeoutSeconds != 5 || tcp.Enabled {
		t.Fatalf("tcp = %+v: want port 443, interval 30, timeout from device, disabled, no echoes", tcp)
	}
	if tcp.HTTP != (HTTPSpec{}) {
		t.Fatalf("tcp HTTP = %+v, want zero", tcp.HTTP)
	}
}

func TestCreateInput_BuildHTTPDefaults(t *testing.T) {
	tests := []struct {
		name string
		in   CreateInput
		port int
		spec HTTPSpec
	}{
		{"https default port", CreateInput{Type: TypeHTTP, HTTP: HTTPInput{Scheme: ptr(SchemeHTTPS)}}, 443,
			HTTPSpec{Scheme: SchemeHTTPS, Path: "/", TLSVerify: true, StatusMin: 200, StatusMax: 399}},
		{"http default port", CreateInput{Type: TypeHTTP, HTTP: HTTPInput{Scheme: ptr(SchemeHTTP)}}, 80,
			HTTPSpec{Scheme: SchemeHTTP, Path: "/", TLSVerify: true, StatusMin: 200, StatusMax: 399}},
		{"explicit values", CreateInput{Type: TypeHTTP, Port: ptr(8443), HTTP: HTTPInput{
			Scheme: ptr(SchemeHTTPS), Path: ptr("/health?full=1"), TLSVerify: ptr(false), StatusMin: ptr(200), StatusMax: ptr(204),
		}}, 8443, HTTPSpec{Scheme: SchemeHTTPS, Path: "/health?full=1", TLSVerify: false, StatusMin: 200, StatusMax: 204}},
		{"no scheme: no port", CreateInput{Type: TypeHTTP}, 0,
			HTTPSpec{Path: "/", TLSVerify: true, StatusMin: 200, StatusMax: 399}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := tt.in.build(testDevice)
			if c.Port != tt.port || c.HTTP != tt.spec || c.Echoes != 0 {
				t.Fatalf("build = port %d, %+v, echoes %d; want port %d, %+v, no echoes", c.Port, c.HTTP, c.Echoes, tt.port, tt.spec)
			}
		})
	}
}

func TestUpdateInput_SchemeChangeKeepsPort(t *testing.T) {
	c := CreateInput{Type: TypeHTTP, HTTP: HTTPInput{Scheme: ptr(SchemeHTTPS)}}.build(testDevice)
	c = UpdateInput{HTTP: HTTPInput{Scheme: ptr(SchemeHTTP)}}.apply(c)
	if c.Port != 443 || c.HTTP.Scheme != SchemeHTTP {
		t.Fatalf("after scheme change: port %d scheme %s, want 443 http (the default port applies only on create)", c.Port, c.HTTP.Scheme)
	}
}

func TestUpdateInput_PlainHTTPResetsTLSVerify(t *testing.T) {
	c := CreateInput{Type: TypeHTTP, HTTP: HTTPInput{Scheme: ptr(SchemeHTTPS), TLSVerify: ptr(false)}}.build(testDevice)
	c = UpdateInput{HTTP: HTTPInput{Scheme: ptr(SchemeHTTP)}}.apply(c)
	c = UpdateInput{HTTP: HTTPInput{Scheme: ptr(SchemeHTTPS)}}.apply(c)
	if !c.HTTP.TLSVerify {
		t.Fatal("https -> http -> https kept tlsVerify false; a hidden opt-out must not come back")
	}
}

func TestCheck_Validate(t *testing.T) {
	base := func(typ string) Check {
		c := CreateInput{Type: typ}.build(testDevice)
		switch typ {
		case TypeTCP:
			c.Port = 22
		case TypeHTTP:
			c.Port, c.HTTP.Scheme = 443, SchemeHTTPS
		}
		return c
	}
	http := func(f func(c *Check)) Check {
		c := base(TypeHTTP)
		f(&c)
		return c
	}
	tests := []struct {
		name              string
		c                 Check
		p                 present
		wantField, wantCd string
	}{
		{"icmp ok", base(TypeICMP), present{}, "", ""},
		{"tcp ok", base(TypeTCP), present{port: true}, "", ""},
		{"http ok", base(TypeHTTP), present{scheme: true}, "", ""},
		{"http path with query", http(func(c *Check) { c.HTTP.Path = "/api/health?probe=goops&x=%20" }), present{path: true}, "", ""},
		{"http without scheme", http(func(c *Check) { c.HTTP.Scheme = "" }), present{}, "scheme", "scheme.invalid"},
		{"http bad scheme", http(func(c *Check) { c.HTTP.Scheme = "ftp" }), present{scheme: true}, "scheme", "scheme.invalid"},
		{"http without port", http(func(c *Check) { c.Port = 0 }), present{}, "port", "port.out_of_range"},
		{"http with echoes", http(func(c *Check) { c.Echoes = 3 }), present{echoes: true}, "echoes", "echoes.not_allowed"},
		{"http path without slash", http(func(c *Check) { c.HTTP.Path = "health" }), present{path: true}, "path", "path.invalid"},
		{"http path with space", http(func(c *Check) { c.HTTP.Path = "/a b" }), present{path: true}, "path", "path.invalid"},
		{"http path with fragment", http(func(c *Check) { c.HTTP.Path = "/a#b" }), present{path: true}, "path", "path.invalid"},
		{"http path non-ASCII", http(func(c *Check) { c.HTTP.Path = "/ação" }), present{path: true}, "path", "path.invalid"},
		{"http path bad escape", http(func(c *Check) { c.HTTP.Path = "/%zz" }), present{path: true}, "path", "path.invalid"},
		{"http path too long", http(func(c *Check) { c.HTTP.Path = "/" + strings.Repeat("a", 1024) }), present{path: true}, "path", "path.invalid"},
		{"http path 1024 fits", http(func(c *Check) { c.HTTP.Path = "/" + strings.Repeat("a", 1023) }), present{path: true}, "", ""},
		{"http status below 100", http(func(c *Check) { c.HTTP.StatusMin = 99 }), present{status: true}, "expectedStatus", "expected_status.out_of_range"},
		{"http status above 599", http(func(c *Check) { c.HTTP.StatusMax = 600 }), present{status: true}, "expectedStatus", "expected_status.out_of_range"},
		{"http status inverted", http(func(c *Check) { c.HTTP.StatusMin, c.HTTP.StatusMax = 300, 200 }), present{status: true}, "expectedStatus", "expected_status.inverted"},
		{"http single status", http(func(c *Check) { c.HTTP.StatusMin, c.HTTP.StatusMax = 204, 204 }), present{status: true}, "", ""},
		{"tlsVerify on plain http", http(func(c *Check) { c.HTTP.Scheme = SchemeHTTP }), present{tlsVerify: true}, "tlsVerify", "tls_verify.not_allowed"},
		{"tcp with scheme", base(TypeTCP), present{port: true, scheme: true}, "scheme", "scheme.not_allowed"},
		{"icmp with path", base(TypeICMP), present{path: true}, "path", "path.not_allowed"},
		{"tcp with tlsVerify", base(TypeTCP), present{port: true, tlsVerify: true}, "tlsVerify", "tls_verify.not_allowed"},
		{"icmp with expected status", base(TypeICMP), present{status: true}, "expectedStatus", "expected_status.not_allowed"},
		{"bad type", func() Check { c := base(TypeICMP); c.Type = "dns"; return c }(), present{}, "type", "type.invalid"},
		{"tcp without port", func() Check { c := base(TypeTCP); c.Port = 0; return c }(), present{}, "port", "port.out_of_range"},
		{"tcp port too high", func() Check { c := base(TypeTCP); c.Port = 65536; return c }(), present{port: true}, "port", "port.out_of_range"},
		{"tcp with echoes", func() Check { c := base(TypeTCP); c.Echoes = 3; return c }(), present{port: true, echoes: true}, "echoes", "echoes.not_allowed"},
		{"icmp with port", func() Check { c := base(TypeICMP); c.Port = 80; return c }(), present{port: true}, "port", "port.not_allowed"},
		{"echoes 0", func() Check { c := base(TypeICMP); c.Echoes = 0; return c }(), present{echoes: true}, "echoes", "echoes.out_of_range"},
		{"echoes 11", func() Check { c := base(TypeICMP); c.Echoes = 11; return c }(), present{echoes: true}, "echoes", "echoes.out_of_range"},
		{"interval 9", func() Check { c := base(TypeICMP); c.IntervalSeconds = 9; c.TimeoutSeconds = 1; return c }(), present{}, "intervalSeconds", "interval.out_of_range"},
		{"timeout 61", func() Check { c := base(TypeICMP); c.TimeoutSeconds = 61; c.IntervalSeconds = 120; return c }(), present{}, "timeoutSeconds", "timeout.out_of_range"},
		{"timeout = interval", func() Check { c := base(TypeICMP); c.IntervalSeconds = 10; c.TimeoutSeconds = 10; return c }(), present{}, "timeoutSeconds", "timeout.not_below_interval"},
		{"6 echoes in 1 s", func() Check { c := base(TypeICMP); c.Echoes = 6; c.TimeoutSeconds = 1; return c }(), present{echoes: true}, "echoes", "echoes.exceed_timeout"},
		{"5 echoes in 1 s fit", func() Check { c := base(TypeICMP); c.Echoes = 5; c.TimeoutSeconds = 1; return c }(), present{echoes: true}, "", ""},
		{"10 echoes in 2 s fit", func() Check { c := base(TypeICMP); c.Echoes = 10; c.TimeoutSeconds = 2; return c }(), present{echoes: true}, "", ""},
		{"fail threshold 0", func() Check { c := base(TypeICMP); c.FailThreshold = 0; return c }(), present{}, "failThreshold", "fail_threshold.out_of_range"},
		{"recover threshold 11", func() Check { c := base(TypeICMP); c.RecoverThreshold = 11; return c }(), present{}, "recoverThreshold", "recover_threshold.out_of_range"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.c.validate(tt.p)
			if tt.wantField == "" {
				if err != nil {
					t.Fatalf("validate() = %v, want nil", err)
				}
				return
			}
			if got := codesOf(err); !slices.Contains(got, tt.wantField+"="+tt.wantCd) {
				t.Fatalf("validate() codes = %v, want %s=%s", got, tt.wantField, tt.wantCd)
			}
		})
	}
}

func TestCheck_Effective(t *testing.T) {
	created := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	last := created.Add(time.Minute)
	up := Check{IntervalSeconds: 60, CreatedAt: created, State: State{Status: StatusUp, Since: created, LastResultAt: &last}}

	if got := up.Effective(last.Add(3 * time.Minute)); got.Status != StatusUp {
		t.Fatalf("exactly 3 intervals: status = %s, want up", got.Status)
	}
	got := up.Effective(last.Add(3*time.Minute + time.Second))
	if got.Status != StatusUnknown || got.Reason == nil || *got.Reason != ReasonStale {
		t.Fatalf("after 3 intervals: %+v, want unknown/stale", got)
	}
	if want := last.Add(time.Minute); !got.Since.Equal(want) {
		t.Fatalf("stale since = %s, want %s (when the missing result was due)", got.Since, want)
	}
	if up.State.Status != StatusUp {
		t.Fatal("Effective must not change the stored state")
	}

	noResult := Check{IntervalSeconds: 10, CreatedAt: created, State: State{Status: StatusDown, Since: created}}
	if got := noResult.Effective(created.Add(31 * time.Second)); got.Status != StatusUnknown {
		t.Fatalf("down without results for 3 intervals since creation: %s, want unknown", got.Status)
	}
	unknown := Check{IntervalSeconds: 10, CreatedAt: created, State: State{Status: StatusUnknown, Since: created}}
	if got := unknown.Effective(created.Add(time.Hour)); got.Reason != nil {
		t.Fatalf("an unknown check keeps its own reason, got %v", *got.Reason)
	}
}
