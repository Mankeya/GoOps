package checks

import (
	"bytes"
	"context"
	"errors"
	"net/netip"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Mankeya/goops/internal/platform/audit"
	"github.com/Mankeya/goops/internal/platform/page"
	"github.com/Mankeya/goops/internal/platform/principal"
	"github.com/Mankeya/goops/internal/platform/validation"
)

// fakeStore is an in-memory Store with the table's uniqueness and the
// per-device limit; the load limit is covered by the PostgreSQL store tests.
type fakeStore struct {
	mu      sync.Mutex
	checks  map[uuid.UUID]Check
	results []Result // returned by Results as is
}

func newFakeStore() *fakeStore { return &fakeStore{checks: map[uuid.UUID]Check{}} }

func (f *fakeStore) duplicate(c Check) bool {
	for _, o := range f.checks {
		if o.ID != c.ID && o.DeviceID == c.DeviceID && o.Type == c.Type && o.Port == c.Port && o.HTTP.Path == c.HTTP.Path {
			return true
		}
	}
	return false
}

func (f *fakeStore) Insert(_ context.Context, c Check) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	n := 0
	for _, o := range f.checks {
		if o.DeviceID == c.DeviceID {
			n++
		}
	}
	if n >= MaxPerDevice {
		return ErrDeviceLimit
	}
	if f.duplicate(c) {
		return ErrDuplicate
	}
	f.checks[c.ID] = c
	return nil
}

func (f *fakeStore) Get(_ context.Context, id uuid.UUID) (Check, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	c, ok := f.checks[id]
	if !ok {
		return Check{}, ErrNotFound
	}
	return c, nil
}

func (f *fakeStore) ListByDevice(_ context.Context, deviceID, after uuid.UUID, limit int) ([]Check, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []Check
	for _, c := range f.checks {
		if c.DeviceID == deviceID && bytes.Compare(c.ID[:], after[:]) > 0 {
			out = append(out, c)
		}
	}
	slices.SortFunc(out, func(a, b Check) int { return bytes.Compare(a.ID[:], b.ID[:]) })
	if len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

func (f *fakeStore) Update(_ context.Context, c Check) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	cur, ok := f.checks[c.ID]
	if !ok {
		return ErrNotFound
	}
	if f.duplicate(c) {
		return ErrDuplicate
	}
	c.State, c.CreatedAt = cur.State, cur.CreatedAt
	f.checks[c.ID] = c
	return nil
}

func (f *fakeStore) Results(context.Context, uuid.UUID, time.Time, time.Time, int) ([]Result, error) {
	return f.results, nil
}

func (f *fakeStore) Rollups(context.Context, uuid.UUID, time.Time, time.Time) ([]Rollup, error) {
	return nil, nil
}

func (f *fakeStore) Transitions(context.Context, uuid.UUID, HistoryCursor, int) ([]TransitionRecord, error) {
	return nil, nil
}

func (f *fakeStore) Delete(_ context.Context, id uuid.UUID) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, ok := f.checks[id]; !ok {
		return ErrNotFound
	}
	delete(f.checks, id)
	return nil
}

type fakeDevices map[uuid.UUID]Device

func (f fakeDevices) Lookup(_ context.Context, id uuid.UUID) (Device, error) {
	d, ok := f[id]
	if !ok {
		return Device{}, ErrDeviceNotFound
	}
	return d, nil
}

// denyPolicy denies exactly the listed addresses.
type denyPolicy []netip.Addr

func (p denyPolicy) Allowed(a netip.Addr) bool { return !slices.Contains(p, a) }

type fakeAuditor struct {
	mu     sync.Mutex
	events []audit.Event
}

func (a *fakeAuditor) Record(_ context.Context, e audit.Event) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.events = append(a.events, e)
	return nil
}

func (a *fakeAuditor) actions() []string {
	a.mu.Lock()
	defer a.mu.Unlock()
	out := make([]string, len(a.events))
	for i, e := range a.events {
		out[i] = e.Action
	}
	return out
}

var (
	fixedNow     = time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	deniedDevice = Device{ID: uuid.MustParse("00000000-0000-7000-8000-0000000000d2"), Host: "169.254.169.254", IntervalSeconds: 60, TimeoutSeconds: 5}
	namedDevice  = Device{ID: uuid.MustParse("00000000-0000-7000-8000-0000000000d3"), Host: "core.example.net", IntervalSeconds: 30, TimeoutSeconds: 3}
)

func newService() (*Service, *fakeStore, *fakeAuditor) {
	st, au := newFakeStore(), &fakeAuditor{}
	devs := fakeDevices{testDevice.ID: testDevice, deniedDevice.ID: deniedDevice, namedDevice.ID: namedDevice}
	policy := denyPolicy{netip.MustParseAddr(deniedDevice.Host)}
	return NewService(st, devs, policy, au, nil, func() time.Time { return fixedNow }), st, au
}

