package metrics

import (
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/prometheus/client_golang/prometheus"
)

// RegisterPool exposes the statistics of a pgx pool at scrape time.
func (r *Registry) RegisterPool(pool *pgxpool.Pool) {
	r.reg.MustRegister(poolCollector{stat: pool.Stat})
}

var (
	poolAcquired = prometheus.NewDesc("goops_db_pool_acquired_connections",
		"Connections currently in use.", nil, nil)
	poolIdle = prometheus.NewDesc("goops_db_pool_idle_connections",
		"Idle connections in the pool.", nil, nil)
	poolTotal = prometheus.NewDesc("goops_db_pool_total_connections",
		"Open connections (acquired, idle and being created).", nil, nil)
	poolMax = prometheus.NewDesc("goops_db_pool_max_connections",
		"Maximum size of the pool.", nil, nil)
	poolAcquires = prometheus.NewDesc("goops_db_pool_acquires_total",
		"Successful acquires from the pool.", nil, nil)
	poolEmptyAcquires = prometheus.NewDesc("goops_db_pool_empty_acquires_total",
		"Acquires that had to wait for a connection.", nil, nil)
	poolAcquireWait = prometheus.NewDesc("goops_db_pool_acquire_wait_seconds_total",
		"Total time spent waiting for a connection.", nil, nil)
)

// poolCollector reads pgxpool.Stat on every scrape.
type poolCollector struct {
	stat func() *pgxpool.Stat
}

// Describe sends the metric descriptions.
func (poolCollector) Describe(ch chan<- *prometheus.Desc) {
	for _, d := range []*prometheus.Desc{poolAcquired, poolIdle, poolTotal, poolMax, poolAcquires, poolEmptyAcquires, poolAcquireWait} {
		ch <- d
	}
}

// Collect sends the current pool statistics.
func (c poolCollector) Collect(ch chan<- prometheus.Metric) {
	s := c.stat()
	ch <- prometheus.MustNewConstMetric(poolAcquired, prometheus.GaugeValue, float64(s.AcquiredConns()))
	ch <- prometheus.MustNewConstMetric(poolIdle, prometheus.GaugeValue, float64(s.IdleConns()))
	ch <- prometheus.MustNewConstMetric(poolTotal, prometheus.GaugeValue, float64(s.TotalConns()))
	ch <- prometheus.MustNewConstMetric(poolMax, prometheus.GaugeValue, float64(s.MaxConns()))
	ch <- prometheus.MustNewConstMetric(poolAcquires, prometheus.CounterValue, float64(s.AcquireCount()))
	ch <- prometheus.MustNewConstMetric(poolEmptyAcquires, prometheus.CounterValue, float64(s.EmptyAcquireCount()))
	ch <- prometheus.MustNewConstMetric(poolAcquireWait, prometheus.CounterValue, s.AcquireDuration().Seconds())
}
