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
	ping func(context.Context) error
}

// GetHealthz reports that the process is alive.
func (health) GetHealthz(w http.ResponseWriter, _ *http.Request) {
	httpserver.WriteJSON(w, http.StatusOK, gen.Health{Status: gen.HealthStatusUp})
}

// GetReadyz reports whether the database answers.
func (h health) GetReadyz(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), readyTimeout)
	defer cancel()
	if err := h.ping(ctx); err != nil {
		httpserver.WriteJSON(w, http.StatusServiceUnavailable, gen.Health{Status: gen.HealthStatusDown})
		return
	}
	httpserver.WriteJSON(w, http.StatusOK, gen.Health{Status: gen.HealthStatusUp})
}
