//go:build integration

package devices

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Mankeya/goops/internal/platform/db/dbtest"
	"github.com/Mankeya/goops/internal/platform/id"
)

func newDevice(network uuid.UUID, host string) Device {
	now := time.Now().UTC().Truncate(time.Microsecond)
	return Device{
		ID: id.New(), NetworkID: network, Name: "dev-" + host, Host: host, Type: "server", Group: "core",
		Method: "agentless", IntervalSeconds: 60, TimeoutSeconds: 5, Status: StatusUnknown,
		CreatedAt: now, UpdatedAt: now,
	}
}

func TestPgStore(t *testing.T) {
	pool := dbtest.New(t)
	st := NewPgStore(pool)
	ctx := context.Background()

	other := id.New()
	if _, err := pool.Exec(ctx, `INSERT INTO networks (id, name) VALUES ($1, 'branch')`, other); err != nil {
		t.Fatal(err)
	}

	a := newDevice(testNetwork, "10.0.0.1")
	if err := st.Insert(ctx, a); err != nil {
		t.Fatalf("Insert() error = %v", err)
	}
	got, err := st.Get(ctx, a.ID)
	if err != nil || got != a {
		t.Fatalf("Get() = %+v, %v; want %+v", got, err, a)
	}

	t.Run("unique host per network", func(t *testing.T) {
		if err := st.Insert(ctx, newDevice(testNetwork, "10.0.0.1")); !errors.Is(err, ErrHostConflict) {
			t.Fatalf("error = %v, want ErrHostConflict", err)
		}
		if err := st.Insert(ctx, newDevice(other, "10.0.0.1")); err != nil {
			t.Fatalf("same host in another network: %v", err)
		}
	})

	t.Run("unknown network", func(t *testing.T) {
		if err := st.Insert(ctx, newDevice(id.New(), "10.0.0.9")); !errors.Is(err, ErrNetworkNotFound) {
			t.Fatalf("error = %v, want ErrNetworkNotFound", err)
		}
	})

	t.Run("check constraint backs the service rules", func(t *testing.T) {
		bad := newDevice(testNetwork, "10.0.0.50")
		bad.TimeoutSeconds = bad.IntervalSeconds
		if err := st.Insert(ctx, bad); err == nil {
			t.Fatal("timeout >= interval must be rejected by the database")
		}
	})

	t.Run("list keyset and filters", func(t *testing.T) {
		b := newDevice(testNetwork, "10.0.0.2")
		b.Group = "edge"
		if err := st.Insert(ctx, b); err != nil {
			t.Fatal(err)
		}
		net := testNetwork
		rows, err := st.List(ctx, ListFilter{NetworkID: &net}, uuid.Nil, 10)
		if err != nil || len(rows) != 2 || rows[0].ID != a.ID || rows[1].ID != b.ID {
			t.Fatalf("List(network) = %v, %v", rows, err)
		}
		rows, err = st.List(ctx, ListFilter{NetworkID: &net}, a.ID, 10)
		if err != nil || len(rows) != 1 || rows[0].ID != b.ID {
			t.Fatalf("List(after a) = %v, %v", rows, err)
		}
		edge, unknown := "edge", "unknown"
		rows, err = st.List(ctx, ListFilter{Group: &edge, Status: &unknown}, uuid.Nil, 10)
		if err != nil || len(rows) != 1 || rows[0].ID != b.ID {
			t.Fatalf("List(group, status) = %v, %v", rows, err)
		}
		rows, err = st.List(ctx, ListFilter{}, uuid.Nil, 1)
		if err != nil || len(rows) != 1 {
			t.Fatalf("List(limit 1) = %v, %v", rows, err)
		}
	})

	t.Run("update and delete", func(t *testing.T) {
		a.Name, a.Host, a.UpdatedAt = "renamed", "10.0.0.10", a.UpdatedAt.Add(time.Minute)
		if err := st.Update(ctx, a); err != nil {
			t.Fatalf("Update() error = %v", err)
		}
		if got, _ := st.Get(ctx, a.ID); got.Name != "renamed" || got.Host != "10.0.0.10" {
			t.Fatalf("after update = %+v", got)
		}
		a.Host = "10.0.0.2"
		if err := st.Update(ctx, a); !errors.Is(err, ErrHostConflict) {
			t.Fatalf("update to taken host: %v", err)
		}
		if err := st.Update(ctx, newDevice(testNetwork, "10.9.9.9")); !errors.Is(err, ErrNotFound) {
			t.Fatalf("update unknown: %v", err)
		}
		if err := st.Delete(ctx, a.ID); err != nil {
			t.Fatal(err)
		}
		if err := st.Delete(ctx, a.ID); !errors.Is(err, ErrNotFound) {
			t.Fatalf("second delete: %v", err)
		}
		if _, err := st.Get(ctx, a.ID); !errors.Is(err, ErrNotFound) {
			t.Fatalf("get deleted: %v", err)
		}
	})
}
