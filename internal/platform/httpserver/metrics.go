package httpserver

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/Mankeya/goops/internal/platform/metrics"
)

// requestBuckets cover 5 ms .. 2.5 s and include the ADR 0014 p95/p99
// targets (0.2 s and 0.5 s) as exact bounds.
var requestBuckets = []float64{0.005, 0.01, 0.025, 0.05, 0.1, 0.2, 0.5, 1, 2.5}

// unmatchedRoute labels requests that matched no route, so raw paths never
// become label values (ADR 0015 cardinality rule).
const unmatchedRoute = "unmatched"

// Metrics counts requests and observes their duration by route pattern.
// It must wrap the router directly (innermost): the standard ServeMux sets
// r.Pattern on the request it receives, and middleware that replaces the
// request (WithContext) would hide it from outer layers.
func Metrics(reg *metrics.Registry) func(http.Handler) http.Handler {
	requests := reg.NewCounterVec("goops_http_requests_total",
		"HTTP requests by route pattern, method and status class.", "route", "method", "code_class")
	duration := reg.NewHistogramVec("goops_http_request_duration_seconds",
		"HTTP request duration by route pattern and method.", requestBuckets, "route", "method")
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now()
			rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
			panicked := true
			defer func() {
				status := rec.status
				if panicked {
					status = http.StatusInternalServerError // Recover (outer) answers 500
				}
				route, method := routeLabel(r.Pattern), methodLabel(r.Method)
				requests.Inc(route, method, strconv.Itoa(status/100)+"xx")
				duration.Observe(time.Since(start).Seconds(), route, method)
			}()
			next.ServeHTTP(rec, r)
			panicked = false
		})
	}
}

// routeLabel strips the method from a ServeMux pattern ("GET /a/{id}" ->
// "/a/{id}"); the method has its own label.
func routeLabel(pattern string) string {
	if pattern == "" {
		return unmatchedRoute
	}
	if i := strings.IndexByte(pattern, ' '); i >= 0 {
		return pattern[i+1:]
	}
	return pattern
}

// methodLabel bounds the method label to the standard methods.
func methodLabel(m string) string {
	switch m {
	case http.MethodGet, http.MethodHead, http.MethodPost, http.MethodPut, http.MethodPatch,
		http.MethodDelete, http.MethodOptions, http.MethodConnect, http.MethodTrace:
		return m
	}
	return "other"
}
