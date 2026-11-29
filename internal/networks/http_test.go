package networks

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/Mankeya/goops/internal/api/gen"
	"github.com/Mankeya/goops/internal/platform/httpserver"
	"github.com/Mankeya/goops/internal/platform/principal"
)

func TestHandler(t *testing.T) {
	t.Parallel()
	svc, _ := newService()
	h := NewHandler(svc)
	limit := func(n int) *int { return &n }
	badCursor := "%%%"

	tests := []struct {
		name     string
		role     principal.Role // "" = anonymous
		call     func(w http.ResponseWriter, r *http.Request)
		body     string
		want     int
		wantCode string
	}{
		{"create ok", principal.RoleAdmin, h.CreateNetwork, `{"name":"branch-poa","description":"POA"}`, 201, ""},
		{"create duplicate", principal.RoleAdmin, h.CreateNetwork, `{"name":"default"}`, 409, "network.name_conflict"},
		{"create invalid", principal.RoleAdmin, h.CreateNetwork, `{"name":""}`, 400, "validation.failed"},
		{"create unknown field", principal.RoleAdmin, h.CreateNetwork, `{"name":"x","id":"y"}`, 400, "request.malformed"},
		{"create as user", principal.RoleUser, h.CreateNetwork, `{"name":"x"}`, 403, "auth.forbidden"},
		{"create anonymous", "", h.CreateNetwork, `{"name":"x"}`, 401, "auth.unauthenticated"},
		{"get default", principal.RoleUser, func(w http.ResponseWriter, r *http.Request) { h.GetNetwork(w, r, DefaultID) }, "", 200, ""},
		{"get missing", principal.RoleUser, func(w http.ResponseWriter, r *http.Request) { h.GetNetwork(w, r, uuid.New()) }, "", 404, "network.not_found"},
		{"list ok", principal.RoleUser, func(w http.ResponseWriter, r *http.Request) {
			h.ListNetworks(w, r, gen.ListNetworksParams{Limit: limit(1)})
		}, "", 200, ""},
		{"list bad cursor", principal.RoleUser, func(w http.ResponseWriter, r *http.Request) {
			h.ListNetworks(w, r, gen.ListNetworksParams{Cursor: &badCursor})
		}, "", 400, "validation.failed"},
		{"list anonymous", "", func(w http.ResponseWriter, r *http.Request) {
			h.ListNetworks(w, r, gen.ListNetworksParams{})
		}, "", 401, "auth.unauthenticated"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			r := httptest.NewRequest(http.MethodPost, "/api/v1/networks", strings.NewReader(tc.body))
			r.Header.Set("Content-Type", "application/json")
			if tc.role != "" {
				r = r.WithContext(principal.With(r.Context(), principal.Principal{UserID: uuid.New(), Role: tc.role}))
			}
			rec := httptest.NewRecorder()
			tc.call(rec, r)
			if rec.Code != tc.want {
				t.Fatalf("status = %d, want %d; body %s", rec.Code, tc.want, rec.Body)
			}
			if tc.wantCode == "" {
				return
			}
			var p httpserver.Problem
			if err := json.Unmarshal(rec.Body.Bytes(), &p); err != nil || p.Code != tc.wantCode {
				t.Fatalf("problem code = %q (%v), want %q", p.Code, err, tc.wantCode)
			}
		})
	}
}

func TestHandler_CreateSetsLocationAndListPaginates(t *testing.T) {
	t.Parallel()
	svc, _ := newService()
	h := NewHandler(svc)
	admin := principal.With(t.Context(), principal.Principal{UserID: uuid.New(), Role: principal.RoleAdmin})

	r := httptest.NewRequest(http.MethodPost, "/api/v1/networks", strings.NewReader(`{"name":"hq"}`)).WithContext(admin)
	r.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.CreateNetwork(rec, r)
	var created gen.Network
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	if want := "/api/v1/networks/" + created.Id.String(); rec.Header().Get("Location") != want {
		t.Fatalf("Location = %q, want %q", rec.Header().Get("Location"), want)
	}

	one := 1
	rec = httptest.NewRecorder()
	h.ListNetworks(rec, httptest.NewRequest(http.MethodGet, "/api/v1/networks", nil).WithContext(admin), gen.ListNetworksParams{Limit: &one})
	var page gen.NetworkList
	if err := json.Unmarshal(rec.Body.Bytes(), &page); err != nil {
		t.Fatal(err)
	}
	if len(page.Items) != 1 || page.NextCursor == nil {
		t.Fatalf("page = %+v, want 1 item and a next cursor", page)
	}
}
