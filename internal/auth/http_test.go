package auth

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Mankeya/goops/internal/platform/httpserver"
)

func cookieByName(rec *httptest.ResponseRecorder, name string) *http.Cookie {
	for _, c := range rec.Result().Cookies() {
		if c.Name == name {
			return c
		}
	}
	return nil
}

func TestHandler_LoginSetsHardenedCookiesOnly(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.registerAdmin(t)
	h := NewHandler(f.svc, true)

	rec := httptest.NewRecorder()
	r := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login",
		strings.NewReader(`{"email":"admin@example.com","password":"`+password+`"}`))
	r.Header.Set("Content-Type", "application/json")
	h.Login(rec, r)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body %s", rec.Code, rec.Body)
	}
	access, refresh := cookieByName(rec, httpserver.AccessCookie), cookieByName(rec, refreshCookie)
	if access == nil || refresh == nil {
		t.Fatal("both cookies must be set")
	}
	for _, c := range []*http.Cookie{access, refresh} {
		if !c.HttpOnly || !c.Secure || c.SameSite != http.SameSiteStrictMode {
			t.Fatalf("cookie %s not hardened: %+v", c.Name, c)
		}
		if strings.Contains(rec.Body.String(), c.Value) {
			t.Fatalf("token %s leaked in the response body", c.Name)
		}
	}
	if access.Path != "/api/v1" || refresh.Path != "/api/v1/auth" {
		t.Fatalf("cookie paths = %q / %q", access.Path, refresh.Path)
	}
}

func TestHandler_Errors(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.registerAdmin(t)
	h := NewHandler(f.svc, false)

	tests := []struct {
		name string
		call func(http.ResponseWriter, *http.Request)
		body string
		want int
	}{
		{"register closed", h.Register, `{"email":"b@example.com","password":"` + password + `"}`, 403},
		{"register unknown field", h.Register, `{"email":"b@example.com","password":"x","role":"admin"}`, 400},
		{"login wrong password", h.Login, `{"email":"admin@example.com","password":"nope nope nope"}`, 401},
		{"refresh without cookie", h.Refresh, ``, 401},
		{"logout without cookie", h.Logout, ``, 204},
		{"me anonymous", h.GetMe, ``, 401},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/x", strings.NewReader(tc.body))
			req.Header.Set("Content-Type", "application/json")
			tc.call(rec, req)
			if rec.Code != tc.want {
				t.Fatalf("status = %d, want %d; body %s", rec.Code, tc.want, rec.Body)
			}
		})
	}
}

func TestHandler_RateLimitSetsRetryAfter(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	h := NewHandler(f.svc, false)
	var rec *httptest.ResponseRecorder
	for range registerPerIP + 1 {
		rec = httptest.NewRecorder()
		r := httptest.NewRequest(http.MethodPost, "/api/v1/auth/register", strings.NewReader(`{"email":"bad@example.com","password":"x"}`))
		r.Header.Set("Content-Type", "application/json")
		h.Register(rec, r)
	}
	if rec.Code != http.StatusTooManyRequests || rec.Header().Get("Retry-After") == "" {
		t.Fatalf("status = %d, Retry-After = %q", rec.Code, rec.Header().Get("Retry-After"))
	}
}
