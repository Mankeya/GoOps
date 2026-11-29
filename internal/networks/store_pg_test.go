//go:build integration

package networks

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Mankeya/goops/internal/platform/db/dbtest"
	"github.com/Mankeya/goops/internal/platform/id"
)

func TestPgStore(t *testing.T) {
	pool := dbtest.New(t)
	st := NewPgStore(pool)
	ctx := context.Background()

	def, err := st.Get(ctx, DefaultID)
	if err != nil || def.Name != "default" {
		t.Fatalf("seeded default network = %+v, %v", def, err)
	}

	n := Network{ID: id.New(), Name: "branch-poa", Description: "Porto Alegre", CreatedAt: time.Now().UTC().Truncate(time.Microsecond)}
	if err := st.Insert(ctx, n); err != nil {
		t.Fatalf("Insert() error = %v", err)
	}
	dup := n
	dup.ID = id.New()
	if err := st.Insert(ctx, dup); !errors.Is(err, ErrNameConflict) {
		t.Fatalf("duplicate name: %v", err)
	}
	if _, err := st.Get(ctx, id.New()); !errors.Is(err, ErrNotFound) {
		t.Fatalf("unknown id: %v", err)
	}

	rows, err := st.List(ctx, uuid.Nil, 10)
	if err != nil || len(rows) != 2 || rows[0].ID != DefaultID || rows[1] != n {
		t.Fatalf("List() = %+v, %v; default must sort first", rows, err)
	}
	rows, err = st.List(ctx, DefaultID, 10)
	if err != nil || len(rows) != 1 || rows[0].ID != n.ID {
		t.Fatalf("List(after default) = %+v, %v", rows, err)
	}
}
