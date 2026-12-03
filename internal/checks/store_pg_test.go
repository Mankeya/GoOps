//go:build integration

package checks

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Mankeya/goops/internal/platform/db"
	"github.com/Mankeya/goops/internal/platform/db/dbtest"
	"github.com/Mankeya/goops/internal/platform/id"
)

// defaultNetwork is the network seeded by migration 0001.
var defaultNetwork = uuid.MustParse("00000000-0000-7000-8000-000000000001")

func insertDevice(t *testing.T, pool *pgxpool.Pool, host string) uuid.UUID {
	t.Helper()
	devID := id.New()
	_, err := pool.Exec(context.Background(), `
		INSERT INTO devices (id, network_id, name, host, type, method)
		VALUES ($1, $2, $3, $3, 'server', 'agentless')`, devID, defaultNetwork, host)
	if err != nil {
		t.Fatal(err)
	}
	return devID
}

func newCheck(deviceID uuid.UUID, typ string, port, interval int) Check {
	now := time.Now().UTC().Truncate(time.Microsecond)
	c := Check{
		ID: id.New(), DeviceID: deviceID, Type: typ, Port: port, IntervalSeconds: interval, TimeoutSeconds: 5,
		FailThreshold: 3, RecoverThreshold: 2, Enabled: true, CreatedAt: now, UpdatedAt: now,
		State: State{Status: StatusUnknown, Since: now},
	}
	if typ == TypeICMP {
		c.Echoes = 3
	}
	return c
}

