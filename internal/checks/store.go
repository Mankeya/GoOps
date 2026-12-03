package checks

import (
	"context"
	"net/netip"
	"time"

	"github.com/google/uuid"

	"github.com/Mankeya/goops/internal/platform/audit"
)

// Store persists checks. Implemented by PgStore.
type Store interface {
	// Insert stores c with an initial unknown state. It enforces the device
	// and load limits together with the insert, so concurrent creates cannot
	// pass them together: ErrDeviceLimit, ErrCapacityExceeded, ErrDuplicate,
	// ErrDeviceNotFound.
	Insert(ctx context.Context, c Check) error
	// Get returns a check with its state, or ErrNotFound.
	Get(ctx context.Context, id uuid.UUID) (Check, error)
	// ListByDevice returns up to limit checks of a device with id > after, ordered by id.
	ListByDevice(ctx context.Context, deviceID, after uuid.UUID, limit int) ([]Check, error)
	// Update replaces the editable columns of c.ID under the load limit:
	// ErrNotFound, ErrCapacityExceeded, ErrDuplicate.
	Update(ctx context.Context, c Check) error
	// Delete removes a check and its state, or returns ErrNotFound.
	Delete(ctx context.Context, id uuid.UUID) error
	// Results returns up to limit results with from <= ts < to, newest first.
	Results(ctx context.Context, checkID uuid.UUID, from, to time.Time, limit int) ([]Result, error)
	// Rollups returns the hourly rows with from <= bucket < to, oldest first.
	Rollups(ctx context.Context, checkID uuid.UUID, from, to time.Time) ([]Rollup, error)
	// Transitions returns up to limit transitions older than after (all when
	// after is zero), newest first.
	Transitions(ctx context.Context, checkID uuid.UUID, after HistoryCursor, limit int) ([]TransitionRecord, error)
}

// Devices reads the device a check belongs to; ErrDeviceNotFound when it
// does not exist. Implemented in main over the devices module.
type Devices interface {
	Lookup(ctx context.Context, id uuid.UUID) (Device, error)
}

// TargetPolicy is the outbound policy of the probes (internal/engine/probe).
type TargetPolicy interface {
	Allowed(addr netip.Addr) bool
}

// Auditor records admin actions.
type Auditor interface {
	Record(ctx context.Context, e audit.Event) error
}

// Notifier is told after a check write commits, so the Monitor Engine
// reloads the configuration at once (ADR 0018). Implemented by the engine.
type Notifier interface {
	ChecksChanged()
}

// noNotifier is used when nothing listens.
type noNotifier struct{}

// ChecksChanged does nothing.
func (noNotifier) ChecksChanged() {}
