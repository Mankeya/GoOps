package networks

import (
	"context"

	"github.com/google/uuid"

	"github.com/Mankeya/goops/internal/platform/audit"
)

// Store persists networks. Implemented by PgStore.
type Store interface {
	Insert(ctx context.Context, n Network) error
	Get(ctx context.Context, id uuid.UUID) (Network, error)
	// List returns up to limit networks with id > after, ordered by id.
	List(ctx context.Context, after uuid.UUID, limit int) ([]Network, error)
}

// Auditor records admin actions.
type Auditor interface {
	Record(ctx context.Context, e audit.Event) error
}
