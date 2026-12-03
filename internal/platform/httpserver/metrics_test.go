package httpserver

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Mankeya/goops/internal/platform/metrics"
)

func TestMetrics_LabelsRoutePatternNeverRawPath(t *testing.T) {
	t.Parallel()
	reg := metrics.New("test")
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/devices/{deviceId}", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("POST /api/v1/devices", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
	})
	mux.HandleFunc("GET /boom", func(http.ResponseWriter, *http.Request) { panic("boom") })
	// The production order: Recover outside, request-replacing middleware in
	// between, Metrics innermost.
	h := Chain(mux, Recover, RequestID, Metrics(reg))

	for _, req := range []*http.Request{
		httptest.NewRequest("GET", "/api/v1/devices/0b6c2f1e-0000-4000-8000-000000000001", nil),
		httptest.NewRequest("GET", "/api/v1/devices/0b6c2f1e-0000-4000-8000-000000000002", nil),
		httptest.NewRequest("POST", "/api/v1/devices", nil),
		httptest.NewRequest("GET", "/no/such/path/42", nil),
		httptest.NewRequest("BREW", "/api/v1/devices", nil),
		httptest.NewRequest("GET", "/boom", nil),
	} {
		h.ServeHTTP(httptest.NewRecorder(), req)
	}

	tests := []struct {
		labels map[string]string
		want   float64
	}{
		{map[string]string{"route": "/api/v1/devices/{deviceId}", "method": "GET", "code_class": "2xx"}, 2},
		{map[string]string{"route": "/api/v1/devices", "method": "POST", "code_class": "4xx"}, 1},
		{map[string]string{"route": "unmatched", "method": "GET", "code_class": "4xx"}, 1},
		{map[string]string{"route": "unmatched", "method": "other", "code_class": "4xx"}, 1},
		{map[string]string{"route": "/boom", "method": "GET", "code_class": "5xx"}, 1},
	}
	for _, tt := range tests {
		if got, ok := reg.Value("goops_http_requests_total", tt.labels); !ok || got != tt.want {
			t.Errorf("requests%v = %v, %v; want %v", tt.labels, got, ok, tt.want)
		}
	}
	if got, _ := reg.Value("goops_http_request_duration_seconds",
		map[string]string{"route": "/api/v1/devices/{deviceId}", "method": "GET"}); got != 2 {
		t.Errorf("duration samples = %v, want 2", got)
	}

	rec := httptest.NewRecorder()
	reg.Handler().ServeHTTP(rec, httptest.NewRequest("GET", "/metrics", nil))
	body := rec.Body.String()
	for _, leak := range []string{"0b6c2f1e", "/no/such/path", "BREW"} {
		if strings.Contains(body, leak) {
			t.Errorf("metrics expose %q; labels must be bounded", leak)
		}
	}
	if !strings.Contains(body, `le="0.2"`) || !strings.Contains(body, `le="0.5"`) {
		t.Error("duration buckets lack the 0.2 s / 0.5 s targets")
	}
}

func TestRouteLabel(t *testing.T) {
	t.Parallel()
	for in, want := range map[string]string{"": "unmatched", "GET /a/{id}": "/a/{id}", "/healthz": "/healthz"} {
		if got := routeLabel(in); got != want {
			t.Errorf("routeLabel(%q) = %q, want %q", in, got, want)
		}
	}
}
