package devices

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Mankeya/goops/internal/platform/db"
)

// PgStore is the PostgreSQL Store.
type PgStore struct {
	pool *pgxpool.Pool
}

// NewPgStore returns a PostgreSQL store.
func NewPgStore(pool *pgxpool.Pool) *PgStore { return &PgStore{pool: pool} }

const columns = `id, network_id, name, host, type, group_name, method,
	interval_seconds, timeout_seconds, status, created_at, updated_at`

// readColumns adds what only the Monitor Engine writes.
const readColumns = columns + `, icmp_blocked`

func scan(row pgx.Row) (Device, error) {
	var d Device
	err := row.Scan(&d.ID, &d.NetworkID, &d.Name, &d.Host, &d.Type, &d.Group, &d.Method,
		&d.IntervalSeconds, &d.TimeoutSeconds, &d.Status, &d.CreatedAt, &d.UpdatedAt, &d.ICMPBlocked)
	d.CreatedAt, d.UpdatedAt = d.CreatedAt.UTC(), d.UpdatedAt.UTC()
	return d, err
}

func mapConstraint(err error) error {
	switch db.Constraint(err) {
	case "devices_network_id_host_key":
		return ErrHostConflict
	case "devices_network_id_fkey":
		return ErrNetworkNotFound
	}
	return err
}

// Insert stores a new device.
func (s *PgStore) Insert(ctx context.Context, d Device) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO devices (`+columns+`)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)`,
		d.ID, d.NetworkID, d.Name, d.Host, d.Type, d.Group, d.Method,
		d.IntervalSeconds, d.TimeoutSeconds, d.Status, d.CreatedAt, d.UpdatedAt)
	if err != nil {
		return fmt.Errorf("insert device: %w", mapConstraint(err))
	}
	return nil
}

// Get returns one device or ErrNotFound.
func (s *PgStore) Get(ctx context.Context, id uuid.UUID) (Device, error) {
	d, err := scan(s.pool.QueryRow(ctx, `SELECT `+readColumns+` FROM devices WHERE id = $1`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return Device{}, ErrNotFound
	}
	if err != nil {
		return Device{}, fmt.Errorf("get device: %w", err)
	}
	return d, nil
}

// List returns one keyset page of devices.
func (s *PgStore) List(ctx context.Context, f ListFilter, after uuid.UUID, limit int) ([]Device, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT `+readColumns+` FROM devices
		WHERE id > $1
		  AND ($2::uuid IS NULL OR network_id = $2)
		  AND ($3::text IS NULL OR group_name = $3)
		  AND ($4::text IS NULL OR status = $4)
		ORDER BY id
		LIMIT $5`, after, f.NetworkID, f.Group, f.Status, limit)
	if err != nil {
		return nil, fmt.Errorf("list devices: %w", err)
	}
	out, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (Device, error) { return scan(r) })
	if err != nil {
		return nil, fmt.Errorf("list devices: %w", err)
	}
	return out, nil
}

// Update writes the editable columns. Status is not editable here.
func (s *PgStore) Update(ctx context.Context, d Device) error {
	tag, err := s.pool.Exec(ctx, `
		UPDATE devices
		SET name = $2, host = $3, type = $4, group_name = $5, method = $6,
		    interval_seconds = $7, timeout_seconds = $8, updated_at = $9
		WHERE id = $1`,
		d.ID, d.Name, d.Host, d.Type, d.Group, d.Method, d.IntervalSeconds, d.TimeoutSeconds, d.UpdatedAt)
	if err != nil {
		return fmt.Errorf("update device: %w", mapConstraint(err))
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// Delete removes a device or returns ErrNotFound.
func (s *PgStore) Delete(ctx context.Context, id uuid.UUID) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM devices WHERE id = $1`, id)
	if err != nil {
		return fmt.Errorf("delete device: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}
