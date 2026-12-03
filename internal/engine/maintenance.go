package engine

import (
	"time"

	"github.com/Mankeya/goops/internal/platform/maintenance"
)

// HistoryRetention is how long transitions and engine gaps are kept: the SLA
// history (ADR 0014).
const HistoryRetention = 2 * 365 * 24 * time.Hour

// RegisterMaintenance adds the daily batched deletes of transitions and
// engine gaps past retention (ADR 0008).
func RegisterMaintenance(r *maintenance.Runner) {
	r.Add(r.DeleteOlderThan("check-transitions", "check_transitions", "at", HistoryRetention))
	r.Add(r.DeleteOlderThan("device-transitions", "device_transitions", "at", HistoryRetention))
	r.Add(r.DeleteOlderThan("engine-gaps", "engine_gaps", "ended_at", HistoryRetention))
}
