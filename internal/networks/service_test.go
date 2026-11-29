package networks

import (
	"bytes"
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Mankeya/goops/internal/platform/audit"
	"github.com/Mankeya/goops/internal/platform/page"
	"github.com/Mankeya/goops/internal/platform/principal"
	"github.com/Mankeya/goops/internal/platform/validation"
)

type fakeStore struct {
	mu   sync.Mutex
	rows map[uuid.UUID]Network
}

func (f *fakeStore) Insert(_ context.Context, n Network) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, o := range f.rows {
		if o.Name == n.Name {
			return ErrNameConflict
		}
	}
	f.rows[n.ID] = n
	return nil
}

func (f *fakeStore) Get(_ context.Context, id uuid.UUID) (Network, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	n, ok := f.rows[id]
	if !ok {
		return Network{}, ErrNotFound
	}
	return n, nil
}

func (f *fakeStore) List(_ context.Context, after uuid.UUID, limit int) ([]Network, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []Network
	for _, n := range f.rows {
		if bytes.Compare(n.ID[:], after[:]) > 0 {
			out = append(out, n)
		}
	}
	slices.SortFunc(out, func(a, b Network) int { return bytes.Compare(a.ID[:], b.ID[:]) })
	return out[:min(limit, len(out))], nil
}

type nopAuditor struct{ n int }

func (a *nopAuditor) Record(context.Context, audit.Event) error { a.n++; return nil }

func newService() (*Service, *nopAuditor) {
	au := &nopAuditor{}
	st := &fakeStore{rows: map[uuid.UUID]Network{DefaultID: {ID: DefaultID, Name: "default"}}}
	return NewService(st, au, func() time.Time { return time.Unix(0, 0) }), au
}

func as(role principal.Role) context.Context {
	return principal.With(context.Background(), principal.Principal{UserID: uuid.New(), Role: role})
}

func TestCreate(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		ctx     context.Context
		in      CreateInput
		wantErr error
		invalid bool
	}{
		{"admin ok", as(principal.RoleAdmin), CreateInput{Name: " branch-poa ", Description: "Porto Alegre"}, nil, false},
		{"duplicate name", as(principal.RoleAdmin), CreateInput{Name: "default"}, ErrNameConflict, false},
		{"empty name", as(principal.RoleAdmin), CreateInput{Name: " "}, nil, true},
		{"long description", as(principal.RoleAdmin), CreateInput{Name: "x", Description: strings.Repeat("d", 501)}, nil, true},
		{"user forbidden", as(principal.RoleUser), CreateInput{Name: "x"}, principal.ErrForbidden, false},
		{"anonymous", context.Background(), CreateInput{Name: "x"}, principal.ErrUnauthenticated, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			svc, au := newService()
			n, err := svc.Create(tc.ctx, tc.in)
			if tc.invalid {
				var verrs validation.Errors
				if !errors.As(err, &verrs) {
					t.Fatalf("error = %v, want validation.Errors", err)
				}
				return
			}
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("error = %v, want %v", err, tc.wantErr)
			}
			if err == nil && (n.Name != "branch-poa" || au.n != 1) {
				t.Fatalf("network = %+v, audit events %d", n, au.n)
			}
		})
	}
}

func TestReadAuthorization(t *testing.T) {
	t.Parallel()
	svc, _ := newService()
	if _, err := svc.Get(context.Background(), DefaultID); !errors.Is(err, principal.ErrUnauthenticated) {
		t.Fatalf("anonymous get: %v", err)
	}
	if _, err := svc.List(context.Background(), page.Request{Limit: 1}); !errors.Is(err, principal.ErrUnauthenticated) {
		t.Fatalf("anonymous list: %v", err)
	}
	if n, err := svc.Get(as(principal.RoleUser), DefaultID); err != nil || n.Name != "default" {
		t.Fatalf("user get: %+v %v", n, err)
	}
	if _, err := svc.Get(as(principal.RoleUser), uuid.New()); !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing get: %v", err)
	}
	p, err := svc.List(as(principal.RoleUser), page.Request{Limit: 10})
	if err != nil || len(p.Items) != 1 || p.NextCursor != nil {
		t.Fatalf("user list: %+v %v", p, err)
	}
}
