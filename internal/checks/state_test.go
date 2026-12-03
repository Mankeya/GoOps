package checks

import (
	"testing"
	"time"
)

var t0 = time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)

// at returns t0 + n x 10 s (one result per 10 s interval).
func at(n int) time.Time { return t0.Add(time.Duration(n) * 10 * time.Second) }

func obs(n int, outcome string) Observation {
	reason := ""
	if outcome == OutcomeFail {
		reason = "no_reply"
	}
	if outcome == OutcomeError {
		reason = "icmp_unavailable"
	}
	return Observation{At: at(n), Outcome: outcome, Reason: reason}
}

var th = Thresholds{Fail: 3, Recover: 2}

// run applies outcomes from result 1 onwards and returns the final state and
// every transition.
func run(m Machine, outcomes ...string) (Machine, []Transition) {
	var trs []Transition
	for i, o := range outcomes {
		var tr *Transition
		m, tr = m.Apply(obs(i+1, o), th)
		if tr != nil {
			trs = append(trs, *tr)
		}
	}
	return m, trs
}

func TestMachine_Transitions(t *testing.T) {
	t.Parallel()
	up := Machine{Status: StatusUp, Since: t0}
	down := Machine{Status: StatusDown, Since: t0, Reason: "no_reply"}
	const ok, fail, timeout, errr = OutcomeOK, OutcomeFail, OutcomeTimeout, OutcomeError
	tests := []struct {
		name       string
		start      Machine
		outcomes   []string
		wantStatus string
		wantReason string
		// wantAt is the result index the last transition is stamped at (0 = none).
		wantAt int
	}{
		{"new check: first ok makes it up", NewMachine(t0), []string{ok}, StatusUp, "", 1},
		{"new check: fails confirm down at the first fail", NewMachine(t0), []string{fail, fail, fail}, StatusDown, "no_reply", 1},
		{"new check: two fails stay unknown", NewMachine(t0), []string{fail, fail}, StatusUnknown, "", 0},
		{"up: one lost result is not down", up, []string{ok, fail, ok}, StatusUp, "", 0},
		{"up: three fails are down, stamped at the first", up, []string{ok, fail, fail, fail}, StatusDown, "no_reply", 2},
		{"up: timeouts count like fails", up, []string{timeout, timeout, timeout}, StatusDown, "timeout", 1},
		{"up: a broken streak restarts", up, []string{fail, fail, ok, fail, fail}, StatusUp, "", 0},
		{"down: one ok is not enough", down, []string{ok}, StatusDown, "no_reply", 0},
		{"down: two oks recover, stamped at the first", down, []string{fail, ok, ok}, StatusUp, "", 2},
		{"up: errors never mean down", up, []string{errr, errr}, StatusUp, "", 0},
		{"up: three errors make it unknown", up, []string{errr, errr, errr}, StatusUnknown, ReasonProbeError, 3},
		{"down: three errors make it unknown, never up", down, []string{errr, errr, errr}, StatusUnknown, ReasonProbeError, 3},
		{"error neither breaks nor advances a fail streak", up, []string{fail, errr, fail, errr, fail}, StatusDown, "no_reply", 1},
		{"unknown after errors: first ok is up again", up, []string{errr, errr, errr, ok}, StatusUp, "", 4},
		{"unknown after errors: old fail streak is forgotten", up, []string{fail, fail, errr, errr, errr, fail}, StatusUnknown, ReasonProbeError, 5},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			m, trs := run(tt.start, tt.outcomes...)
			if m.Status != tt.wantStatus || m.Reason != tt.wantReason {
				t.Fatalf("state = %s/%q, want %s/%q (transitions %+v)", m.Status, m.Reason, tt.wantStatus, tt.wantReason, trs)
			}
			if tt.wantAt == 0 {
				if len(trs) != 0 {
					t.Fatalf("transitions = %+v, want none", trs)
				}
				return
			}
			last := trs[len(trs)-1]
			if !last.At.Equal(at(tt.wantAt)) || !m.Since.Equal(at(tt.wantAt)) {
				t.Fatalf("transition at %s (since %s), want result %d (%s)", last.At, m.Since, tt.wantAt, at(tt.wantAt))
			}
			if m.LastResultAt != at(len(tt.outcomes)) || m.LastOutcome != tt.outcomes[len(tt.outcomes)-1] {
				t.Fatalf("last result = %s %s", m.LastResultAt, m.LastOutcome)
			}
		})
	}
}

