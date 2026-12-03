package metrics

import (
	"io"
	"net/http/httptest"
	"strings"
	"testing"
)

func scrape(t *testing.T, r *Registry) string {
	t.Helper()
	rec := httptest.NewRecorder()
	r.Handler().ServeHTTP(rec, httptest.NewRequest("GET", "/metrics", nil))
	if rec.Code != 200 {
		t.Fatalf("scrape status = %d", rec.Code)
	}
	b, _ := io.ReadAll(rec.Body)
	return string(b)
}

func TestRegistry_ExposesBuildInfoRuntimeAndProcess(t *testing.T) {
	t.Parallel()
	out := scrape(t, New("1.2.3"))
	for _, want := range []string{`goops_build_info{version="1.2.3"} 1`, "go_goroutines", "process_start_time_seconds"} {
		if !strings.Contains(out, want) {
			t.Errorf("scrape lacks %q", want)
		}
	}
}

func TestRegistry_MetricKinds(t *testing.T) {
	t.Parallel()
	r := New("dev")
	c := r.NewCounter("goops_test_total", "t")
	c.Inc()
	c.Add(2)
	cv := r.NewCounterVec("goops_test_vec_total", "t", "kind")
	cv.Inc("a")
	cv.Add(4, "a")
	g := r.NewGauge("goops_test_gauge", "t")
	g.Set(7)
	gv := r.NewGaugeVec("goops_test_gauge_vec", "t", "kind")
	gv.Set(9, "b")
	r.NewGaugeFunc("goops_test_func", "t", func() float64 { return 11 })
	h := r.NewHistogram("goops_test_seconds", "t", []float64{0.1, 1})
	h.Observe(0.5)
	hv := r.NewHistogramVec("goops_test_vec_seconds", "t", []float64{1}, "kind")
	hv.Observe(2, "c")
	hv.Observe(3, "c")

	tests := []struct {
		name   string
		labels map[string]string
		want   float64
	}{
		{"goops_test_total", nil, 3},
		{"goops_test_vec_total", map[string]string{"kind": "a"}, 5},
		{"goops_test_gauge", nil, 7},
		{"goops_test_gauge_vec", map[string]string{"kind": "b"}, 9},
		{"goops_test_func", nil, 11},
		{"goops_test_seconds", nil, 1},
		{"goops_test_vec_seconds", map[string]string{"kind": "c"}, 2},
	}
	for _, tt := range tests {
		got, ok := r.Value(tt.name, tt.labels)
		if !ok || got != tt.want {
			t.Errorf("Value(%s, %v) = %v, %v; want %v", tt.name, tt.labels, got, ok, tt.want)
		}
	}
	if _, ok := r.Value("goops_test_vec_total", map[string]string{"kind": "missing"}); ok {
		t.Error("Value found a series with unknown labels")
	}
	if _, ok := r.Value("goops_absent", nil); ok {
		t.Error("Value found an unregistered metric")
	}
}
