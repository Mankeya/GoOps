//go:build integration

package main

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/Mankeya/goops/internal/checks"
	"github.com/Mankeya/goops/internal/platform/config"
	"github.com/Mankeya/goops/internal/platform/db/dbtest"
	"github.com/Mankeya/goops/internal/platform/id"
	"github.com/Mankeya/goops/internal/platform/metrics"
)

const (
	defaultNetwork = "00000000-0000-7000-8000-000000000001"
	adminPassword  = "correct horse battery"
)

type client struct {
	t    *testing.T
	base string
	http *http.Client
}

func newClient(t *testing.T, base string) *client {
	t.Helper()
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	return &client{t: t, base: base, http: &http.Client{Jar: jar}}
}

// do sends a request and returns the status and decoded JSON body.
func (c *client) do(method, path, body string) (int, map[string]any) {
	c.t.Helper()
	req, err := http.NewRequestWithContext(context.Background(), method, c.base+path, strings.NewReader(body))
	if err != nil {
		c.t.Fatal(err)
	}
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.http.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	raw, _ := io.ReadAll(resp.Body)
	var out map[string]any
	_ = json.Unmarshal(raw, &out)
	return resp.StatusCode, out
}

func (c *client) expect(method, path, body string, want int) map[string]any {
	c.t.Helper()
	got, out := c.do(method, path, body)
	if got != want {
		c.t.Fatalf("%s %s = %d, want %d; body %v", method, path, got, want, out)
	}
	return out
}

