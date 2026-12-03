package engine

import "github.com/Mankeya/goops/internal/platform/metrics"

// Skip and write-error reasons (bounded label values, ADR 0015/0018).
const (
	skipOverlap         = "overlap"
	skipQueueFull       = "queue_full"
	writeBufferFull     = "buffer_full"
	writeNoPartition    = "no_partition"
	writeBadData        = "bad_data"
	writeLeadershipLost = "leadership_lost"
)

// engineMetrics are the ADR 0015/0018 engine metrics.
type engineMetrics struct {
	runs          metrics.CounterVec
	runDuration   metrics.HistogramVec
	skipped       metrics.CounterVec
	scheduleDelay metrics.Histogram
	queueDepth    metrics.Gauge
	written       metrics.Counter
	writeErrors   metrics.CounterVec
	leader        metrics.Gauge
	buffer        metrics.Gauge
}

var (
	runBuckets   = []float64{0.001, 0.005, 0.01, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5, 10, 30, 60}
	delayBuckets = []float64{0.01, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5, 10}
)

func newEngineMetrics(reg *metrics.Registry) engineMetrics {
	return engineMetrics{
		runs: reg.NewCounterVec("goops_check_runs_total",
			"Check runs by check type and outcome.", "type", "outcome"),
		runDuration: reg.NewHistogramVec("goops_check_run_duration_seconds",
			"Duration of check runs by type.", runBuckets, "type"),
		skipped: reg.NewCounterVec("goops_check_runs_skipped_total",
			"Planned runs that were skipped, by reason (overlap, queue_full).", "reason"),
		scheduleDelay: reg.NewHistogram("goops_check_schedule_delay_seconds",
			"Delay between the planned and the actual start of a run.", delayBuckets),
		queueDepth: reg.NewGauge("goops_scheduler_queue_depth",
			"Runs waiting for a free worker."),
		written: reg.NewCounter("goops_check_results_written_total",
			"Check results stored."),
		writeErrors: reg.NewCounterVec("goops_check_result_write_errors_total",
			"Check results not stored, by reason (buffer_full, no_partition, bad_data, leadership_lost).", "reason"),
		leader: reg.NewGauge("goops_engine_leader",
			"1 while this process is the active Monitor Engine."),
		buffer: reg.NewGauge("goops_check_result_buffer_size",
			"Results waiting to be written."),
	}
}
