package main

import (
	"context"
	"net/http"
	"time"

	"github.com/Mankeya/goops/internal/api/gen"
	"github.com/Mankeya/goops/internal/platform/httpserver"
)

const readyTimeout = 2 * time.Second

// health implements the liveness and readiness probes.
type health struct {
	// ready lists the readiness conditions: database ping, result partitions
	// for today and tomorrow (ADR 0008).
	ready []func(context.Context) error
}

// GetHealthz reports that the process is alive.
func (health) GetHealthz(w http.ResponseWriter, _ *http.Request) {
	httpserver.WriteJSON(w, http.StatusOK, gen.Health{Status: gen.HealthStatusUp})
}

// GetReadyz reports whether every readiness condition holds.
func (h health) GetReadyz(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), readyTimeout)
	defer cancel()
	for _, check := range h.ready {
		if err := check(ctx); err != nil {
			httpserver.WriteJSON(w, http.StatusServiceUnavailable, gen.Health{Status: gen.HealthStatusDown})
			return
		}
	}
	httpserver.WriteJSON(w, http.StatusOK, gen.Health{Status: gen.HealthStatusUp})
}
