package checks

import (
	"slices"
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
}

func TestCheck_Validate(t *testing.T) {
	base := func(typ string) Check {
		c := CreateInput{Type: typ}.build(testDevice)
		if typ == TypeTCP {
			c.Port = 22
		}
		return c
	}
	tests := []struct {
		name              string
		c                 Check
		portSet, echoSet  bool
		wantField, wantCd string
	}{
		{"icmp ok", base(TypeICMP), false, false, "", ""},
		{"tcp ok", base(TypeTCP), true, false, "", ""},
		{"bad type", func() Check { c := base(TypeICMP); c.Type = "http"; return c }(), false, false, "type", "type.invalid"},
		{"tcp without port", func() Check { c := base(TypeTCP); c.Port = 0; return c }(), false, false, "port", "port.out_of_range"},
		{"tcp port too high", func() Check { c := base(TypeTCP); c.Port = 65536; return c }(), true, false, "port", "port.out_of_range"},
		{"tcp with echoes", func() Check { c := base(TypeTCP); c.Echoes = 3; return c }(), true, true, "echoes", "echoes.not_allowed"},
		{"icmp with port", func() Check { c := base(TypeICMP); c.Port = 80; return c }(), true, false, "port", "port.not_allowed"},
		{"echoes 0", func() Check { c := base(TypeICMP); c.Echoes = 0; return c }(), false, true, "echoes", "echoes.out_of_range"},
		{"echoes 11", func() Check { c := base(TypeICMP); c.Echoes = 11; return c }(), false, true, "echoes", "echoes.out_of_range"},
		{"interval 9", func() Check { c := base(TypeICMP); c.IntervalSeconds = 9; c.TimeoutSeconds = 1; return c }(), false, false, "intervalSeconds", "interval.out_of_range"},
		{"timeout 61", func() Check { c := base(TypeICMP); c.TimeoutSeconds = 61; c.IntervalSeconds = 120; return c }(), false, false, "timeoutSeconds", "timeout.out_of_range"},
		{"timeout = interval", func() Check { c := base(TypeICMP); c.IntervalSeconds = 10; c.TimeoutSeconds = 10; return c }(), false, false, "timeoutSeconds", "timeout.not_below_interval"},
		{"6 echoes in 1 s", func() Check { c := base(TypeICMP); c.Echoes = 6; c.TimeoutSeconds = 1; return c }(), false, true, "echoes", "echoes.exceed_timeout"},
		{"5 echoes in 1 s fit", func() Check { c := base(TypeICMP); c.Echoes = 5; c.TimeoutSeconds = 1; return c }(), false, true, "", ""},
		{"10 echoes in 2 s fit", func() Check { c := base(TypeICMP); c.Echoes = 10; c.TimeoutSeconds = 2; return c }(), false, true, "", ""},
		{"fail threshold 0", func() Check { c := base(TypeICMP); c.FailThreshold = 0; return c }(), false, false, "failThreshold", "fail_threshold.out_of_range"},
		{"recover threshold 11", func() Check { c := base(TypeICMP); c.RecoverThreshold = 11; return c }(), false, false, "recoverThreshold", "recover_threshold.out_of_range"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.c.validate(tt.portSet, tt.echoSet)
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