func TestMachine_TransitionNeverBeforePrevious(t *testing.T) {
	t.Parallel()
	// Became up at result 5; a fail streak that started at result 3 (before the
	// transition, impossible in order but possible with late data) is stamped at 5.
	m := Machine{Status: StatusUp, Since: at(5), FailStreak: 2, StreakStartedAt: at(3)}
	m, tr := m.Apply(obs(6, OutcomeFail), th)
	if tr == nil || !tr.At.Equal(at(5)) || m.Status != StatusDown {
		t.Fatalf("transition = %+v, want down at result 5", tr)
	}
}

func TestMachine_ThresholdsApplyFromNextResult(t *testing.T) {
	t.Parallel()
	m, _ := run(Machine{Status: StatusUp, Since: t0}, OutcomeFail, OutcomeFail)
	m, tr := m.Apply(obs(3, OutcomeFail), Thresholds{Fail: 5, Recover: 2})
	if tr != nil || m.Status != StatusUp {
		t.Fatalf("raised threshold: transition %+v, status %s; want still up", tr, m.Status)
	}
	m, tr = m.Apply(obs(4, OutcomeFail), Thresholds{Fail: 4, Recover: 2})
	if tr == nil || !tr.At.Equal(at(1)) {
		t.Fatalf("lowered threshold: transition %+v, want down stamped at result 1", tr)
	}
}

func TestMachine_Flapping(t *testing.T) {
	t.Parallel()
	m := NewMachine(t0)
	// up, down, up, down, up within 5 results x 3 = well inside 10 minutes.
	m, trs := run(m, OutcomeOK, OutcomeFail, OutcomeFail, OutcomeFail, OutcomeOK, OutcomeOK,
		OutcomeFail, OutcomeFail, OutcomeFail, OutcomeOK, OutcomeOK)
	if len(trs) != 5 || !m.Flapping {
		t.Fatalf("after %d transitions flapping = %v, want 5 and true", len(trs), m.Flapping)
	}
	if len(m.RecentTransitions) != 5 {
		t.Fatalf("recent transitions = %d, want 5", len(m.RecentTransitions))
	}
	// Still flapping 9 minutes after the last transition, cleared at 10.
	last := m.RecentTransitions[4]
	if m2, _ := m.Apply(Observation{At: last.Add(9 * time.Minute), Outcome: OutcomeOK}, th); !m2.Flapping {
		t.Fatal("flapping cleared before 10 quiet minutes")
	}
	m3, _ := m.Stale(last.Add(10*time.Minute), time.Hour, time.Time{})
	if m3.Flapping {
		t.Fatal("flapping still set after 10 quiet minutes")
	}
	// A sixth transition keeps only the last five.
	m4, _ := run(m3, OutcomeFail, OutcomeFail, OutcomeFail)
	if len(m4.RecentTransitions) != 5 {
		t.Fatalf("recent transitions = %d, want 5", len(m4.RecentTransitions))
	}
}

func TestMachine_SlowTransitionsAreNotFlapping(t *testing.T) {
	t.Parallel()
	m := Machine{Status: StatusUp, Since: t0}
	for i := range 6 {
		next := StatusDown
		if m.Status == StatusDown {
			next = StatusUp
		}
		tr := m.transition(next, "", t0.Add(time.Duration(i)*3*time.Minute))
		m = m.record(*tr)
	}
	if m.flapping(t0.Add(15 * time.Minute)) {
		t.Fatal("5 transitions over 12 minutes counted as flapping")
	}
}

func TestMachine_Stale(t *testing.T) {
	t.Parallel()
	interval := 10 * time.Second
	up := Machine{Status: StatusUp, Since: t0, LastResultAt: at(1), LastOutcome: OutcomeOK, OkStreak: 1}
	tests := []struct {
		name   string
		m      Machine
		now    time.Time
		ref    time.Time
		want   string
		wantAt time.Time
	}{
		{"fresh", up, at(4), time.Time{}, StatusUp, time.Time{}},
		{"3 intervals without a result", up, at(4).Add(time.Second), time.Time{}, StatusUnknown, at(2)},
		{"measured from the gap end", up, at(10), at(8), StatusUp, time.Time{}},
		{"stale after the gap end", up, at(12).Add(time.Second), at(8), StatusUnknown, at(9)},
		{"unknown stays unknown", NewMachine(t0), at(100), time.Time{}, StatusUnknown, time.Time{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			m, tr := tt.m.Stale(tt.now, interval, tt.ref)
			if m.Status != tt.want {
				t.Fatalf("status = %s, want %s", m.Status, tt.want)
			}
			if tt.wantAt.IsZero() != (tr == nil) {
				t.Fatalf("transition = %+v, want at %s", tr, tt.wantAt)
			}
			if tr != nil && (!tr.At.Equal(tt.wantAt) || tr.Reason != ReasonStale || m.OkStreak != 0) {
				t.Fatalf("transition = %+v, streak %d; want stale at %s", tr, m.OkStreak, tt.wantAt)
			}
		})
	}
}

