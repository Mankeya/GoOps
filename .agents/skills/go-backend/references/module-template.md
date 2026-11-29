# Module template

Every module has the same files, so an agent can navigate without listing directories.

```
internal/<module>/
  model.go        # entities, value types, input structs + Validate()
  errors.go       # sentinel/typed errors (optional, may live in model.go)
  service.go      # business rules; defines the Store interface it needs
  store_pg.go     # PostgreSQL implementation of Store (SQL lives here)
  http.go         # handlers + route registration (decode -> service -> encode)
  module.go       # New(deps) + Register(mux): wiring entry point
  service_test.go # table-driven tests with a fake Store
  store_pg_test.go# integration tests (build tag: integration)
```

Illustrative skeleton (not copy-paste ready: types are placeholders).

```go
package devices

import (
	"context"
	"errors"
	"fmt"
	"time"
)

var ErrNotFound = errors.New("device not found")

// Store is defined by the consumer (this service), not by the implementation.
type Store interface {
	Insert(ctx context.Context, d Device) error
	Get(ctx context.Context, id string) (Device, error)
}

type Service struct {
	store Store
	now   func() time.Time
}

func NewService(store Store, now func() time.Time) *Service {
	return &Service{store: store, now: now}
}

func (s *Service) Create(ctx context.Context, in CreateInput) (Device, error) {
	if err := in.Validate(); err != nil {
		return Device{}, fmt.Errorf("create device: %w", err)
	}
	d := Device{ID: newID(), Name: in.Name, CreatedAt: s.now()}
	if err := s.store.Insert(ctx, d); err != nil {
		return Device{}, fmt.Errorf("create device: %w", err)
	}
	return d, nil
}
```

## Test pattern
```go
func TestServiceCreate(t *testing.T) {
	tests := []struct {
		name    string
		in      CreateInput
		wantErr error
	}{
		{"valid", CreateInput{Name: "core-sw-01"}, nil},
		{"empty name", CreateInput{}, ErrInvalid},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			svc := NewService(&fakeStore{}, fixedClock)
			_, err := svc.Create(context.Background(), tc.in)
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("got %v, want %v", err, tc.wantErr)
			}
		})
	}
}
```

## Rules of thumb
- `http.go` maps errors: `errors.Is(err, ErrNotFound)` -> 404 problem response; unknown -> 500 + log.
- New module checklist: files above, route registration, migration, OpenAPI paths, tests, entry in the profile's module list.
