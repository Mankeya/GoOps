package networks

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"

	"github.com/Mankeya/goops/internal/platform/audit"
	"github.com/Mankeya/goops/internal/platform/id"
	"github.com/Mankeya/goops/internal/platform/page"
	"github.com/Mankeya/goops/internal/platform/principal"
)

// Service holds the network rules. Every method authorizes first.
type Service struct {
	store   Store
	auditor Auditor
	now     func() time.Time
}

// NewService wires a service.
func NewService(store Store, auditor Auditor, now func() time.Time) *Service {
	return &Service{store: store, auditor: auditor, now: now}
}

// Create adds a network (admin).
func (s *Service) Create(ctx context.Context, in CreateInput) (Network, error) {
	p, err := principal.Authorize(ctx, principal.ActionWrite)
	if err != nil {
		return Network{}, err
	}
	in = in.Normalize()
	if err := in.Validate(); err != nil {
		return Network{}, err
	}
	n := Network{ID: id.New(), Name: in.Name, Description: in.Description, CreatedAt: s.now().UTC()}
	if err := s.store.Insert(ctx, n); err != nil {
		return Network{}, fmt.Errorf("create network: %w", err)
	}
	s.record(ctx, p, "network.create", n.ID)
	return n, nil
}

// Get returns one network.
func (s *Service) Get(ctx context.Context, networkID uuid.UUID) (Network, error) {
	if _, err := principal.Authorize(ctx, principal.ActionRead); err != nil {
		return Network{}, err
	}
	return s.store.Get(ctx, networkID)
}

// List returns one page of networks.
func (s *Service) List(ctx context.Context, req page.Request) (page.Page[Network], error) {
	if _, err := principal.Authorize(ctx, principal.ActionRead); err != nil {
		return page.Page[Network]{}, err
	}
	rows, err := s.store.List(ctx, req.After, req.Limit+1)
	if err != nil {
		return page.Page[Network]{}, err
	}
	return page.Build(rows, req.Limit, func(n Network) uuid.UUID { return n.ID }), nil
}

func (s *Service) record(ctx context.Context, p principal.Principal, action string, target uuid.UUID) {
	err := s.auditor.Record(ctx, audit.Event{
		ActorID: &p.UserID, Action: action, TargetType: "network", TargetID: target.String(),
		Result: audit.ResultSuccess, SourceIP: audit.SourceIP(ctx),
	})
	if err != nil {
		slog.ErrorContext(ctx, "audit write failed", "action", action, "error", err)
	}
}
