package devices

import (
	"bytes"
	"context"
	"errors"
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

// fakeStore is an in-memory Store with the same constraint semantics as
// the table (unique (network, host), FK to known networks).
type fakeStore struct {
	mu       sync.Mutex
	networks map[uuid.UUID]bool
	devices  map[uuid.UUID]Device
}

var testNetwork = uuid.MustParse("00000000-0000-7000-8000-000000000001")

func newFakeStore() *fakeStore {
	return &fakeStore{networks: map[uuid.UUID]bool{testNetwork: true}, devices: map[uuid.UUID]Device{}}
}

func (f *fakeStore) conflict(d Device) error {
	if !f.networks[d.NetworkID] {
		return ErrNetworkNotFound
	}
	for _, o := range f.devices {
		if o.ID != d.ID && o.NetworkID == d.NetworkID && o.Host == d.Host {
			return ErrHostConflict
		}
	}
	return nil
}

func (f *fakeStore) Insert(_ context.Context, d Device) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.conflict(d); err != nil {
		return err
	}
	f.devices[d.ID] = d
	return nil
}

func (f *fakeStore) Get(_ context.Context, id uuid.UUID) (Device, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	d, ok := f.devices[id]
	if !ok {
		return Device{}, ErrNotFound
	}
	return d, nil
}

func (f *fakeStore) List(_ context.Context, flt ListFilter, after uuid.UUID, limit int) ([]Device, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []Device
	for _, d := range f.devices {
		if bytes.Compare(d.ID[:], after[:]) <= 0 ||
			(flt.NetworkID != nil && d.NetworkID != *flt.NetworkID) ||
			(flt.Group != nil && d.Group != *flt.Group) ||
			(flt.Status != nil && d.Status != *flt.Status) {
			continue
		}
		out = append(out, d)
	}
	slices.SortFunc(out, func(a, b Device) int { return bytes.Compare(a.ID[:], b.ID[:]) })
	if len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

func (f *fakeStore) Update(_ context.Context, d Device) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	cur, ok := f.devices[d.ID]
	if !ok {
		return ErrNotFound
	}
	if err := f.conflict(d); err != nil {
		return err
	}
	d.Status, d.CreatedAt = cur.Status, cur.CreatedAt
	f.devices[d.ID] = d
	return nil
}

func (f *fakeStore) Delete(_ context.Context, id uuid.UUID) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, ok := f.devices[id]; !ok {
		return ErrNotFound
	}
	delete(f.devices, id)
	return nil
}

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

var fixedNow = time.Date(2026, 11, 29, 12, 0, 0, 0, time.UTC)

func newService() (*Service, *fakeStore, *fakeAuditor) {
	st, au := newFakeStore(), &fakeAuditor{}
	return NewService(st, au, func() time.Time { return fixedNow }), st, au
}

func as(role principal.Role) context.Context {
	return principal.With(context.Background(), principal.Principal{UserID: uuid.New(), Role: role})
}

func ptr[T any](v T) *T { return &v }

func validInput() CreateInput {
	return CreateInput{NetworkID: testNetwork, Name: "core-sw-01", Host: "10.0.0.1", Type: "switch", Method: "agentless"}
}

func fieldsOf(err error) []string {
	var verrs validation.Errors
	if !errors.As(err, &verrs) {
		return nil
	}
	out := make([]string, len(verrs))
	for i, f := range verrs {
		out[i] = f.Field
	}
	return out
}

func TestCreate(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name       string
		mutate     func(*CreateInput)
		wantFields []string
		wantErr    error
	}{
		{"valid with defaults", func(*CreateInput) {}, nil, nil},
		{"hostname normalized", func(in *CreateInput) { in.Host = "  Core-SW.Example.COM. " }, nil, nil},
		{"empty name", func(in *CreateInput) { in.Name = "  " }, []string{"name"}, nil},
		{"bad host", func(in *CreateInput) { in.Host = "10.0.0.256" }, []string{"host"}, nil},
		{"bad enums", func(in *CreateInput) { in.Type, in.Method = "printer", "snmp" }, []string{"type", "method"}, nil},
		{"interval too short", func(in *CreateInput) { in.IntervalSeconds = ptr(5) }, []string{"intervalSeconds", "timeoutSeconds"}, nil},
		{"timeout not below interval", func(in *CreateInput) { in.IntervalSeconds, in.TimeoutSeconds = ptr(30), ptr(30) }, []string{"timeoutSeconds"}, nil},
		{"unknown network", func(in *CreateInput) { in.NetworkID = uuid.New() }, nil, ErrNetworkNotFound},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			svc, _, au := newService()
			in := validInput()
			tc.mutate(&in)
			d, err := svc.Create(as(principal.RoleAdmin), in)
			if tc.wantErr != nil {
				if !errors.Is(err, tc.wantErr) {
					t.Fatalf("Create() error = %v, want %v", err, tc.wantErr)
				}
				return
			}
			if tc.wantFields != nil {
				if got := fieldsOf(err); !slices.Equal(got, tc.wantFields) {
					t.Fatalf("Create() invalid fields = %v (%v), want %v", got, err, tc.wantFields)
				}
				return
			}
			if err != nil {
				t.Fatalf("Create() error = %v", err)
			}
			if d.Status != StatusUnknown || d.IntervalSeconds != 60 || d.TimeoutSeconds != 5 || !d.CreatedAt.Equal(fixedNow) {
				t.Fatalf("defaults not applied: %+v", d)
			}
			if len(au.events) != 1 || au.events[0].Action != "device.create" {
				t.Fatalf("audit events = %+v", au.events)
			}
		})
	}
}