func TestServer_EndToEnd(t *testing.T) {
	pool := dbtest.New(t)
	cfg := config.Config{JWTSecret: []byte("0123456789abcdef0123456789abcdef"), Environment: config.EnvDevelopment}
	reg := metrics.New("test")
	a, err := newApp(pool, cfg, slog.New(slog.DiscardHandler), reg, time.Now)
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(a.handler)
	t.Cleanup(srv.Close)

	anon := newClient(t, srv.URL)
	anon.expect("GET", "/healthz", "", 200)
	// Not ready until the result partitions for today and tomorrow exist (ADR 0008).
	anon.expect("GET", "/readyz", "", 503)
	if err := a.maintenance.RunNow(context.Background(), checks.TaskPartitions); err != nil {
		t.Fatal(err)
	}
	anon.expect("GET", "/readyz", "", 200)

	// The web client owns every path the API does not (ADR 0009); unknown API
	// paths stay problem+json 404s and never fall back to the client.
	if code, body := anon.do("GET", "/api/v1/nope", ""); code != 404 || body["code"] != "route.not_found" {
		t.Fatalf("GET /api/v1/nope = %d %v, want 404 route.not_found", code, body)
	}
	req, err := http.NewRequestWithContext(context.Background(), "GET", srv.URL+"/devices/some-id", nil)
	if err != nil {
		t.Fatal(err)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()
	if res.StatusCode != 200 || !strings.HasPrefix(res.Header.Get("Content-Type"), "text/html") ||
		!strings.Contains(res.Header.Get("Content-Security-Policy"), "default-src 'self'") {
		t.Fatalf("GET /devices/some-id = %d %q, CSP %q", res.StatusCode, res.Header.Get("Content-Type"), res.Header.Get("Content-Security-Policy"))
	}

	// Bootstrap: first registration creates the admin, the second is refused.
	creds := `{"email":"admin@example.com","password":"` + adminPassword + `"}`
	if u := anon.expect("POST", "/api/v1/auth/register", creds, 201); u["role"] != "admin" {
		t.Fatalf("first user role = %v", u["role"])
	}
	anon.expect("POST", "/api/v1/auth/register", `{"email":"x@example.com","password":"`+adminPassword+`"}`, 403)

	admin := newClient(t, srv.URL)
	if s := admin.expect("POST", "/api/v1/auth/login", creds, 200); s["accessToken"] != nil || s["refreshToken"] != nil {
		t.Fatal("tokens must not be in the response body")
	}
	admin.expect("GET", "/api/v1/auth/me", "", 200)

	dev := admin.expect("POST", "/api/v1/devices",
		`{"networkId":"`+defaultNetwork+`","name":"core-sw-01","host":"10.0.0.1","type":"switch","method":"agentless"}`, 201)
	devicePath := "/api/v1/devices/" + dev["id"].(string)
	admin.expect("POST", "/api/v1/devices",
		`{"networkId":"`+defaultNetwork+`","name":"dup","host":"10.0.0.1","type":"server","method":"agent"}`, 409)
	if list := admin.expect("GET", "/api/v1/devices?limit=10", "", 200); len(list["items"].([]any)) != 1 {
		t.Fatalf("device list = %v", list)
	}
	admin.expect("PATCH", devicePath, `{"name":"core-sw-01b"}`, 200)
	admin.expect("GET", "/api/v1/devices/not-a-uuid", "", 400)
	net := admin.expect("POST", "/api/v1/networks", `{"name":"branch-poa"}`, 201)
	admin.expect("GET", "/api/v1/networks/"+net["id"].(string), "", 200)

	// Checks (ADR 0017): defaults come from the device, one icmp per device,
	// a metadata address is refused by the outbound policy.
	chk := admin.expect("POST", devicePath+"/checks", `{"type":"icmp"}`, 201)
	checkPath := "/api/v1/checks/" + chk["id"].(string)
	if chk["intervalSeconds"] != float64(60) || chk["state"].(map[string]any)["status"] != "unknown" {
		t.Fatalf("new check = %v", chk)
	}
	admin.expect("POST", devicePath+"/checks", `{"type":"icmp"}`, 409)
	admin.expect("POST", devicePath+"/checks", `{"type":"tcp","port":443,"intervalSeconds":30}`, 201)
	if list := admin.expect("GET", devicePath+"/checks", "", 200); len(list["items"].([]any)) != 2 {
		t.Fatalf("check list = %v", list)
	}
	admin.expect("PATCH", checkPath, `{"failThreshold":5}`, 200)
	meta := admin.expect("POST", "/api/v1/devices",
		`{"networkId":"`+defaultNetwork+`","name":"metadata","host":"169.254.169.254","type":"other","method":"agentless"}`, 201)
	admin.expect("POST", "/api/v1/devices/"+meta["id"].(string)+"/checks", `{"type":"icmp"}`, 422)

	// A read-only user (created out of band; user management is a later feature).
	hash, _ := bcrypt.GenerateFromPassword([]byte(adminPassword), bcrypt.MinCost)
	if _, err := pool.Exec(context.Background(),
		`INSERT INTO users (id, email, password_hash, role) VALUES ($1, 'viewer@example.com', $2, 'user')`,
		id.New(), string(hash)); err != nil {
		t.Fatal(err)
	}
	viewer := newClient(t, srv.URL)
	viewer.expect("POST", "/api/v1/auth/login", `{"email":"viewer@example.com","password":"`+adminPassword+`"}`, 200)

	// Authorization matrix: every protected operation x {anonymous, user}.
	type op struct {
		method, path, body string
		write              bool
	}
	ops := []op{
		{"GET", "/api/v1/auth/me", "", false},
		{"GET", "/api/v1/networks", "", false},
		{"POST", "/api/v1/networks", `{"name":"other"}`, true},
		{"GET", "/api/v1/networks/" + defaultNetwork, "", false},
		{"GET", "/api/v1/devices", "", false},
		{"POST", "/api/v1/devices", `{"networkId":"` + defaultNetwork + `","name":"x","host":"10.0.0.99","type":"server","method":"agent"}`, true},
		{"GET", devicePath, "", false},
		{"PATCH", devicePath, `{"name":"y"}`, true},
		{"GET", devicePath + "/checks", "", false},
		{"POST", devicePath + "/checks", `{"type":"tcp","port":22}`, true},
		{"GET", checkPath, "", false},
		{"GET", checkPath + "/results", "", false},
		{"GET", checkPath + "/rollups", "", false},
		{"GET", checkPath + "/transitions", "", false},
		{"GET", "/api/v1/probe", "", false},
		{"PATCH", checkPath, `{"enabled":false}`, true},
		{"DELETE", checkPath, "", true},
		{"DELETE", devicePath, "", true},
	}
	for _, o := range ops {
		anon.expect(o.method, o.path, o.body, 401)
		want := 200
		if o.write {
			want = 403
		}
		viewer.expect(o.method, o.path, o.body, want)
	}

	// Refresh rotation; replaying the old refresh token kills the session.
	thief := newClient(t, srv.URL)
	thief.http.Jar = cloneJar(t, admin, srv.URL)
	admin.expect("POST", "/api/v1/auth/refresh", "", 200)
	admin.expect("GET", "/api/v1/auth/me", "", 200)
	thief.expect("POST", "/api/v1/auth/refresh", "", 401)
	admin.expect("POST", "/api/v1/auth/refresh", "", 401)

	admin2 := newClient(t, srv.URL)
	admin2.expect("POST", "/api/v1/auth/login", creds, 200)
	admin2.expect("DELETE", devicePath, "", 204)
	admin2.expect("GET", checkPath, "", 404) // checks are deleted with their device
	admin2.expect("POST", "/api/v1/auth/logout", "", 204)
	admin2.expect("POST", "/api/v1/auth/refresh", "", 401)

	// Platform metrics (ADR 0015): requests are labelled by route pattern.
	if n, ok := reg.Value("goops_http_requests_total",
		map[string]string{"route": "/api/v1/devices/{deviceId}", "method": "GET", "code_class": "2xx"}); !ok || n < 1 {
		t.Fatalf("device GET requests metric = %v, %v", n, ok)
	}
}

// cloneJar copies the cookies of c (simulates a stolen refresh token).
func cloneJar(t *testing.T, c *client, base string) http.CookieJar {
	t.Helper()
	jar, _ := cookiejar.New(nil)
	for _, path := range []string{"/api/v1", "/api/v1/auth"} {
		req, _ := http.NewRequest("GET", base+path+"/x", nil)
		u := req.URL
		jar.SetCookies(u, c.http.Jar.Cookies(u))
	}
	return jar
}
