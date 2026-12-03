package checks

import (
	"context"
	"fmt"
	"log/slog"
	"net/netip"
	"time"

	"github.com/google/uuid"

	"github.com/Mankeya/goops/internal/platform/audit"
	"github.com/Mankeya/goops/internal/platform/id"
	"github.com/Mankeya/goops/internal/platform/page"
	"github.com/Mankeya/goops/internal/platform/principal"
)

// Service holds the check rules. Every method authorizes first.
type Service struct {
	store    Store
	devices  Devices
	policy   TargetPolicy
	auditor  Auditor
	notifier Notifier
	now      func() time.Time
}

// NewService wires a service. notifier may be nil.
func NewService(store Store, devices Devices, policy TargetPolicy, auditor Auditor, notifier Notifier, now func() time.Time) *Service {
	if notifier == nil {
		notifier = noNotifier{}
	}
	return &Service{store: store, devices: devices, policy: policy, auditor: auditor, notifier: notifier, now: now}
}

// Create adds a check to a device (admin). Interval and timeout default to
// the device's values; the state starts unknown.
func (s *Service) Create(ctx context.Context, deviceID uuid.UUID, in CreateInput) (Check, error) {
	p, err := principal.Authorize(ctx, principal.ActionWrite)
	if err != nil {
		return Check{}, err
	}
	d, err := s.devices.Lookup(ctx, deviceID)
	if err != nil {
		return Check{}, err
	}
	c := in.build(d)
	if err := c.validate(in.Port != nil, in.Echoes != nil); err != nil {
		return Check{}, err
	}
	if err := s.checkTarget(d); err != nil {
		return Check{}, err
	}
	now := s.now().UTC()
	c.ID, c.CreatedAt, c.UpdatedAt = id.New(), now, now
	c.State = State{Status: StatusUnknown, Since: now}
	if err := s.store.Insert(ctx, c); err != nil {
		return Check{}, fmt.Errorf("create check: %w", err)
	}
	s.record(ctx, p, "check.create", c.ID)
	s.notifier.ChecksChanged()
	return c, nil
}

// Get returns one check with its effective state.
func (s *Service) Get(ctx context.Context, checkID uuid.UUID) (Check, error) {
	if _, err := principal.Authorize(ctx, principal.ActionRead); err != nil {
		return Check{}, err
	}
	c, err := s.store.Get(ctx, checkID)
	if err != nil {
		return Check{}, err
	}
	c.State = c.Effective(s.now().UTC())
	return c, nil
}

// ListByDevice returns one page of a device's checks; ErrDeviceNotFound when
// the device does not exist, so an empty page always means "no checks".
func (s *Service) ListByDevice(ctx context.Context, deviceID uuid.UUID, req page.Request) (page.Page[Check], error) {
	if _, err := principal.Authorize(ctx, principal.ActionRead); err != nil {
		return page.Page[Check]{}, err
	}
	if _, err := s.devices.Lookup(ctx, deviceID); err != nil {
		return page.Page[Check]{}, err
	}
	rows, err := s.store.ListByDevice(ctx, deviceID, req.After, req.Limit+1)
	if err != nil {
		return page.Page[Check]{}, err
	}
	now := s.now().UTC()
	for i := range rows {
		rows[i].State = rows[i].Effective(now)
	}
	return page.Build(rows, req.Limit, func(c Check) uuid.UUID { return c.ID }), nil
}

// Update applies a partial update (admin) and validates the merged result.
// Threshold changes apply from the next result; the state is not touched.
func (s *Service) Update(ctx context.Context, checkID uuid.UUID, in UpdateInput) (Check, error) {
	p, err := principal.Authorize(ctx, principal.ActionWrite)
	if err != nil {
		return Check{}, err
	}
	cur, err := s.store.Get(ctx, checkID)
	if err != nil {
		return Check{}, err
	}
	c := in.apply(cur)
	if err := c.validate(in.Port != nil, in.Echoes != nil); err != nil {
		return Check{}, err
	}
	if in.Enabled != nil && *in.Enabled && !cur.Enabled {
		d, err := s.devices.Lookup(ctx, cur.DeviceID)
		if err != nil {
			return Check{}, err
		}
		if err := s.checkTarget(d); err != nil {
			return Check{}, err
		}
	}
	c.UpdatedAt = s.now().UTC()
	if err := s.store.Update(ctx, c); err != nil {
		return Check{}, fmt.Errorf("update check: %w", err)
	}
	s.record(ctx, p, "check.update", c.ID)
	s.notifier.ChecksChanged()
	c.State = c.Effective(c.UpdatedAt)
	return c, nil
}

// Delete removes a check and its state (admin).
func (s *Service) Delete(ctx context.Context, checkID uuid.UUID) error {
	p, err := principal.Authorize(ctx, principal.ActionWrite)
	if err != nil {
		return err
	}
	if err := s.store.Delete(ctx, checkID); err != nil {
		return err
	}
	s.record(ctx, p, "check.delete", checkID)
	s.notifier.ChecksChanged()
	return nil
}

// checkTarget rejects a device whose host is an IP literal the outbound policy
// denies. Hostnames are checked by the probe on every run, after resolution.
func (s *Service) checkTarget(d Device) error {
	if addr, err := netip.ParseAddr(d.Host); err == nil && !s.policy.Allowed(addr) {
		return ErrTargetDenied
	}
	return nil
}

func (s *Service) record(ctx context.Context, p principal.Principal, action string, target uuid.UUID) {
	err := s.auditor.Record(ctx, audit.Event{
		ActorID: &p.UserID, Action: action, TargetType: "check", TargetID: target.String(),
		Result: audit.ResultSuccess, SourceIP: audit.SourceIP(ctx),
	})
	if err != nil {
		slog.ErrorContext(ctx, "audit write failed", "action", action, "error", err)
	}
}
