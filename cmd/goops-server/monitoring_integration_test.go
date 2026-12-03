//go:build integration

package main

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Mankeya/goops/internal/checks"
	"github.com/Mankeya/goops/internal/engine"
	"github.com/Mankeya/goops/internal/platform/config"
	"github.com/Mankeya/goops/internal/platform/db/dbtest"
	"github.com/Mankeya/goops/internal/platform/metrics"
)

// TestServer_MonitoringEndToEnd runs the real engine and TCP prober against
// a local listener (loopback is allowed in development): a check goes up,
// its results and transitions are served by the API, and it goes down
// (fail/refused) when the listener closes.
func TestServer_MonitoringEndToEnd(t *testing.T) {
	admin := startMonitoring(t)

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			_ = c.Close()
		}
	}()
	port := strconv.Itoa(ln.Addr().(*net.TCPAddr).Port)

	dev := admin.expect("POST", "/api/v1/devices",
		`{"networkId":"`+defaultNetwork+`","name":"local","host":"127.0.0.1","type":"server","method":"agentless"}`, 201)
	devicePath := "/api/v1/devices/" + dev["id"].(string)
	chk := admin.expect("POST", devicePath+"/checks",
		`{"type":"tcp","port":`+port+`,"intervalSeconds":10,"timeoutSeconds":2,"failThreshold":1,"recoverThreshold":1}`, 201)
	checkPath := "/api/v1/checks/" + chk["id"].(string)

	// The create notifies the engine: the first run happens at once.
	waitStatus(t, admin, checkPath, "up", 8*time.Second)
	if d := admin.expect("GET", devicePath, "", 200); d["status"] != "up" || d["icmpBlocked"] != false {
		t.Fatalf("device = %v, want up without icmpBlocked", d)
	}
	res := admin.expect("GET", checkPath+"/results", "", 200)
	items := res["items"].([]any)
	if len(items) == 0 {
		t.Fatal("no results stored")
	}
	first := items[0].(map[string]any)
	if first["outcome"] != "ok" || first["latencyMs"] == nil || first["dnsStale"] != false {
		t.Fatalf("result = %v", first)
	}
	if p := admin.expect("GET", "/api/v1/probe", "", 200); p["leader"] != true || p["checks"] != float64(1) || len(p["breakers"].([]any)) != 2 {
		t.Fatalf("probe status = %v", p)
	}

	// Nothing listens any more: the host answers with RST, fail/refused, down.
	_ = ln.Close()
	waitStatus(t, admin, checkPath, "down", 15*time.Second)
	tr := admin.expect("GET", checkPath+"/transitions?limit=1", "", 200)
	if got := tr["items"].([]any); len(got) != 1 || got[0].(map[string]any)["to"] != "down" ||
		got[0].(map[string]any)["reason"] != "refused" || tr["nextCursor"] == nil {
		t.Fatalf("latest transition = %v", tr)
	}
	older := admin.expect("GET", checkPath+"/transitions?limit=1&cursor="+tr["nextCursor"].(string), "", 200)
	if got := older["items"].([]any); len(got) != 1 || got[0].(map[string]any)["to"] != "up" || older["nextCursor"] != nil {
		t.Fatalf("older transitions = %v", older)
	}
	admin.expect("GET", checkPath+"/rollups", "", 200)

	// Windows are validated.
	from := time.Now().Add(-72 * time.Hour).UTC().Format(time.RFC3339)
	admin.expect("GET", checkPath+"/results?from="+from, "", 400)
	admin.expect("GET", checkPath+"/results?cursor=AAAA", "", 400)
	admin.expect("GET", "/api/v1/checks/"+dev["id"].(string)+"/results", "", 404)
}

