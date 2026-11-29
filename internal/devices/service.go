package devices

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

// Service holds the device rules. Every method authorizes first.
type Service struct {
	store   Store
	auditor Auditor
	now     func() time.Time
}

// NewService wires a service.
func NewService(store Store, auditor Auditor, now func() time.Time) *Service {
	return &Service{store: store, auditor: auditor, now: now}
}

// Create registers a device (admin). Status starts as unknown.
func (s *Service) Create(ctx context.Context, in CreateInput) (Device, error) {
	p, err := principal.Authorize(ctx, principal.ActionWrite)
	if err != nil {
		return Device{}, err
	}
	now := s.now().UTC()
	d := Device{
		ID: id.New(), NetworkID: in.NetworkID, Name: in.Name, Host: in.Host, Type: in.Type,
		Group: in.Group, Method: in.Method, IntervalSeconds: DefaultIntervalSeconds,
		TimeoutSeconds: DefaultTimeoutSeconds, Status: StatusUnknown, CreatedAt: now, UpdatedAt: now,
	}
	if in.IntervalSeconds != nil {
		d.IntervalSeconds = *in.IntervalSeconds
	}
	if in.TimeoutSeconds != nil {
		d.TimeoutSeconds = *in.TimeoutSeconds
	}
	if err := d.normalize(); err != nil {
		return Device{}, err
	}
	if err := s.store.Insert(ctx, d); err != nil {
		return Device{}, fmt.Errorf("create device: %w", err)
	}
	s.record(ctx, p, "device.create", d.ID)
	return d, nil
}

// Get returns one device.
func (s *Service) Get(ctx context.Context, deviceID uuid.UUID) (Device, error) {
	if _, err := principal.Authorize(ctx, principal.ActionRead); err != nil {
		return Device{}, err
	}
	return s.store.Get(ctx, deviceID)
}

// List returns one page of devices.
func (s *Service) List(ctx context.Context, f ListFilter, req page.Request) (page.Page[Device], error) {
	if _, err := principal.Authorize(ctx, principal.ActionRead); err != nil {
		return page.Page[Device]{}, err
	}
	rows, err := s.store.List(ctx, f, req.After, req.Limit+1)
	if err != nil {
		return page.Page[Device]{}, err
	}
	return page.Build(rows, req.Limit, func(d Device) uuid.UUID { return d.ID }), nil
}

// Update applies a partial update (admin) and validates the merged result.
func (s *Service) Update(ctx context.Context, deviceID uuid.UUID, in UpdateInput) (Device, error) {
	p, err := principal.Authorize(ctx, principal.ActionWrite)
	if err != nil {
		return Device{}, err
	}
	cur, err := s.store.Get(ctx, deviceID)
	if err != nil {
		return Device{}, err
	}
	d := in.apply(cur)
	if err := d.normalize(); err != nil {
		return Device{}, err
	}
	d.UpdatedAt = s.now().UTC()
	if err := s.store.Update(ctx, d); err != nil {
		return Device{}, fmt.Errorf("update device: %w", err)
	}
	s.record(ctx, p, "device.update", d.ID)
	return d, nil
}

// Delete removes a device (admin).
func (s *Service) Delete(ctx context.Context, deviceID uuid.UUID) error {
	p, err := principal.Authorize(ctx, principal.ActionWrite)
	if err != nil {
		return err
	}
	if err := s.store.Delete(ctx, deviceID); err != nil {
		return err
	}
	s.record(ctx, p, "device.delete", deviceID)
	return nil
}

func (s *Service) record(ctx context.Context, p principal.Principal, action string, target uuid.UUID) {
	err := s.auditor.Record(ctx, audit.Event{
		ActorID: &p.UserID, Action: action, TargetType: "device", TargetID: target.String(),
		Result: audit.ResultSuccess, SourceIP: audit.SourceIP(ctx),
	})
	if err != nil {
		slog.ErrorContext(ctx, "audit write failed", "action", action, "error", err)
	}
}
