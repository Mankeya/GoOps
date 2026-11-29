package httpserver

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/Mankeya/goops/internal/platform/audit"
	"github.com/Mankeya/goops/internal/platform/principal"
	"github.com/Mankeya/goops/internal/platform/validation"
)

func TestDecodeJSON(t *testing.T) {
	t.Parallel()
	type body struct {
		Name string `json:"name"`
	}
	const js = "application/json"
	tests := []struct {
		name        string
		contentType string
		in          string
		wantErr     bool
	}{
		{"valid", js, `{"name":"a"}`, false},
		{"valid with charset", "application/json; charset=utf-8", `{"name":"a"}`, false},
		{"form content type (CSRF)", "text/plain", `{"name":"a"}`, true},
		{"missing content type", "", `{"name":"a"}`, true},
		{"unknown field", js, `{"name":"a","admin":true}`, true},
		{"trailing data", js, `{"name":"a"}{"name":"b"}`, true},
		{"not json", js, `name=a`, true},
		{"too large", js, `{"name":"` + strings.Repeat("a", MaxBodyBytes) + `"}`, true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			r := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(tc.in))
			r.Header.Set("Content-Type", tc.contentType)
			var b body
			err := DecodeJSON(httptest.NewRecorder(), r, &b)
			if tc.wantErr != (err != nil) {
				t.Fatalf("DecodeJSON(%.40q) error = %v, wantErr %v", tc.in, err, tc.wantErr)
			}
			if err != nil && !errors.Is(err, ErrBadBody) {
				t.Fatalf("error %v does not wrap ErrBadBody", err)
			}
		})
	}
}

func TestWriteError_MapsSharedErrors(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name       string
		err        error
		wantStatus int
		wantCode   string
	}{
		{"validation", validation.Errors{{Field: "host", Code: "host.invalid", Message: "bad"}}, 400, "validation.failed"},
		{"bad body", fmt.Errorf("%w: eof", ErrBadBody), 400, "request.malformed"},
		{"unauthenticated", fmt.Errorf("x: %w", principal.ErrUnauthenticated), 401, "auth.unauthenticated"},
		{"forbidden", principal.ErrForbidden, 403, "auth.forbidden"},
		{"internal", errors.New("pq: secret table detail"), 500, "server.error"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			rec := httptest.NewRecorder()
			r := httptest.NewRequest(http.MethodGet, "/api/v1/devices", nil)
			r = r.WithContext(context.WithValue(r.Context(), requestIDKey{}, "req-1"))
			WriteError(rec, r, tc.err)

			if rec.Code != tc.wantStatus {
				t.Fatalf("status = %d, want %d", rec.Code, tc.wantStatus)
			}
			if ct := rec.Header().Get("Content-Type"); ct != "application/problem+json" {
				t.Fatalf("content-type = %q", ct)
			}
			var p Problem
			if err := json.Unmarshal(rec.Body.Bytes(), &p); err != nil {
				t.Fatal(err)
			}
			if p.Code != tc.wantCode || p.Status != tc.wantStatus || p.RequestID != "req-1" || p.Title == "" {
				t.Fatalf("problem = %+v", p)
			}
			if strings.Contains(rec.Body.String(), "secret table") {
				t.Fatal("internal error details leaked to the client")
			}
		})
	}
}

func TestRequestID(t *testing.T) {
	t.Parallel()
	var seen string
	h := RequestID(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { seen = RequestIDFrom(r.Context()) }))

	r := httptest.NewRequest(http.MethodGet, "/", nil)
	r.Header.Set("X-Request-Id", "abc-123")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)
	if seen != "abc-123" || rec.Header().Get("X-Request-Id") != "abc-123" {
		t.Fatalf("well-formed id not reused: %q", seen)
	}

	r = httptest.NewRequest(http.MethodGet, "/", nil)
	r.Header.Set("X-Request-Id", "bad id\nwith newline")
	h.ServeHTTP(httptest.NewRecorder(), r)
	if !validRequestID.MatchString(seen) || seen == "bad id\nwith newline" {
		t.Fatalf("malformed id not replaced: %q", seen)
	}
}

type fakeTokens map[string]principal.Principal

func (f fakeTokens) AuthenticateToken(_ context.Context, token string) (principal.Principal, error) {
	if p, ok := f[token]; ok {
		return p, nil
	}
	return principal.Principal{}, errors.New("invalid")
}

func TestAuthenticate_AttachesPrincipalOnlyForValidCookie(t *testing.T) {
	t.Parallel()
	admin := principal.Principal{UserID: uuid.New(), Role: principal.RoleAdmin}
	mw := Authenticate(fakeTokens{"good": admin})
	tests := []struct {
		name   string
		cookie string
		want   bool
	}{
		{"no cookie", "", false},
		{"invalid", "forged", false},
		{"valid", "good", true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var got bool
			h := mw(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
				p, ok := principal.From(r.Context())
				got = ok && p == admin
			}))
			r := httptest.NewRequest(http.MethodGet, "/api/v1/devices", nil)
			if tc.cookie != "" {
				r.AddCookie(&http.Cookie{Name: AccessCookie, Value: tc.cookie})
			}
			h.ServeHTTP(httptest.NewRecorder(), r)
			if got != tc.want {
				t.Fatalf("principal attached = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestMiddleware_ClientIPRecoverAndHeaders(t *testing.T) {
	t.Parallel()
	var ip string
	h := Chain(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		ip = audit.SourceIP(r.Context()).String()
		panic("boom")
	}), RequestID, Recover, SecurityHeaders, ClientIP)

	r := httptest.NewRequest(http.MethodGet, "/api/v1/devices", nil)
	r.RemoteAddr = "[::ffff:10.1.2.3]:5555"
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)

	if ip != "10.1.2.3" {
		t.Fatalf("client ip = %q, want 10.1.2.3", ip)
	}
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status after panic = %d, want 500", rec.Code)
	}
	for k, want := range map[string]string{"X-Content-Type-Options": "nosniff", "Cache-Control": "no-store"} {
		if got := rec.Header().Get(k); got != want {
			t.Fatalf("%s = %q, want %q", k, got, want)
		}
	}
}