func as(role principal.Role) context.Context {
	return principal.With(context.Background(), principal.Principal{UserID: uuid.New(), Role: role})
}

func ptr[T any](v T) *T { return &v }

func codesOf(err error) []string {
	var errs validation.Errors
	if !errors.As(err, &errs) {
		return nil
	}
	out := make([]string, len(errs))
	for i, e := range errs {
		out[i] = e.Field + "=" + e.Code
	}
	return out
}

func TestService_Create(t *testing.T) {
	t.Parallel()
	svc, st, au := newService()
	admin := as(principal.RoleAdmin)

	c, err := svc.Create(admin, namedDevice.ID, CreateInput{Type: TypeTCP, Port: ptr(443)})
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	if c.IntervalSeconds != 30 || c.TimeoutSeconds != 3 {
		t.Fatalf("interval/timeout = %d/%d, want the device defaults 30/3", c.IntervalSeconds, c.TimeoutSeconds)
	}
	if c.State.Status != StatusUnknown || !c.State.Since.Equal(fixedNow) || !c.CreatedAt.Equal(fixedNow) {
		t.Fatalf("state = %+v, created %s: want unknown since now", c.State, c.CreatedAt)
	}
	if _, err := st.Get(context.Background(), c.ID); err != nil {
		t.Fatalf("not stored: %v", err)
	}
	if got := au.actions(); !slices.Equal(got, []string{"check.create"}) {
		t.Fatalf("audit = %v", got)
	}

	tests := []struct {
		name   string
		ctx    context.Context
		device uuid.UUID
		in     CreateInput
		want   error
	}{
		{"user cannot write", as(principal.RoleUser), testDevice.ID, CreateInput{Type: TypeICMP}, principal.ErrForbidden},
		{"anonymous", context.Background(), testDevice.ID, CreateInput{Type: TypeICMP}, principal.ErrUnauthenticated},
		{"unknown device", admin, uuid.New(), CreateInput{Type: TypeICMP}, ErrDeviceNotFound},
		{"denied IP literal", admin, deniedDevice.ID, CreateInput{Type: TypeICMP}, ErrTargetDenied},
		{"duplicate", admin, namedDevice.ID, CreateInput{Type: TypeTCP, Port: ptr(443)}, ErrDuplicate},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := svc.Create(tt.ctx, tt.device, tt.in); !errors.Is(err, tt.want) {
				t.Fatalf("Create() error = %v, want %v", err, tt.want)
			}
		})
	}
	t.Run("validation runs before the policy", func(t *testing.T) {
		_, err := svc.Create(admin, deniedDevice.ID, CreateInput{Type: TypeTCP})
		if got := codesOf(err); !slices.Contains(got, "port=port.out_of_range") {
			t.Fatalf("codes = %v, want port.out_of_range", got)
		}
	})
}

func TestService_DeviceLimit(t *testing.T) {
	t.Parallel()
	svc, _, _ := newService()
	admin := as(principal.RoleAdmin)
	for port := 1; port <= MaxPerDevice; port++ {
		if _, err := svc.Create(admin, testDevice.ID, CreateInput{Type: TypeTCP, Port: ptr(port)}); err != nil {
			t.Fatalf("check %d: %v", port, err)
		}
	}
	if _, err := svc.Create(admin, testDevice.ID, CreateInput{Type: TypeICMP}); !errors.Is(err, ErrDeviceLimit) {
		t.Fatalf("21st check: error = %v, want ErrDeviceLimit", err)
	}
}

