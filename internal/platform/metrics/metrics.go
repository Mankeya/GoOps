// Package metrics is the only package that knows the Prometheus client
// (ADR 0015). Modules receive a *Registry and create their metrics through
// it, so swapping the library later touches this package alone.
//
// Naming follows Prometheus conventions with the goops_ prefix; labels take
// only bounded, enumerated values (never ids, hosts, IPs or raw paths).
package metrics

import (
	"net/http"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

// Registry holds the metrics of one process.
type Registry struct {
	reg *prometheus.Registry
}

// New returns a registry with the Go runtime and process collectors and
// goops_build_info{version}.
func New(version string) *Registry {
	r := &Registry{reg: prometheus.NewRegistry()}
	r.reg.MustRegister(
		collectors.NewGoCollector(),
		collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}),
	)
	r.NewGaugeVec("goops_build_info", "Build information; the value is always 1.", "version").Set(1, version)
	return r
}

// Handler serves the registry in the Prometheus text format.
func (r *Registry) Handler() http.Handler {
	return promhttp.HandlerFor(r.reg, promhttp.HandlerOpts{})
}

// Counter is a monotonically increasing value without labels.
type Counter struct{ c prometheus.Counter }

// Inc adds 1.
func (c Counter) Inc() { c.c.Inc() }

// Add adds v (v >= 0).
func (c Counter) Add(v float64) { c.c.Add(v) }

// CounterVec is a counter with labels.
type CounterVec struct{ v *prometheus.CounterVec }

// Inc adds 1 to the series with the given label values (in declaration order).
func (c CounterVec) Inc(labels ...string) { c.v.WithLabelValues(labels...).Inc() }

// Add adds v to the series with the given label values.
func (c CounterVec) Add(v float64, labels ...string) { c.v.WithLabelValues(labels...).Add(v) }

// Gauge is a value that goes up and down, without labels.
type Gauge struct{ g prometheus.Gauge }

// Set sets the value.
func (g Gauge) Set(v float64) { g.g.Set(v) }

// GaugeVec is a gauge with labels.
type GaugeVec struct{ v *prometheus.GaugeVec }

// Set sets the series with the given label values.
func (g GaugeVec) Set(v float64, labels ...string) { g.v.WithLabelValues(labels...).Set(v) }

// Histogram observes values into buckets, without labels.
type Histogram struct{ h prometheus.Histogram }

// Observe records one value.
func (h Histogram) Observe(v float64) { h.h.Observe(v) }

// HistogramVec is a histogram with labels.
type HistogramVec struct{ v *prometheus.HistogramVec }

// Observe records one value in the series with the given label values.
func (h HistogramVec) Observe(v float64, labels ...string) { h.v.WithLabelValues(labels...).Observe(v) }

// NewCounter registers a counter.
func (r *Registry) NewCounter(name, help string) Counter {
	c := prometheus.NewCounter(prometheus.CounterOpts{Name: name, Help: help})
	r.reg.MustRegister(c)
	return Counter{c}
}

// NewCounterVec registers a counter with labels.
func (r *Registry) NewCounterVec(name, help string, labels ...string) CounterVec {
	v := prometheus.NewCounterVec(prometheus.CounterOpts{Name: name, Help: help}, labels)
	r.reg.MustRegister(v)
	return CounterVec{v}
}

// NewGauge registers a gauge.
func (r *Registry) NewGauge(name, help string) Gauge {
	g := prometheus.NewGauge(prometheus.GaugeOpts{Name: name, Help: help})
	r.reg.MustRegister(g)
	return Gauge{g}
}

// NewGaugeVec registers a gauge with labels.
func (r *Registry) NewGaugeVec(name, help string, labels ...string) GaugeVec {
	v := prometheus.NewGaugeVec(prometheus.GaugeOpts{Name: name, Help: help}, labels)
	r.reg.MustRegister(v)
	return GaugeVec{v}
}

// NewGaugeFunc registers a gauge whose value is read from fn at scrape time.
func (r *Registry) NewGaugeFunc(name, help string, fn func() float64) {
	r.reg.MustRegister(prometheus.NewGaugeFunc(prometheus.GaugeOpts{Name: name, Help: help}, fn))
}

// NewHistogram registers a histogram with the given upper bounds.
func (r *Registry) NewHistogram(name, help string, buckets []float64) Histogram {
	h := prometheus.NewHistogram(prometheus.HistogramOpts{Name: name, Help: help, Buckets: buckets})
	r.reg.MustRegister(h)
	return Histogram{h}
}

// NewHistogramVec registers a histogram with labels.
func (r *Registry) NewHistogramVec(name, help string, buckets []float64, labels ...string) HistogramVec {
	v := prometheus.NewHistogramVec(prometheus.HistogramOpts{Name: name, Help: help, Buckets: buckets}, labels)
	r.reg.MustRegister(v)
	return HistogramVec{v}
}
