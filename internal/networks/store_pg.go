package networks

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

const columns = `id, name, description, created_at`

func scan(row pgx.Row) (Network, error) {
	var n Network
	err := row.Scan(&n.ID, &n.Name, &n.Description, &n.CreatedAt)
	n.CreatedAt = n.CreatedAt.UTC()
	return n, err
}

// Insert stores a new network.
func (s *PgStore) Insert(ctx context.Context, n Network) error {
	_, err := s.pool.Exec(ctx,
		`INSERT INTO networks (id, name, description, created_at) VALUES ($1, $2, $3, $4)`,
		n.ID, n.Name, n.Description, n.CreatedAt)
	if db.Constraint(err) == "networks_name_key" {
		return ErrNameConflict
	}
	if err != nil {
		return fmt.Errorf("insert network: %w", err)
	}
	return nil
}

// Get returns one network or ErrNotFound.
func (s *PgStore) Get(ctx context.Context, id uuid.UUID) (Network, error) {
	n, err := scan(s.pool.QueryRow(ctx, `SELECT `+columns+` FROM networks WHERE id = $1`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return Network{}, ErrNotFound
	}
	if err != nil {
		return Network{}, fmt.Errorf("get network: %w", err)
	}
	return n, nil
}

// List returns networks after the given id in id order.
func (s *PgStore) List(ctx context.Context, after uuid.UUID, limit int) ([]Network, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT `+columns+` FROM networks WHERE id > $1 ORDER BY id LIMIT $2`, after, limit)
	if err != nil {
		return nil, fmt.Errorf("list networks: %w", err)
	}
	out, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (Network, error) { return scan(r) })
	if err != nil {
		return nil, fmt.Errorf("list networks: %w", err)
	}
	return out, nil
}