func TestService_GetAndListReportStaleness(t *testing.T) {
	t.Parallel()
	svc, st, _ := newService()
	admin := as(principal.RoleAdmin)
	c, err := svc.Create(admin, testDevice.ID, CreateInput{Type: TypeICMP})
	if err != nil {
		t.Fatal(err)
	}
	// The engine last wrote "up" an hour ago (interval 60 s): stale now.
	last := fixedNow.Add(-time.Hour)
	stored := st.checks[c.ID]
	stored.State = State{Status: StatusUp, Since: last, LastResultAt: &last}
	st.checks[c.ID] = stored

	got, err := svc.Get(as(principal.RoleUser), c.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.State.Status != StatusUnknown || *got.State.Reason != ReasonStale {
		t.Fatalf("Get state = %+v, want unknown/stale", got.State)
	}
	p, err := svc.ListByDevice(as(principal.RoleUser), testDevice.ID, page.Request{Limit: 10})
	if err != nil || len(p.Items) != 1 || p.Items[0].State.Status != StatusUnknown {
		t.Fatalf("ListByDevice = %+v, %v; want one stale check", p.Items, err)
	}
	if _, err := svc.ListByDevice(as(principal.RoleUser), uuid.New(), page.Request{Limit: 10}); !errors.Is(err, ErrDeviceNotFound) {
		t.Fatalf("list of unknown device: error = %v, want ErrDeviceNotFound", err)
	}
	if _, err := svc.Get(context.Background(), c.ID); !errors.Is(err, principal.ErrUnauthenticated) {
		t.Fatalf("anonymous Get: error = %v", err)
	}
}

func TestService_Update(t *testing.T) {
	t.Parallel()
	svc, st, au := newService()
	admin := as(principal.RoleAdmin)
	c, err := svc.Create(admin, testDevice.ID, CreateInput{Type: TypeICMP})
	if err != nil {
		t.Fatal(err)
	}

	got, err := svc.Update(admin, c.ID, UpdateInput{FailThreshold: ptr(5), Echoes: ptr(4)})
	if err != nil {
		t.Fatalf("Update() error = %v", err)
	}
	if got.FailThreshold != 5 || got.Echoes != 4 || got.Type != TypeICMP || got.State.Status != StatusUnknown {
		t.Fatalf("updated = %+v", got)
	}

	tests := []struct {
		name string
		ctx  context.Context
		id   uuid.UUID
		in   UpdateInput
		want string // error or field code
	}{
		{"user cannot write", as(principal.RoleUser), c.ID, UpdateInput{Enabled: ptr(false)}, principal.ErrForbidden.Error()},
		{"missing", admin, uuid.New(), UpdateInput{Enabled: ptr(false)}, ErrNotFound.Error()},
		{"port on icmp", admin, c.ID, UpdateInput{Port: ptr(80)}, "port=port.not_allowed"},
		{"timeout above interval", admin, c.ID, UpdateInput{TimeoutSeconds: ptr(60)}, "timeoutSeconds=timeout.not_below_interval"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := svc.Update(tt.ctx, tt.id, tt.in)
			if err == nil || (err.Error() != tt.want && !slices.Contains(codesOf(err), tt.want)) {
				t.Fatalf("Update() error = %v (codes %v), want %s", err, codesOf(err), tt.want)
			}
		})
	}

	t.Run("re-enabling re-checks the policy", func(t *testing.T) {
		// A check created before its device moved to a denied address.
		id := uuid.New()
		st.checks[id] = Check{ID: id, DeviceID: deniedDevice.ID, Type: TypeICMP, Echoes: 3, IntervalSeconds: 60,
			TimeoutSeconds: 5, FailThreshold: 3, RecoverThreshold: 2, Enabled: false}
		if _, err := svc.Update(admin, id, UpdateInput{Enabled: ptr(true)}); !errors.Is(err, ErrTargetDenied) {
			t.Fatalf("enable: error = %v, want ErrTargetDenied", err)
		}
		if _, err := svc.Update(admin, id, UpdateInput{FailThreshold: ptr(4)}); err != nil {
			t.Fatalf("editing a disabled check stays possible: %v", err)
		}
	})
	if got := au.actions(); !slices.Equal(got, []string{"check.create", "check.update", "check.update"}) {
		t.Fatalf("audit = %v", got)
	}
}

func TestService_Delete(t *testing.T) {
	t.Parallel()
	svc, _, au := newService()
	admin := as(principal.RoleAdmin)
	c, err := svc.Create(admin, testDevice.ID, CreateInput{Type: TypeICMP})
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.Delete(as(principal.RoleUser), c.ID); !errors.Is(err, principal.ErrForbidden) {
		t.Fatalf("user Delete: %v", err)
	}
	if err := svc.Delete(admin, c.ID); err != nil {
		t.Fatalf("Delete() error = %v", err)
	}
	if err := svc.Delete(admin, c.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("second Delete: %v, want ErrNotFound", err)
	}
	if got := au.actions(); !slices.Equal(got, []string{"check.create", "check.delete"}) {
		t.Fatalf("audit = %v", got)
	}
}

// countingNotifier counts ChecksChanged calls.
type countingNotifier struct{ n int }

func (c *countingNotifier) ChecksChanged() { c.n++ }

func TestService_NotifiesTheEngineAfterWrites(t *testing.T) {
	t.Parallel()
	n := &countingNotifier{}
	devs := fakeDevices{testDevice.ID: testDevice}
	svc := NewService(newFakeStore(), devs, denyPolicy{}, &fakeAuditor{}, n, func() time.Time { return fixedNow })
	admin := as(principal.RoleAdmin)

	c, err := svc.Create(admin, testDevice.ID, CreateInput{Type: TypeICMP})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Get(admin, c.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Update(admin, c.ID, UpdateInput{FailThreshold: ptr(5)}); err != nil {
		t.Fatal(err)
	}
	// A rejected write does not notify.
	if _, err := svc.Update(admin, c.ID, UpdateInput{FailThreshold: ptr(99)}); err == nil {
		t.Fatal("invalid update accepted")
	}
	if err := svc.Delete(admin, c.ID); err != nil {
		t.Fatal(err)
	}
	if n.n != 3 {
		t.Fatalf("notifications = %d, want 3 (create, update, delete)", n.n)
	}
}
