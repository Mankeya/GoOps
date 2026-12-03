package engine

import (
	"context"
	"fmt"
	"net/netip"
	"strings"
	"sync/atomic"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Mankeya/goops/internal/checks"
	"github.com/Mankeya/goops/internal/platform/db"
	"github.com/Mankeya/goops/internal/platform/id"
)

// leaderLockKey is the session advisory lock of the active engine. It
// includes the schema, so isolated test schemas do not contend.
const leaderLockKey = `hashtextextended('goops.engine.' || current_schema(), 0)`

// PgStore is the PostgreSQL Store.
type PgStore struct {
	pool *pgxpool.Pool
}

// NewPgStore returns the engine store.
func NewPgStore(pool *pgxpool.Pool) *PgStore { return &PgStore{pool: pool} }

// Load reads every check with its device host and state, and every device,
// from one consistent snapshot.
func (s *PgStore) Load(ctx context.Context) (Snapshot, error) {
	var snap Snapshot
	err := pgx.BeginTxFunc(ctx, s.pool, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `
			SELECT c.id, c.device_id, c.type, c.port, c.echoes, c.scheme, c.path, c.tls_verify, c.status_min,
			       c.status_max, c.interval_seconds, c.timeout_seconds,
			       c.fail_threshold, c.recover_threshold, c.enabled, d.host,
			       s.status, s.reason, s.since, s.fail_streak, s.ok_streak, s.error_streak, s.streak_started_at,
			       s.last_result_at, s.last_outcome, s.last_latency_ms, s.resolved_ip, s.resolved_at,
			       s.flapping, s.recent_transitions
			FROM checks c
			JOIN devices d ON d.id = c.device_id
			JOIN check_state s ON s.check_id = c.id`)
		if err != nil {
			return err
		}
		snap.Checks, err = pgx.CollectRows(rows, scanCheck)
		if err != nil {
			return err
		}
		rows, err = tx.Query(ctx, `SELECT id, status, icmp_blocked FROM devices`)
		if err != nil {
			return err
		}
		snap.Devices, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (DeviceRow, error) {
			var d DeviceRow
			return d, r.Scan(&d.ID, &d.Status, &d.ICMPBlocked)
		})
		return err
	})
	if err != nil {
		return Snapshot{}, fmt.Errorf("engine: load: %w", err)
	}
	return snap, nil
}

func scanCheck(r pgx.CollectableRow) (CheckConfig, error) {
	var (
		c                                  CheckConfig
		port, echoes, statusMin, statusMax *int
		scheme, path                       *string
		tlsVerify                          *bool
		interval, timeout                  int
		reason, lastOutcome                *string
		streakStart, lastResult, resolved  *time.Time
		ip                                 *netip.Addr
		m                                  = &c.State
	)
	err := r.Scan(&c.ID, &c.DeviceID, &c.Type, &port, &echoes, &scheme, &path, &tlsVerify, &statusMin, &statusMax,
		&interval, &timeout,
		&c.Thresholds.Fail, &c.Thresholds.Recover, &c.Enabled, &c.Host,
		&m.Status, &reason, &m.Since, &m.FailStreak, &m.OkStreak, &m.ErrorStreak, &streakStart,
		&lastResult, &lastOutcome, &m.LastLatencyMs, &ip, &resolved, &m.Flapping, &m.RecentTransitions)
	if err != nil {
		return CheckConfig{}, err
	}
	c.Port, c.Echoes = deref(port), deref(echoes)
	c.HTTP = checks.HTTPSpec{
		Scheme: deref(scheme), Path: deref(path), TLSVerify: deref(tlsVerify),
		StatusMin: deref(statusMin), StatusMax: deref(statusMax),
	}
	c.Interval, c.Timeout = time.Duration(interval)*time.Second, time.Duration(timeout)*time.Second
	m.Reason, m.LastOutcome = deref(reason), deref(lastOutcome)
	m.Since = m.Since.UTC()
	m.StreakStartedAt, m.LastResultAt, m.ResolvedAt = utc(streakStart), utc(lastResult), utc(resolved)
	if ip != nil {
		m.ResolvedIP = *ip
	}
	for i, t := range m.RecentTransitions {
		m.RecentTransitions[i] = t.UTC()
	}
	return c, nil
}

