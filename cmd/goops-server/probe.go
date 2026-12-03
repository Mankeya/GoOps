package main

import (
	"net/http"
	"slices"
	"time"

	"github.com/Mankeya/goops/internal/api/gen"
	"github.com/Mankeya/goops/internal/engine"
	"github.com/Mankeya/goops/internal/platform/httpserver"
	"github.com/Mankeya/goops/internal/platform/principal"
)

// probeStatus serves GET /api/v1/probe from this process's engine, ICMP
// self-test and breakers. It lives in main because it joins engine and
// engine/probe, which must not import each other's consumers.
type probeStatus struct {
	engine interface{ Status() engine.Status }
	icmp   interface {
		ICMPAvailable() (bool, bool, time.Time)
	}
	breakers interface {
		Status() map[string]engine.BreakerStatus
	}
}

// GetProbeStatus handles GET /api/v1/probe (any signed-in role).
func (p probeStatus) GetProbeStatus(w http.ResponseWriter, r *http.Request) {
	if _, err := principal.Authorize(r.Context(), principal.ActionRead); err != nil {
		httpserver.WriteError(w, r, err)
		return
	}
	st := p.engine.Status()
	out := gen.ProbeStatus{Leader: st.Leader, Checks: st.Checks, Breakers: []gen.ProbeBreaker{}}
	if st.Leader {
		since := st.LeaderSince.UTC()
		out.LeaderSince = &since
	}
	if ok, known, at := p.icmp.ICMPAvailable(); known {
		at = at.UTC()
		out.IcmpAvailable, out.IcmpTestedAt = &ok, &at
	}
	bs := p.breakers.Status()
	deps := make([]string, 0, len(bs))
	for dep := range bs {
		deps = append(deps, dep)
	}
	slices.Sort(deps)
	for _, dep := range deps {
		out.Breakers = append(out.Breakers, gen.ProbeBreaker{
			Dependency: gen.ProbeBreakerDependency(dep), State: gen.BreakerState(bs[dep].State), Since: bs[dep].Since.UTC(),
		})
	}
	httpserver.WriteJSON(w, http.StatusOK, out)
}