func TestMachine_HoldAndDegrade(t *testing.T) {
	t.Parallel()
	down := Machine{Status: StatusDown, Since: t0, FailStreak: 3, Reason: "no_reply"}
	held := down.Hold(Observation{At: at(5), Outcome: OutcomeError, Reason: ReasonProbeDegraded})
	if held.Status != StatusDown || held.FailStreak != 3 || held.ErrorStreak != 0 || !held.LastResultAt.Equal(at(5)) {
		t.Fatalf("Hold = %+v; want state and counters unchanged, last result recorded", held)
	}
	opened := at(2)
	m, tr := held.Degrade(opened)
	if tr == nil || m.Status != StatusUnknown || m.Reason != ReasonProbeDegraded || !tr.At.Equal(opened) {
		t.Fatalf("Degrade = %+v, %+v; want unknown/probe_degraded at the opening", m, tr)
	}
	// An ok after the opening means the target answered: no degrade.
	gotOK := Machine{Status: StatusUp, Since: t0, LastResultAt: at(3), LastOutcome: OutcomeOK}
	if _, tr := gotOK.Degrade(opened); tr != nil {
		t.Fatalf("Degrade after a recent ok = %+v, want none", tr)
	}
	if _, tr := NewMachine(t0).Degrade(opened); tr != nil {
		t.Fatalf("Degrade of unknown = %+v, want none", tr)
	}
}

func TestDeviceStatus(t *testing.T) {
	t.Parallel()
	c := func(typ, status string, enabled bool) DeviceCheck {
		return DeviceCheck{Type: typ, Status: status, Enabled: enabled}
	}
	tests := []struct {
		name    string
		checks  []DeviceCheck
		want    string
		blocked bool
	}{
		{"no checks", nil, StatusUnknown, false},
		{"only disabled", []DeviceCheck{c(TypeTCP, StatusDown, false)}, StatusUnknown, false},
		{"all up", []DeviceCheck{c(TypeICMP, StatusUp, true), c(TypeTCP, StatusUp, true)}, StatusUp, false},
		{"one down", []DeviceCheck{c(TypeTCP, StatusUp, true), c(TypeTCP, StatusDown, true)}, StatusDown, false},
		{"unknown beats up", []DeviceCheck{c(TypeTCP, StatusUp, true), c(TypeTCP, StatusUnknown, true)}, StatusUnknown, false},
		{"down beats unknown", []DeviceCheck{c(TypeTCP, StatusUnknown, true), c(TypeTCP, StatusDown, true)}, StatusDown, false},
		{"icmp down alone is down", []DeviceCheck{c(TypeICMP, StatusDown, true)}, StatusDown, false},
		{"icmp down with tcp up is up and blocked", []DeviceCheck{c(TypeICMP, StatusDown, true), c(TypeTCP, StatusUp, true)}, StatusUp, true},
		{"icmp down with http up is up and blocked", []DeviceCheck{c(TypeICMP, StatusDown, true), c(TypeHTTP, StatusUp, true)}, StatusUp, true},
		{"http down is down", []DeviceCheck{c(TypeICMP, StatusUp, true), c(TypeHTTP, StatusDown, true)}, StatusDown, false},
		{"icmp down with a disabled tcp up is down", []DeviceCheck{c(TypeICMP, StatusDown, true), c(TypeTCP, StatusUp, false)}, StatusDown, false},
		{"disabled down check ignored", []DeviceCheck{c(TypeTCP, StatusUp, true), c(TypeICMP, StatusDown, false)}, StatusUp, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, blocked := DeviceStatus(tt.checks)
			if got != tt.want || blocked != tt.blocked {
				t.Fatalf("DeviceStatus = %s, %v; want %s, %v", got, blocked, tt.want, tt.blocked)
			}
		})
	}
}