func TestCreate_HostUniquePerNetwork(t *testing.T) {
	t.Parallel()
	svc, st, _ := newService()
	ctx := as(principal.RoleAdmin)
	if _, err := svc.Create(ctx, validInput()); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Create(ctx, validInput()); !errors.Is(err, ErrHostConflict) {
		t.Fatalf("same host same network: error = %v, want ErrHostConflict", err)
	}
	other := uuid.New()
	st.networks[other] = true
	in := validInput()
	in.NetworkID = other
	if _, err := svc.Create(ctx, in); err != nil {
		t.Fatalf("same host other network must be allowed: %v", err)
	}
}

func TestAuthorizationMatrix(t *testing.T) {
	t.Parallel()
	ops := map[string]func(*Service, context.Context, uuid.UUID) error{
		"create": func(s *Service, ctx context.Context, _ uuid.UUID) error {
			_, err := s.Create(ctx, validInput())
			return err
		},
		"get": func(s *Service, ctx context.Context, id uuid.UUID) error { _, err := s.Get(ctx, id); return err },
		"list": func(s *Service, ctx context.Context, _ uuid.UUID) error {
			_, err := s.List(ctx, ListFilter{}, page.Request{Limit: 10})
			return err
		},
		"update": func(s *Service, ctx context.Context, id uuid.UUID) error {
			_, err := s.Update(ctx, id, UpdateInput{Name: ptr("renamed")})
			return err
		},
		"delete": func(s *Service, ctx context.Context, id uuid.UUID) error { return s.Delete(ctx, id) },
	}
	write := map[string]bool{"create": true, "update": true, "delete": true}
	callers := map[string]context.Context{
		"anonymous": context.Background(),
		"user":      as(principal.RoleUser),
		"admin":     as(principal.RoleAdmin),
	}
	for opName, op := range ops {
		for callerName, ctx := range callers {
			t.Run(opName+"/"+callerName, func(t *testing.T) {
				t.Parallel()
				svc, _, _ := newService()
				seed := validInput()
				seed.Host = "10.9.9.9"
				d, err := svc.Create(as(principal.RoleAdmin), seed)
				if err != nil {
					t.Fatal(err)
				}
				err = op(svc, ctx, d.ID)
				var want error
				switch {
				case callerName == "anonymous":
					want = principal.ErrUnauthenticated
				case callerName == "user" && write[opName]:
					want = principal.ErrForbidden
				}
				if !errors.Is(err, want) {
					t.Fatalf("error = %v, want %v", err, want)
				}
			})
		}
	}
}

func TestUpdate(t *testing.T) {
	t.Parallel()
	svc, st, _ := newService()
	ctx := as(principal.RoleAdmin)
	d, err := svc.Create(ctx, validInput())
	if err != nil {
		t.Fatal(err)
	}
	st.devices[d.ID] = func() Device { x := st.devices[d.ID]; x.Status = "up"; return x }()

	got, err := svc.Update(ctx, d.ID, UpdateInput{Host: ptr("::FFFF:10.0.0.2"), Group: ptr(" core ")})
	if err != nil {
		t.Fatalf("Update() error = %v", err)
	}
	if got.Host != "10.0.0.2" || got.Group != "core" || got.Name != d.Name {
		t.Fatalf("merge result = %+v", got)
	}
	if st.devices[d.ID].Status != "up" {
		t.Fatal("update must not change the engine-owned status")
	}
	if _, err := svc.Update(ctx, d.ID, UpdateInput{TimeoutSeconds: ptr(60)}); fieldsOf(err) == nil {
		t.Fatalf("merged result must be validated (timeout >= interval), got %v", err)
	}
	if _, err := svc.Update(ctx, uuid.New(), UpdateInput{Name: ptr("x")}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("unknown id: error = %v, want ErrNotFound", err)
	}
}

func TestList_PaginatesAndFilters(t *testing.T) {
	t.Parallel()
	svc, _, _ := newService()
	ctx := as(principal.RoleAdmin)
	for i, host := range []string{"10.0.0.1", "10.0.0.2", "10.0.0.3"} {
		in := validInput()
		in.Host = host
		if i == 2 {
			in.Group = "edge"
		}
		if _, err := svc.Create(ctx, in); err != nil {
			t.Fatal(err)
		}
	}
	first, err := svc.List(ctx, ListFilter{}, page.Request{Limit: 2})
	if err != nil || len(first.Items) != 2 || first.NextCursor == nil {
		t.Fatalf("first page = %+v, %v", first, err)
	}
	req, err := page.Parse(nil, first.NextCursor)
	if err != nil {
		t.Fatal(err)
	}
	req.Limit = 2
	second, err := svc.List(ctx, ListFilter{}, req)
	if err != nil || len(second.Items) != 1 || second.NextCursor != nil || second.Items[0].Host != "10.0.0.3" {
		t.Fatalf("second page = %+v, %v", second, err)
	}
	edge, err := svc.List(ctx, ListFilter{Group: ptr("edge")}, page.Request{Limit: 10})
	if err != nil || len(edge.Items) != 1 {
		t.Fatalf("group filter = %+v, %v", edge, err)
	}
}

func TestDelete_NotFound(t *testing.T) {
	t.Parallel()
	svc, _, _ := newService()
	if err := svc.Delete(as(principal.RoleAdmin), uuid.New()); !errors.Is(err, ErrNotFound) {
		t.Fatalf("error = %v, want ErrNotFound", err)
	}
}