func deref[T any](p *T) T {
	var zero T
	if p == nil {
		return zero
	}
	return *p
}

func utc(t *time.Time) time.Time {
	if t == nil {
		return time.Time{}
	}
	return t.UTC()
}

// Lead takes the leader lock on a dedicated connection, bumps the epoch and
// records the gap since the previous leader stopped (or last beat, after a
// crash).
func (s *PgStore) Lead(ctx context.Context, holder string, now time.Time) (Lease, error) {
	conn, err := s.pool.Acquire(ctx)
	if err != nil {
		return nil, fmt.Errorf("engine: acquire: %w", err)
	}
	var locked bool
	if err := conn.QueryRow(ctx, `SELECT pg_try_advisory_lock(`+leaderLockKey+`)`).Scan(&locked); err != nil {
		conn.Release()
		return nil, fmt.Errorf("engine: lock: %w", err)
	}
	if !locked {
		conn.Release()
		return nil, ErrNotLeader
	}
	l := &pgLease{pool: s.pool, conn: conn}
	err = pgx.BeginFunc(ctx, conn, func(tx pgx.Tx) error {
		var beat, stopped *time.Time
		err := tx.QueryRow(ctx, `
			WITH prev AS (SELECT heartbeat_at, stopped_at FROM engine_lease WHERE id = 1 FOR UPDATE)
			UPDATE engine_lease l
			SET epoch = l.epoch + 1, holder = $1, started_at = $2, heartbeat_at = $2, stopped_at = NULL
			FROM prev WHERE l.id = 1
			RETURNING l.epoch, prev.heartbeat_at, prev.stopped_at`, holder, now).Scan(&l.epoch, &beat, &stopped)
		if err != nil {
			return err
		}
		gapStart := beat
		if stopped != nil {
			gapStart = stopped
		}
		if gapStart == nil || !gapStart.Before(now) {
			return nil
		}
		_, err = tx.Exec(ctx, `INSERT INTO engine_gaps (id, started_at, ended_at) VALUES ($1, $2, $3)`, id.New(), *gapStart, now)
		return err
	})
	if err != nil {
		l.Release(context.WithoutCancel(ctx), now, false)
		return nil, fmt.Errorf("engine: start lease: %w", err)
	}
	return l, nil
}

// pgLease holds the leader lock on its dedicated connection.
type pgLease struct {
	pool  *pgxpool.Pool
	conn  *pgxpool.Conn
	epoch int64
	// released is set by Release; the connection is back in the pool then.
	released atomic.Bool
}

// Epoch returns the fencing epoch of this lease.
func (l *pgLease) Epoch() int64 { return l.epoch }

