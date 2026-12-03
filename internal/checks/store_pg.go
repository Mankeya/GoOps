package checks

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Mankeya/goops/internal/platform/db"
)

// limitsLockKey is the transaction-level advisory lock that serializes check
// writes, so the cross-row limits (checks per device, total planned load) are
// checked and applied atomically. Value: "goopsck1" in ASCII.
const limitsLockKey int64 = 0x676f6f7073636b31

// PgStore is the PostgreSQL Store.
type PgStore struct {
	pool         *pgxpool.Pool
	maxPerDevice int
	maxLoad      float64 // planned results per second over enabled checks
}

// NewPgStore returns a PostgreSQL store with the ADR 0014/0017 limits.
func NewPgStore(pool *pgxpool.Pool) *PgStore {
	return &PgStore{pool: pool, maxPerDevice: MaxPerDevice, maxLoad: MaxResultsPerSecond}
}

const columns = `c.id, c.device_id, c.type, c.port, c.echoes, c.scheme, c.path, c.tls_verify, c.status_min, c.status_max,
	c.interval_seconds, c.timeout_seconds,
	c.fail_threshold, c.recover_threshold, c.enabled, c.created_at, c.updated_at,
	s.status, s.reason, s.since, s.last_result_at, s.last_outcome, s.last_latency_ms, s.flapping`

const fromChecks = ` FROM checks c JOIN check_state s ON s.check_id = c.id`

func scan(row pgx.Row) (Check, error) {
	var c Check
	var port, echoes, statusMin, statusMax *int
	var scheme, path *string
	var tlsVerify *bool
	err := row.Scan(&c.ID, &c.DeviceID, &c.Type, &port, &echoes, &scheme, &path, &tlsVerify, &statusMin, &statusMax,
		&c.IntervalSeconds, &c.TimeoutSeconds,
		&c.FailThreshold, &c.RecoverThreshold, &c.Enabled, &c.CreatedAt, &c.UpdatedAt,
		&c.State.Status, &c.State.Reason, &c.State.Since, &c.State.LastResultAt, &c.State.LastOutcome,
		&c.State.LatencyMs, &c.State.Flapping)
	if err != nil {
		return Check{}, err
	}
	if port != nil {
		c.Port = *port
	}
	if echoes != nil {
		c.Echoes = *echoes
	}
	if scheme != nil && path != nil && tlsVerify != nil && statusMin != nil && statusMax != nil {
		c.HTTP = HTTPSpec{Scheme: *scheme, Path: *path, TLSVerify: *tlsVerify, StatusMin: *statusMin, StatusMax: *statusMax}
	}
	c.CreatedAt, c.UpdatedAt, c.State.Since = c.CreatedAt.UTC(), c.UpdatedAt.UTC(), c.State.Since.UTC()
	if c.State.LastResultAt != nil {
		t := c.State.LastResultAt.UTC()
		c.State.LastResultAt = &t
	}
	return c, nil
}

// nullable maps the "zero means absent" fields to SQL NULL.
func nullable(v int) *int {
	if v == 0 {
		return nil
	}
	return &v
}

// httpArgs returns the http columns of c in table order: all NULL for other
// types (the checks_http_check constraint requires it).
func httpArgs(c Check) []any {
	if c.Type != TypeHTTP {
		return []any{nil, nil, nil, nil, nil}
	}
	h := c.HTTP
	return []any{h.Scheme, h.Path, h.TLSVerify, h.StatusMin, h.StatusMax}
}

func mapConstraint(err error) error {
	switch db.Constraint(err) {
	case "checks_device_id_type_port_path_key":
		return ErrDuplicate
	case "checks_device_id_fkey":
		return ErrDeviceNotFound
	}
	return err
}

// overLoad reports whether giving check id the load of c (0 when disabled)
// takes the planned total above the limit while increasing it. A change that
// lowers or keeps a check's load is never rejected, even above the limit.
// The arithmetic is exact (numeric), so 3,000 checks at 10 s fit exactly.
func (s *PgStore) overLoad(ctx context.Context, tx pgx.Tx, id uuid.UUID, c Check) (bool, error) {
	var over bool
	err := tx.QueryRow(ctx, `
		WITH load AS (
			SELECT coalesce(sum(1.0 / interval_seconds) FILTER (WHERE enabled AND id <> $1), 0) AS others,
			       coalesce(sum(1.0 / interval_seconds) FILTER (WHERE enabled AND id = $1), 0)  AS current,
			       CASE WHEN $2::boolean THEN 1.0 / $3::integer ELSE 0 END                     AS next
			FROM checks)
		SELECT others + next > $4::numeric AND next > current FROM load`,
		id, c.Enabled, c.IntervalSeconds, s.maxLoad).Scan(&over)
	if err != nil {
		return false, fmt.Errorf("check load: %w", err)
	}
	return over, nil
}

