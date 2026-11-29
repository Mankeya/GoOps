package devices

import (
	"context"

	"github.com/google/uuid"

	"github.com/Mankeya/goops/internal/platform/audit"
)

// Store persists devices. Implemented by PgStore.
type Store interface {
	// Insert returns ErrHostConflict or ErrNetworkNotFound on constraint violations.
	Insert(ctx context.Context, d Device) error
	Get(ctx context.Context, id uuid.UUID) (Device, error)
	// List returns up to limit devices with id > after matching f, ordered by id.
	List(ctx context.Context, f ListFilter, after uuid.UUID, limit int) ([]Device, error)
	// Update replaces the editable columns of d.ID; ErrNotFound if it is gone.
	Update(ctx context.Context, d Device) error
	Delete(ctx context.Context, id uuid.UUID) error
}

// Auditor records admin actions.
type Auditor interface {
	Record(ctx context.Context, e audit.Event) error
}