// Heartbeat updates heartbeat_at on the lock connection; a newer epoch is ErrFenced.
func (l *pgLease) Heartbeat(ctx context.Context, now time.Time) error {
	if l.released.Load() {
		return ErrFenced
	}
	tag, err := l.conn.Exec(ctx, `UPDATE engine_lease SET heartbeat_at = $1 WHERE id = 1 AND epoch = $2`, now, l.epoch)
	if err != nil {
		return fmt.Errorf("engine: heartbeat: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrFenced
	}
	return nil
}

// Release records a graceful stop (stopped) and frees the lock. If the
// connection is broken the lock is already gone with the session.
func (l *pgLease) Release(ctx context.Context, now time.Time, stopped bool) {
	if l.released.Swap(true) {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if stopped {
		_, _ = l.conn.Exec(ctx, `UPDATE engine_lease SET stopped_at = $1 WHERE id = 1 AND epoch = $2`, now, l.epoch)
	}
	if _, err := l.conn.Exec(ctx, `SELECT pg_advisory_unlock(`+leaderLockKey+`)`); err != nil {
		// Never return a connection that may still hold the lock to the pool.
		_ = l.conn.Conn().Close(ctx)
	}
	l.conn.Release()
}

// Write stores a batch in one transaction, after checking that no newer
// leader took over (the FOR SHARE row lock also makes a takeover wait for
// this transaction).
func (l *pgLease) Write(ctx context.Context, b Batch) error {
	return db.InTx(ctx, l.pool, func(tx pgx.Tx) error {
		var epoch int64
		if err := tx.QueryRow(ctx, `SELECT epoch FROM engine_lease WHERE id = 1 FOR SHARE`).Scan(&epoch); err != nil {
			return fmt.Errorf("engine: fence: %w", err)
		}
		if epoch != l.epoch {
			return ErrFenced
		}
		for _, step := range []func(context.Context, pgx.Tx, Batch) error{
			copyResults, updateStates, insertTransitions, updateDevices,
		} {
			if err := step(ctx, tx, b); err != nil {
				return err
			}
		}
		return nil
	})
}

func copyResults(ctx context.Context, tx pgx.Tx, b Batch) error {
	if len(b.Results) == 0 {
		return nil
	}
	rows := make([][]any, len(b.Results))
	for i, r := range b.Results {
		var addr any
		if r.Address.IsValid() {
			addr = r.Address
		}
		rows[i] = []any{r.CheckID, r.At, r.Outcome, nullString(r.Reason), r.LatencyMs, r.RTTMinMs, r.RTTMaxMs,
			r.JitterMs, r.LossPct, addr, r.Resolution == ResolvedStale, r.HTTPStatus, r.TLSCertExpiresAt}
	}
	_, err := tx.CopyFrom(ctx, pgx.Identifier{"check_results"}, []string{
		"check_id", "ts", "outcome", "reason", "latency_ms", "rtt_min_ms", "rtt_max_ms",
		"jitter_ms", "loss_pct", "resolved_ip", "dns_stale", "http_status", "tls_cert_expires_at"}, pgx.CopyFromRows(rows))
	if err != nil {
		return fmt.Errorf("engine: copy results: %w", err)
	}
	return nil
}

func updateStates(ctx context.Context, tx pgx.Tx, b Batch) error {
	if len(b.States) == 0 {
		return nil
	}
	n := len(b.States)
	var (
		ids                      = make([]uuid.UUID, n)
		status, reason, outcome  = make([]string, n), make([]*string, n), make([]*string, n)
		since                    = make([]time.Time, n)
		fails, oks, errs         = make([]int, n), make([]int, n), make([]int, n)
		streak, last, resolvedAt = make([]*time.Time, n), make([]*time.Time, n), make([]*time.Time, n)
		latency                  = make([]*float64, n)
		ips, recent              = make([]*string, n), make([]string, n)
		flapping                 = make([]bool, n)
	)
	for i, row := range b.States {
		m := row.State
		ids[i], status[i], reason[i], outcome[i] = row.CheckID, m.Status, nullString(m.Reason), nullString(m.LastOutcome)
		since[i], fails[i], oks[i], errs[i] = m.Since, m.FailStreak, m.OkStreak, m.ErrorStreak
		streak[i], last[i], resolvedAt[i] = nullTime(m.StreakStartedAt), nullTime(m.LastResultAt), nullTime(m.ResolvedAt)
		latency[i], flapping[i], recent[i] = m.LastLatencyMs, m.Flapping, timeArray(m.RecentTransitions)
		if m.ResolvedIP.IsValid() {
			s := m.ResolvedIP.String()
			ips[i] = &s
		}
	}
	_, err := tx.Exec(ctx, `
		UPDATE check_state s SET
		    status = u.status, reason = u.reason, since = u.since,
		    fail_streak = u.fails, ok_streak = u.oks, error_streak = u.errs, streak_started_at = u.streak,
		    last_result_at = u.last, last_outcome = u.outcome, last_latency_ms = u.latency,
		    resolved_ip = u.ip::inet, resolved_at = u.resolved_at, flapping = u.flapping,
		    recent_transitions = u.recent::timestamptz[]
		FROM unnest($1::uuid[], $2::text[], $3::text[], $4::timestamptz[], $5::int[], $6::int[], $7::int[],
		            $8::timestamptz[], $9::timestamptz[], $10::text[], $11::float8[], $12::text[],
		            $13::timestamptz[], $14::bool[], $15::text[])
		     AS u(id, status, reason, since, fails, oks, errs, streak, last, outcome, latency, ip,
		          resolved_at, flapping, recent)
		WHERE s.check_id = u.id`,
		ids, status, reason, since, fails, oks, errs, streak, last, outcome, latency, ips, resolvedAt, flapping, recent)
	if err != nil {
		return fmt.Errorf("engine: update states: %w", err)
	}
	return nil
}

func insertTransitions(ctx context.Context, tx pgx.Tx, b Batch) error {
	if len(b.Transitions) > 0 {
		n := len(b.Transitions)
		ids, checkIDs, at := make([]uuid.UUID, n), make([]uuid.UUID, n), make([]time.Time, n)
		from, to, reason := make([]string, n), make([]string, n), make([]*string, n)
		for i, t := range b.Transitions {
			ids[i], checkIDs[i], at[i], from[i], to[i], reason[i] = id.New(), t.CheckID, t.At, t.From, t.To, nullString(t.Reason)
		}
		// A check deleted while its batch was pending has nothing to log.
		_, err := tx.Exec(ctx, `
			INSERT INTO check_transitions (id, check_id, at, from_status, to_status, reason)
			SELECT u.id, u.check_id, u.at, u.f, u.t, u.r
			FROM unnest($1::uuid[], $2::uuid[], $3::timestamptz[], $4::text[], $5::text[], $6::text[]) AS u(id, check_id, at, f, t, r)
			WHERE EXISTS (SELECT 1 FROM checks c WHERE c.id = u.check_id)`, ids, checkIDs, at, from, to, reason)
		if err != nil {
			return fmt.Errorf("engine: insert check transitions: %w", err)
		}
	}
	var ids, devIDs []uuid.UUID
	var at []time.Time
	var from, to []string
	for _, d := range b.Devices {
		if t := d.Transition; t != nil {
			ids, devIDs, at = append(ids, id.New()), append(devIDs, d.DeviceID), append(at, t.At)
			from, to = append(from, t.From), append(to, t.To)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	_, err := tx.Exec(ctx, `
		INSERT INTO device_transitions (id, device_id, at, from_status, to_status)
		SELECT u.id, u.device_id, u.at, u.f, u.t
		FROM unnest($1::uuid[], $2::uuid[], $3::timestamptz[], $4::text[], $5::text[]) AS u(id, device_id, at, f, t)
		WHERE EXISTS (SELECT 1 FROM devices d WHERE d.id = u.device_id)`, ids, devIDs, at, from, to)
	if err != nil {
		return fmt.Errorf("engine: insert device transitions: %w", err)
	}
	return nil
}

// updateDevices writes the last status of each changed device, only where it differs.
func updateDevices(ctx context.Context, tx pgx.Tx, b Batch) error {
	last := map[uuid.UUID]DeviceChange{}
	var order []uuid.UUID
	for _, d := range b.Devices {
		if _, ok := last[d.DeviceID]; !ok {
			order = append(order, d.DeviceID)
		}
		last[d.DeviceID] = d
	}
	if len(order) == 0 {
		return nil
	}
	status, blocked := make([]string, len(order)), make([]bool, len(order))
	for i, id := range order {
		status[i], blocked[i] = last[id].Status, last[id].ICMPBlocked
	}
	_, err := tx.Exec(ctx, `
		UPDATE devices d SET status = u.s, icmp_blocked = u.b
		FROM unnest($1::uuid[], $2::text[], $3::bool[]) AS u(id, s, b)
		WHERE d.id = u.id AND (d.status <> u.s OR d.icmp_blocked <> u.b)`, order, status, blocked)
	if err != nil {
		return fmt.Errorf("engine: update devices: %w", err)
	}
	return nil
}

func nullString(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func nullTime(t time.Time) *time.Time {
	if t.IsZero() {
		return nil
	}
	return &t
}

// timeArray renders times as a PostgreSQL array literal, cast to timestamptz[] in SQL
// (unnest cannot take an array of variable-length arrays).
func timeArray(ts []time.Time) string {
	parts := make([]string, len(ts))
	for i, t := range ts {
		parts[i] = `"` + t.UTC().Format(time.RFC3339Nano) + `"`
	}
	return "{" + strings.Join(parts, ",") + "}"
}