func lockLimits(ctx context.Context, tx pgx.Tx) error {
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock($1)`, limitsLockKey); err != nil {
		return fmt.Errorf("lock check limits: %w", err)
	}
	return nil
}

// Insert stores a new check and its initial unknown state.
func (s *PgStore) Insert(ctx context.Context, c Check) error {
	err := db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		if err := lockLimits(ctx, tx); err != nil {
			return err
		}
		var count int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM checks WHERE device_id = $1`, c.DeviceID).Scan(&count); err != nil {
			return fmt.Errorf("count checks: %w", err)
		}
		if count >= s.maxPerDevice {
			return ErrDeviceLimit
		}
		over, err := s.overLoad(ctx, tx, c.ID, c)
		if err != nil {
			return err
		}
		if over {
			return ErrCapacityExceeded
		}
		args := append([]any{c.ID, c.DeviceID, c.Type, nullable(c.Port), nullable(c.Echoes), c.IntervalSeconds,
			c.TimeoutSeconds, c.FailThreshold, c.RecoverThreshold, c.Enabled, c.CreatedAt, c.UpdatedAt}, httpArgs(c)...)
		if _, err := tx.Exec(ctx, `
			INSERT INTO checks (id, device_id, type, port, echoes, interval_seconds, timeout_seconds,
			                    fail_threshold, recover_threshold, enabled, created_at, updated_at,
			                    scheme, path, tls_verify, status_min, status_max)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17)`, args...); err != nil {
			return mapConstraint(err)
		}
		_, err = tx.Exec(ctx, `INSERT INTO check_state (check_id, status, since) VALUES ($1, $2, $3)`,
			c.ID, c.State.Status, c.State.Since)
		return err
	})
	if err != nil {
		return fmt.Errorf("insert check: %w", err)
	}
	return nil
}

// Get returns one check with its state or ErrNotFound.
func (s *PgStore) Get(ctx context.Context, id uuid.UUID) (Check, error) {
	c, err := scan(s.pool.QueryRow(ctx, `SELECT `+columns+fromChecks+` WHERE c.id = $1`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return Check{}, ErrNotFound
	}
	if err != nil {
		return Check{}, fmt.Errorf("get check: %w", err)
	}
	return c, nil
}

// ListByDevice returns one keyset page of a device's checks.
func (s *PgStore) ListByDevice(ctx context.Context, deviceID, after uuid.UUID, limit int) ([]Check, error) {
	rows, err := s.pool.Query(ctx, `SELECT `+columns+fromChecks+`
		WHERE c.device_id = $1 AND c.id > $2
		ORDER BY c.id
		LIMIT $3`, deviceID, after, limit)
	if err != nil {
		return nil, fmt.Errorf("list checks: %w", err)
	}
	out, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (Check, error) { return scan(r) })
	if err != nil {
		return nil, fmt.Errorf("list checks: %w", err)
	}
	return out, nil
}

// Update writes the editable columns. Type, device and state are not editable here.
func (s *PgStore) Update(ctx context.Context, c Check) error {
	err := db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		if err := lockLimits(ctx, tx); err != nil {
			return err
		}
		over, err := s.overLoad(ctx, tx, c.ID, c)
		if err != nil {
			return err
		}
		if over {
			return ErrCapacityExceeded
		}
		args := append([]any{c.ID, nullable(c.Port), nullable(c.Echoes), c.IntervalSeconds, c.TimeoutSeconds,
			c.FailThreshold, c.RecoverThreshold, c.Enabled, c.UpdatedAt}, httpArgs(c)...)
		tag, err := tx.Exec(ctx, `
			UPDATE checks
			SET port = $2, echoes = $3, interval_seconds = $4, timeout_seconds = $5,
			    fail_threshold = $6, recover_threshold = $7, enabled = $8, updated_at = $9,
			    scheme = $10, path = $11, tls_verify = $12, status_min = $13, status_max = $14
			WHERE id = $1`, args...)
		if err != nil {
			return mapConstraint(err)
		}
		if tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("update check: %w", err)
	}
	return nil
}

// Delete removes a check (its state follows by cascade) or returns ErrNotFound.
func (s *PgStore) Delete(ctx context.Context, id uuid.UUID) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM checks WHERE id = $1`, id)
	if err != nil {
		return fmt.Errorf("delete check: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}
