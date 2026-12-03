package checks

import (
	"context"
	"encoding/base64"
	"encoding/binary"
	"time"

	"github.com/google/uuid"

	"github.com/Mankeya/goops/internal/platform/principal"
	"github.com/Mankeya/goops/internal/platform/validation"
)

// History windows and page sizes (api/openapi.yaml).
const (
	DefaultResultsWindow = time.Hour
	MaxResultsWindow     = 48 * time.Hour
	DefaultRollupsWindow = 24 * time.Hour
	MaxRollupsWindow     = 31 * 24 * time.Hour
	DefaultResultsLimit  = 500
	MaxResultsLimit      = 1000
)

// Result is one stored probe run (check_results).
type Result struct {
	At         time.Time
	Outcome    string
	Reason     *string
	LatencyMs  *float64
	RTTMinMs   *float64
	RTTMaxMs   *float64
	JitterMs   *float64
	LossPct    *float64
	ResolvedIP *string
	DNSStale   bool
	// HTTPStatus and TLSCertExpiresAt are set for http results (ADR 0020).
	HTTPStatus       *int
	TLSCertExpiresAt *time.Time
}

// Rollup is one hour of results (check_results_hourly).
type Rollup struct {
	Bucket                 time.Time
	Results, OK, Fail      int
	Timeouts, Errors       int
	LatencyAvg, LatencyMin *float64
	LatencyMax, LossAvgPct *float64
}

// TransitionRecord is one stored state change (check_transitions).
type TransitionRecord struct {
	ID       uuid.UUID
	At       time.Time
	From, To string
	Reason   *string
}

// Window is a validated [From, To) time range.
type Window struct{ From, To time.Time }

// ParseWindow applies the defaults (to = now, from = to - def) and the
// maximum span; errors are field validation errors.
func ParseWindow(from, to *time.Time, now time.Time, def, maxSpan time.Duration) (Window, error) {
	w := Window{To: now}
	if to != nil {
		w.To = *to
	}
	w.From = w.To.Add(-def)
	if from != nil {
		w.From = *from
	}
	var errs validation.Errors
	switch {
	case !w.From.Before(w.To):
		errs.Add("from", "range.invalid", "from must be before to")
	case w.To.Sub(w.From) > maxSpan:
		errs.Add("from", "range.too_long", "the window is longer than "+maxSpan.String())
	}
	return Window{From: w.From.UTC(), To: w.To.UTC()}, errs.Err()
}

// HistoryCursor is the keyset position of a newest-first page: rows strictly
// older than (At, ID). Results use At only (unique per check).
type HistoryCursor struct {
	At time.Time
	ID uuid.UUID
}

// IsZero reports the first page.
func (c HistoryCursor) IsZero() bool { return c.At.IsZero() }

func (c HistoryCursor) encode() string {
	b := binary.BigEndian.AppendUint64(nil, uint64(c.At.UnixMicro())) //nolint:gosec // timestamps after 1970
	if c.ID != uuid.Nil {
		b = append(b, c.ID[:]...)
	}
	return base64.RawURLEncoding.EncodeToString(b)
}

// ParseHistoryPage validates limit (1..maxLimit, default def) and the
// opaque cursor of a previous page.
func ParseHistoryPage(limit *int, cursor *string, def, maxLimit int) (int, HistoryCursor, error) {
	n := def
	var errs validation.Errors
	if limit != nil {
		if *limit < 1 || *limit > maxLimit {
			errs.Add("limit", "limit.out_of_range", "limit is out of range")
		} else {
			n = *limit
		}
	}
	var c HistoryCursor
	if cursor != nil && *cursor != "" {
		b, err := base64.RawURLEncoding.DecodeString(*cursor)
		if err != nil || (len(b) != 8 && len(b) != 24) {
			errs.Add("cursor", "cursor.invalid", "cursor is not valid")
		} else {
			c.At = time.UnixMicro(int64(binary.BigEndian.Uint64(b[:8]))).UTC() //nolint:gosec // round-trips encode
			if len(b) == 24 {
				c.ID, _ = uuid.FromBytes(b[8:])
			}
		}
	}
	return n, c, errs.Err()
}

// HistoryPage is one page of newest-first rows.
type HistoryPage[T any] struct {
	Items      []T
	NextCursor *string
}

func buildPage[T any](rows []T, limit int, cursorOf func(T) HistoryCursor) HistoryPage[T] {
	p := HistoryPage[T]{Items: rows}
	if len(rows) > limit {
		p.Items = rows[:limit]
		c := cursorOf(p.Items[limit-1]).encode()
		p.NextCursor = &c
	}
	if p.Items == nil {
		p.Items = []T{}
	}
	return p
}

// Results returns raw results of a check in w, newest first; ErrNotFound
// for an unknown check.
func (s *Service) Results(ctx context.Context, checkID uuid.UUID, w Window, after HistoryCursor, limit int) (HistoryPage[Result], error) {
	if err := s.readable(ctx, checkID); err != nil {
		return HistoryPage[Result]{}, err
	}
	to := w.To
	if !after.IsZero() && after.At.Before(to) {
		to = after.At
	}
	rows, err := s.store.Results(ctx, checkID, w.From, to, limit+1)
	if err != nil {
		return HistoryPage[Result]{}, err
	}
	return buildPage(rows, limit, func(r Result) HistoryCursor { return HistoryCursor{At: r.At} }), nil
}

// Rollups returns the hourly rows of a check in w, oldest first.
func (s *Service) Rollups(ctx context.Context, checkID uuid.UUID, w Window) ([]Rollup, error) {
	if err := s.readable(ctx, checkID); err != nil {
		return nil, err
	}
	rows, err := s.store.Rollups(ctx, checkID, w.From, w.To)
	if rows == nil && err == nil {
		rows = []Rollup{}
	}
	return rows, err
}

// Transitions returns the state changes of a check, newest first.
func (s *Service) Transitions(ctx context.Context, checkID uuid.UUID, after HistoryCursor, limit int) (HistoryPage[TransitionRecord], error) {
	if err := s.readable(ctx, checkID); err != nil {
		return HistoryPage[TransitionRecord]{}, err
	}
	rows, err := s.store.Transitions(ctx, checkID, after, limit+1)
	if err != nil {
		return HistoryPage[TransitionRecord]{}, err
	}
	return buildPage(rows, limit, func(t TransitionRecord) HistoryCursor { return HistoryCursor{At: t.At, ID: t.ID} }), nil
}

// readable authorizes a read and reports ErrNotFound for an unknown check,
// so an empty history is never confused with a wrong id.
func (s *Service) readable(ctx context.Context, checkID uuid.UUID) error {
	if _, err := principal.Authorize(ctx, principal.ActionRead); err != nil {
		return err
	}
	_, err := s.store.Get(ctx, checkID)
	return err
}
