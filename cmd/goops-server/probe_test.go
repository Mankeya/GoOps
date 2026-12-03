package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Mankeya/goops/internal/api/gen"
	"github.com/Mankeya/goops/internal/engine"
	"github.com/Mankeya/goops/internal/platform/principal"
)

type fakeEngine engine.Status

func (f fakeEngine) Status() engine.Status { return engine.Status(f) }

type fakeICMP struct {
	ok, known bool
	at        time.Time
}

func (f fakeICMP) ICMPAvailable() (bool, bool, time.Time) { return f.ok, f.known, f.at }

type fakeBreakers map[string]engine.BreakerStatus

func (f fakeBreakers) Status() map[string]engine.BreakerStatus { return f }

func TestProbeStatus(t *testing.T) {
	t.Parallel()
	at := time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)
	p := probeStatus{
		engine: fakeEngine{},
		icmp:   fakeICMP{},
		breakers: fakeBreakers{
			engine.DependencyICMP: {State: engine.BreakerOpen, Since: at},
			engine.DependencyDNS:  {State: engine.BreakerClosed, Since: at},
		},
	}
	get := func(p probeStatus, role principal.Role) (int, gen.ProbeStatus) {
		r := httptest.NewRequest(http.MethodGet, "/api/v1/probe", nil)
		if role != "" {
			r = r.WithContext(principal.With(r.Context(), principal.Principal{UserID: uuid.New(), Role: role}))
		}
		w := httptest.NewRecorder()
		p.GetProbeStatus(w, r)
		var out gen.ProbeStatus
		_ = json.Unmarshal(w.Body.Bytes(), &out)
		return w.Code, out
	}
	if code, _ := get(p, ""); code != http.StatusUnauthorized {
		t.Fatalf("anonymous = %d, want 401", code)
	}
	code, out := get(p, principal.RoleUser)
	if code != http.StatusOK || out.Leader || out.LeaderSince != nil || out.IcmpAvailable != nil || out.IcmpTestedAt != nil {
		t.Fatalf("non-leader before self-test = %d %+v", code, out)
	}
	if len(out.Breakers) != 2 || out.Breakers[0].Dependency != gen.ProbeBreakerDependencyDns || out.Breakers[1].State != gen.BreakerStateOpen {
		t.Fatalf("breakers = %+v, want dns then icmp(open)", out.Breakers)
	}
	p.engine = fakeEngine{Leader: true, LeaderSince: at, Checks: 7}
	p.icmp = fakeICMP{ok: false, known: true, at: at}
	_, out = get(p, principal.RoleAdmin)
	if !out.Leader || !out.LeaderSince.Equal(at) || out.Checks != 7 || out.IcmpAvailable == nil || *out.IcmpAvailable {
		t.Fatalf("leader with ICMP unavailable = %+v", out)
	}
}