// TestServer_HTTPCheckEndToEnd runs an http check against a local server:
// up on 200, down with reason http_status when the server answers 503, and
// the status code is served with the results (ADR 0020).
func TestServer_HTTPCheckEndToEnd(t *testing.T) {
	admin := startMonitoring(t)
	var failing atomic.Bool
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if failing.Load() || r.URL.Path != "/health" {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(target.Close)
	port := target.Listener.Addr().(*net.TCPAddr).Port

	dev := admin.expect("POST", "/api/v1/devices",
		`{"networkId":"`+defaultNetwork+`","name":"web","host":"127.0.0.1","type":"server","method":"agentless"}`, 201)
	chk := admin.expect("POST", "/api/v1/devices/"+dev["id"].(string)+"/checks",
		`{"type":"http","scheme":"http","port":`+strconv.Itoa(port)+`,"path":"/health",`+
			`"intervalSeconds":10,"timeoutSeconds":2,"failThreshold":1,"recoverThreshold":1}`, 201)
	if chk["path"] != "/health" || chk["scheme"] != "http" || chk["expectedStatusMax"] != float64(399) {
		t.Fatalf("created check = %v", chk)
	}
	checkPath := "/api/v1/checks/" + chk["id"].(string)

	waitStatus(t, admin, checkPath, "up", 8*time.Second)
	first := admin.expect("GET", checkPath+"/results", "", 200)["items"].([]any)[0].(map[string]any)
	if first["outcome"] != "ok" || first["httpStatus"] != float64(200) || first["latencyMs"] == nil || first["tlsCertExpiresAt"] != nil {
		t.Fatalf("result = %v", first)
	}

	failing.Store(true)
	waitStatus(t, admin, checkPath, "down", 15*time.Second)
	tr := admin.expect("GET", checkPath+"/transitions?limit=1", "", 200)["items"].([]any)
	if len(tr) != 1 || tr[0].(map[string]any)["reason"] != "http_status" {
		t.Fatalf("latest transition = %v, want down with reason http_status", tr)
	}
	latest := admin.expect("GET", checkPath+"/results?limit=1", "", 200)["items"].([]any)[0].(map[string]any)
	if latest["outcome"] != "fail" || latest["httpStatus"] != float64(503) {
		t.Fatalf("latest result = %v, want fail with status 503", latest)
	}
}

// startMonitoring starts the app with its engine on a fresh schema (loopback
// allowed: development) and returns a signed-in admin client.
func startMonitoring(t *testing.T) *client {
	t.Helper()
	pool := dbtest.New(t)
	cfg := config.Config{JWTSecret: []byte("0123456789abcdef0123456789abcdef"), Environment: config.EnvDevelopment, EngineWorkers: 16}
	a, err := newApp(pool, cfg, slog.New(slog.DiscardHandler), metrics.New("test"), time.Now,
		func(c *engine.Config) { c.NoStagger, c.Holder = true, "e2e" })
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	if err := a.maintenance.RunNow(ctx, checks.TaskPartitions); err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() { defer close(done); a.engine.Run(ctx) }()
	t.Cleanup(func() { cancel(); <-done })
	srv := httptest.NewServer(a.handler)
	t.Cleanup(srv.Close)

	admin := newClient(t, srv.URL)
	creds := `{"email":"admin@example.com","password":"` + adminPassword + `"}`
	admin.expect("POST", "/api/v1/auth/register", creds, 201)
	admin.expect("POST", "/api/v1/auth/login", creds, 200)
	return admin
}

// waitStatus polls a check until its state is want or the deadline passes.
func waitStatus(t *testing.T, c *client, path, want string, within time.Duration) {
	t.Helper()
	deadline := time.Now().Add(within)
	var last any
	for time.Now().Before(deadline) {
		_, body := c.do("GET", path, "")
		if st, ok := body["state"].(map[string]any); ok {
			if last = st; st["status"] == want {
				return
			}
		}
		time.Sleep(200 * time.Millisecond)
	}
	t.Fatalf("check %s did not become %s within %s; last state %s", path, want, within, fmt.Sprint(last))
}