func TestPgStore_CRUD(t *testing.T) {
	pool := dbtest.New(t)
	st := NewPgStore(pool)
	ctx := context.Background()
	dev := insertDevice(t, pool, "10.0.0.1")

	icmp := newCheck(dev, TypeICMP, 0, 60)
	if err := st.Insert(ctx, icmp); err != nil {
		t.Fatalf("Insert() error = %v", err)
	}
	got, err := st.Get(ctx, icmp.ID)
	if err != nil {
		t.Fatalf("Get() error = %v", err)
	}
	if got.Port != 0 || got.Echoes != 3 || got.State.Status != StatusUnknown || !got.State.Since.Equal(icmp.State.Since) ||
		got.State.Reason != nil || got.State.LastResultAt != nil {
		t.Fatalf("Get() = %+v", got)
	}

	t.Run("one icmp per device (NULL port is not distinct)", func(t *testing.T) {
		if err := st.Insert(ctx, newCheck(dev, TypeICMP, 0, 60)); !errors.Is(err, ErrDuplicate) {
			t.Fatalf("error = %v, want ErrDuplicate", err)
		}
	})
	t.Run("tcp ports are distinct", func(t *testing.T) {
		if err := st.Insert(ctx, newCheck(dev, TypeTCP, 22, 60)); err != nil {
			t.Fatal(err)
		}
		if err := st.Insert(ctx, newCheck(dev, TypeTCP, 22, 60)); !errors.Is(err, ErrDuplicate) {
			t.Fatalf("error = %v, want ErrDuplicate", err)
		}
	})
	t.Run("unknown device", func(t *testing.T) {
		if err := st.Insert(ctx, newCheck(id.New(), TypeICMP, 0, 60)); !errors.Is(err, ErrDeviceNotFound) {
			t.Fatalf("error = %v, want ErrDeviceNotFound", err)
		}
	})
	t.Run("update keeps state", func(t *testing.T) {
		u := got
		u.FailThreshold, u.Enabled, u.UpdatedAt = 5, false, u.UpdatedAt.Add(time.Second)
		if err := st.Update(ctx, u); err != nil {
			t.Fatal(err)
		}
		after, _ := st.Get(ctx, icmp.ID)
		if after.FailThreshold != 5 || after.Enabled || after.State.Status != StatusUnknown {
			t.Fatalf("after update = %+v", after)
		}
		if err := st.Update(ctx, newCheck(dev, TypeTCP, 23, 60)); !errors.Is(err, ErrNotFound) {
			t.Fatalf("update missing: %v", err)
		}
	})
	t.Run("list pages by id", func(t *testing.T) {
		first, err := st.ListByDevice(ctx, dev, uuid.Nil, 1)
		if err != nil || len(first) != 1 {
			t.Fatalf("page 1 = %d, %v", len(first), err)
		}
		rest, err := st.ListByDevice(ctx, dev, first[0].ID, 10)
		if err != nil || len(rest) != 1 || rest[0].ID == first[0].ID {
			t.Fatalf("page 2 = %+v, %v", rest, err)
		}
	})
	t.Run("constraints back the service rules", func(t *testing.T) {
		bad := newCheck(dev, TypeICMP, 0, 60)
		bad.Type, bad.Port = TypeTCP, 0 // tcp without port
		if err := st.Insert(ctx, bad); err == nil {
			t.Fatal("tcp without port was stored")
		}
		bad = newCheck(insertDevice(t, pool, "10.0.0.2"), TypeICMP, 0, 60)
		bad.Echoes, bad.TimeoutSeconds = 6, 1 // last echo at 1 s: no time to answer
		if err := st.Insert(ctx, bad); err == nil {
			t.Fatal("6 echoes with a 1 s timeout were stored")
		}
	})
	t.Run("deleting the device cascades to checks and state", func(t *testing.T) {
		if _, err := pool.Exec(ctx, `DELETE FROM devices WHERE id = $1`, dev); err != nil {
			t.Fatal(err)
		}
		var n int
		if err := pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM checks WHERE device_id = $1) +
			(SELECT count(*) FROM check_state WHERE check_id = $2)`, dev, icmp.ID).Scan(&n); err != nil || n != 0 {
			t.Fatalf("rows left = %d, %v", n, err)
		}
		if err := st.Delete(ctx, icmp.ID); !errors.Is(err, ErrNotFound) {
			t.Fatalf("Delete after cascade: %v", err)
		}
	})
}

func newHTTPCheck(deviceID uuid.UUID, port int, path string) Check {
	c := newCheck(deviceID, TypeHTTP, port, 60)
	c.HTTP = HTTPSpec{Scheme: SchemeHTTPS, Path: path, TLSVerify: true, StatusMin: 200, StatusMax: 399}
	return c
}

func TestPgStore_HTTPChecks(t *testing.T) {
	pool := dbtest.New(t)
	st := NewPgStore(pool)
	ctx := context.Background()
	dev := insertDevice(t, pool, "app.example")

	c := newHTTPCheck(dev, 443, "/health?full=1")
	if err := st.Insert(ctx, c); err != nil {
		t.Fatalf("Insert() error = %v", err)
	}
	got, err := st.Get(ctx, c.ID)
	if err != nil || got.HTTP != c.HTTP || got.Port != 443 || got.Echoes != 0 {
		t.Fatalf("Get() = %+v, %v; want %+v", got, err, c.HTTP)
	}

	t.Run("several paths per port, one check per path", func(t *testing.T) {
		if err := st.Insert(ctx, newHTTPCheck(dev, 443, "/ready")); err != nil {
			t.Fatal(err)
		}
		if err := st.Insert(ctx, newHTTPCheck(dev, 443, "/health?full=1")); !errors.Is(err, ErrDuplicate) {
			t.Fatalf("error = %v, want ErrDuplicate", err)
		}
		// tcp and http on the same port are different checks.
		if err := st.Insert(ctx, newCheck(dev, TypeTCP, 443, 60)); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("update writes the http fields", func(t *testing.T) {
		u := got
		u.HTTP = HTTPSpec{Scheme: SchemeHTTPS, Path: "/status", TLSVerify: false, StatusMin: 200, StatusMax: 204}
		u.UpdatedAt = u.UpdatedAt.Add(time.Second)
		if err := st.Update(ctx, u); err != nil {
			t.Fatal(err)
		}
		after, _ := st.Get(ctx, c.ID)
		if after.HTTP != u.HTTP {
			t.Fatalf("after update = %+v, want %+v", after.HTTP, u.HTTP)
		}
	})
	t.Run("constraints back the service rules", func(t *testing.T) {
		bad := []func(c *Check){
			func(c *Check) { c.HTTP.Scheme = "ftp" },
			func(c *Check) { c.HTTP.Path = "health" },
			func(c *Check) { c.HTTP.StatusMin, c.HTTP.StatusMax = 300, 200 },
			func(c *Check) { c.HTTP.StatusMax = 600 },
			func(c *Check) { c.Port = 0 },
		}
		for i, mutate := range bad {
			b := newHTTPCheck(dev, 8443, "/bad")
			mutate(&b)
			if err := st.Insert(ctx, b); err == nil {
				t.Fatalf("invalid http check %d was stored: %+v", i, b)
			}
		}
		// A CHECK passes on NULL: these rows have only NULLs where a value is
		// required (regression: the 0006 port and echoes rules let them in).
		for name, insert := range map[string]string{
			"tcp check with a path": `INSERT INTO checks (id, device_id, type, port, interval_seconds, timeout_seconds, path)
				VALUES ($1, $2, 'tcp', 8080, 60, 5, '/')`,
			"tcp check without port": `INSERT INTO checks (id, device_id, type, interval_seconds, timeout_seconds)
				VALUES ($1, $2, 'tcp', 60, 5)`,
			"icmp check without echoes": `INSERT INTO checks (id, device_id, type, interval_seconds, timeout_seconds)
				VALUES ($1, $2, 'icmp', 60, 5)`,
			"http check without status range": `INSERT INTO checks (id, device_id, type, port, interval_seconds, timeout_seconds,
				scheme, path, tls_verify) VALUES ($1, $2, 'http', 9000, 60, 5, 'http', '/', true)`,
		} {
			if _, err := pool.Exec(ctx, insert, id.New(), dev); err == nil {
				t.Fatalf("%s was stored", name)
			}
		}
	})
}

func TestPgStore_Limits(t *testing.T) {
	pool := dbtest.New(t)
	ctx := context.Background()

	t.Run("per-device limit holds under concurrent creates", func(t *testing.T) {
		st := NewPgStore(pool)
		st.maxPerDevice = 3
		dev := insertDevice(t, pool, "10.1.0.1")
		var wg sync.WaitGroup
		errs := make([]error, 10)
		for i := range errs {
			wg.Add(1)
			go func() {
				defer wg.Done()
				errs[i] = st.Insert(ctx, newCheck(dev, TypeTCP, 1000+i, 60))
			}()
		}
		wg.Wait()
		ok, limited := 0, 0
		for _, err := range errs {
			switch {
			case err == nil:
				ok++
			case errors.Is(err, ErrDeviceLimit):
				limited++
			default:
				t.Fatalf("unexpected error: %v", err)
			}
		}
		if ok != 3 || limited != 7 {
			t.Fatalf("ok = %d, limited = %d; want 3 and 7", ok, limited)
		}
	})

	t.Run("load limit is exact and only blocks increases", func(t *testing.T) {
		st := NewPgStore(pool)
		st.maxLoad = 0.3 // three checks at the 10 s floor
		if _, err := pool.Exec(ctx, `DELETE FROM checks`); err != nil {
			t.Fatal(err)
		}
		dev := insertDevice(t, pool, "10.2.0.1")
		var created []Check
		for port := 1; port <= 3; port++ {
			c := newCheck(dev, TypeTCP, port, 10)
			if err := st.Insert(ctx, c); err != nil {
				t.Fatalf("check %d at exactly the limit: %v", port, err)
			}
			created = append(created, c)
		}
		if err := st.Insert(ctx, newCheck(dev, TypeTCP, 4, 10)); !errors.Is(err, ErrCapacityExceeded) {
			t.Fatalf("above the limit: %v, want ErrCapacityExceeded", err)
		}
		disabled := newCheck(dev, TypeTCP, 5, 10)
		disabled.Enabled = false
		if err := st.Insert(ctx, disabled); err != nil {
			t.Fatalf("a disabled check adds no load: %v", err)
		}
		disabled.Enabled = true
		if err := st.Update(ctx, disabled); !errors.Is(err, ErrCapacityExceeded) {
			t.Fatalf("enabling above the limit: %v, want ErrCapacityExceeded", err)
		}
		st.maxLoad = 0.2 // the limit drops below the current load
		slower := created[0]
		slower.IntervalSeconds = 20
		if err := st.Update(ctx, slower); err != nil {
			t.Fatalf("lowering a check's load is always allowed: %v", err)
		}
		slower.FailThreshold = 4
		if err := st.Update(ctx, slower); err != nil {
			t.Fatalf("an edit that keeps the load is always allowed: %v", err)
		}
	})
}

func TestPgStore_History(t *testing.T) {
	pool := dbtest.New(t)
	st := NewPgStore(pool)
	ctx := context.Background()
	if _, err := db.EnsurePartitions(ctx, pool, resultsTable, time.Now().UTC(), 1); err != nil {
		t.Fatal(err)
	}
	c := newCheck(insertDevice(t, pool, "db.example.com"), TypeTCP, 5432, 60)
	if err := st.Insert(ctx, c); err != nil {
		t.Fatal(err)
	}
	base := time.Now().UTC().Truncate(time.Hour)
	for i, outcome := range []string{OutcomeOK, OutcomeFail, OutcomeOK} {
		if _, err := pool.Exec(ctx, `
			INSERT INTO check_results (check_id, ts, outcome, latency_ms, resolved_ip, dns_stale)
			VALUES ($1, $2, $3, 1.5, '10.0.0.7', $4)`, c.ID, base.Add(time.Duration(i)*time.Second), outcome, i == 2); err != nil {
			t.Fatal(err)
		}
	}
	got, err := st.Results(ctx, c.ID, base, base.Add(2*time.Second), 10)
	if err != nil || len(got) != 2 || !got[0].At.Equal(base.Add(time.Second)) || got[0].Outcome != OutcomeFail {
		t.Fatalf("Results([base, base+2s)) = %+v, %v; want 2 newest first, end exclusive", got, err)
	}
	all, _ := st.Results(ctx, c.ID, base, base.Add(time.Hour), 10)
	if *all[0].ResolvedIP != "10.0.0.7" || !all[0].DNSStale || all[0].Reason != nil {
		t.Fatalf("newest result = %+v", all[0])
	}

	// Two transitions at the same instant: (at, id) keeps paging exact.
	at := base.Add(time.Minute)
	ids := []string{id.New().String(), id.New().String(), id.New().String()}
	for i, tid := range ids {
		when := at
		if i == 0 {
			when = base
		}
		if _, err := pool.Exec(ctx, `INSERT INTO check_transitions (id, check_id, at, from_status, to_status, reason)
			VALUES ($1, $2, $3, 'unknown', 'up', NULL)`, tid, c.ID, when); err != nil {
			t.Fatal(err)
		}
	}
	var seen []string
	var cur HistoryCursor
	for range 4 {
		rows, err := st.Transitions(ctx, c.ID, cur, 1)
		if err != nil {
			t.Fatal(err)
		}
		if len(rows) == 0 {
			break
		}
		seen = append(seen, rows[0].ID.String())
		cur = HistoryCursor{At: rows[0].At, ID: rows[0].ID}
	}
	want := []string{ids[2], ids[1], ids[0]}
	if len(seen) != 3 || seen[0] != want[0] || seen[1] != want[1] || seen[2] != want[2] {
		t.Fatalf("pages = %v, want %v", seen, want)
	}
	if rows, err := st.Rollups(ctx, c.ID, base.Add(-time.Hour), base.Add(time.Hour)); err != nil || len(rows) != 0 {
		t.Fatalf("Rollups before aggregation = %v, %v", rows, err)
	}
}
