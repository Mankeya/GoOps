package auth

import (
	"context"
	"errors"
	"fmt"
	"time"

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

const userColumns = `id, email, password_hash, role, created_at`

func scanUser(row pgx.Row) (User, error) {
	var u User
	var hash string
	if err := row.Scan(&u.ID, &u.Email, &hash, &u.Role, &u.CreatedAt); err != nil {
		return User{}, err
	}
	u.PasswordHash = []byte(hash)
	u.CreatedAt = u.CreatedAt.UTC()
	return u, nil
}

// CreateFirstUser serializes concurrent bootstrap attempts with a table lock.
func (s *PgStore) CreateFirstUser(ctx context.Context, u User) error {
	return db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `LOCK TABLE users IN SHARE ROW EXCLUSIVE MODE`); err != nil {
			return fmt.Errorf("create first user: lock: %w", err)
		}
		var exists bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM users)`).Scan(&exists); err != nil {
			return fmt.Errorf("create first user: check: %w", err)
		}
		if exists {
			return ErrRegistrationClosed
		}
		_, err := tx.Exec(ctx,
			`INSERT INTO users (`+userColumns+`) VALUES ($1, $2, $3, $4, $5)`,
			u.ID, u.Email, string(u.PasswordHash), u.Role, u.CreatedAt)
		if err != nil {
			return fmt.Errorf("create first user: insert: %w", err)
		}
		return nil
	})
}

// GetUserByEmail returns the user with this (normalized) e-mail.
func (s *PgStore) GetUserByEmail(ctx context.Context, email string) (User, error) {
	return s.getUser(ctx, `SELECT `+userColumns+` FROM users WHERE email = $1`, email)
}

// GetUserByID returns the user with this id.
func (s *PgStore) GetUserByID(ctx context.Context, id uuid.UUID) (User, error) {
	return s.getUser(ctx, `SELECT `+userColumns+` FROM users WHERE id = $1`, id)
}

func (s *PgStore) getUser(ctx context.Context, query string, arg any) (User, error) {
	u, err := scanUser(s.pool.QueryRow(ctx, query, arg))
	if errors.Is(err, pgx.ErrNoRows) {
		return User{}, ErrNotFound
	}
	if err != nil {
		return User{}, fmt.Errorf("get user: %w", err)
	}
	return u, nil
}

// CreateRefreshToken stores a new refresh token (hash only).
func (s *PgStore) CreateRefreshToken(ctx context.Context, t RefreshToken) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO refresh_tokens (id, user_id, family_id, token_hash, expires_at, created_at)
		VALUES ($1, $2, $3, $4, $5, $6)`,
		t.ID, t.UserID, t.FamilyID, t.Hash, t.ExpiresAt, t.CreatedAt)
	if err != nil {
		return fmt.Errorf("create refresh token: %w", err)
	}
	return nil
}

const tokenColumns = `id, user_id, family_id, token_hash, expires_at, revoked_at, created_at`

func scanToken(row pgx.Row) (RefreshToken, error) {
	var t RefreshToken
	err := row.Scan(&t.ID, &t.UserID, &t.FamilyID, &t.Hash, &t.ExpiresAt, &t.RevokedAt, &t.CreatedAt)
	return t, err
}

// ConsumeRefreshToken revokes an active token in one statement, so two
// concurrent refreshes with the same token cannot both succeed.
func (s *PgStore) ConsumeRefreshToken(ctx context.Context, hash []byte, now time.Time) (RefreshToken, error) {
	t, err := scanToken(s.pool.QueryRow(ctx, `
		UPDATE refresh_tokens SET revoked_at = $2
		WHERE token_hash = $1 AND revoked_at IS NULL AND expires_at > $2
		RETURNING `+tokenColumns, hash, now))
	if err == nil {
		return t, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return RefreshToken{}, fmt.Errorf("consume refresh token: %w", err)
	}
	t, err = scanToken(s.pool.QueryRow(ctx, `SELECT `+tokenColumns+` FROM refresh_tokens WHERE token_hash = $1`, hash))
	if errors.Is(err, pgx.ErrNoRows) {
		return RefreshToken{}, ErrNotFound
	}
	if err != nil {
		return RefreshToken{}, fmt.Errorf("consume refresh token: lookup: %w", err)
	}
	return t, ErrTokenUnusable
}

// RevokeFamily revokes all active tokens of a family.
func (s *PgStore) RevokeFamily(ctx context.Context, familyID uuid.UUID, now time.Time) error {
	_, err := s.pool.Exec(ctx,
		`UPDATE refresh_tokens SET revoked_at = $2 WHERE family_id = $1 AND revoked_at IS NULL`, familyID, now)
	if err != nil {
		return fmt.Errorf("revoke token family: %w", err)
	}
	return nil
}
