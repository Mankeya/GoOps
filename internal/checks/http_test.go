package checks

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

func TestHandler_StatusCodes(t *testing.T) {
	t.Parallel()
	svc, _, _ := newService()
	h := NewHandler(svc)
	existing, err := svc.Create(as(principal.RoleAdmin), testDevice.ID, CreateInput{Type: TypeICMP})
	if err != nil {
		t.Fatal(err)
	}
	onDevice := func(id uuid.UUID) func(w http.ResponseWriter, r *http.Request) {
		return func(w http.ResponseWriter, r *http.Request) { h.CreateDeviceCheck(w, r, id) }
	}
	onCheck := func(call func(http.ResponseWriter, *http.Request, gen.CheckId), id uuid.UUID) func(w http.ResponseWriter, r *http.Request) {
		return func(w http.ResponseWriter, r *http.Request) { call(w, r, id) }
	}

	tests := []struct {
		name     string
		role     principal.Role // "" = anonymous
		call     func(w http.ResponseWriter, r *http.Request)
		body     string
		want     int
		wantCode string
	}{
		{"create ok", principal.RoleAdmin, onDevice(testDevice.ID), `{"type":"tcp","port":22}`, 201, ""},
		{"create duplicate", principal.RoleAdmin, onDevice(testDevice.ID), `{"type":"icmp"}`, 409, "check.duplicate"},
		{"create unknown field", principal.RoleAdmin, onDevice(testDevice.ID), `{"type":"icmp","state":{}}`, 400, "request.malformed"},
		{"create invalid", principal.RoleAdmin, onDevice(testDevice.ID), `{"type":"tcp"}`, 400, "validation.failed"},
		{"create unknown device", principal.RoleAdmin, onDevice(uuid.New()), `{"type":"icmp"}`, 404, "device.not_found"},
		{"create denied target", principal.RoleAdmin, onDevice(deniedDevice.ID), `{"type":"icmp"}`, 422, "check.target_denied"},
		{"create as user", principal.RoleUser, onDevice(testDevice.ID), `{"type":"tcp","port":80}`, 403, "auth.forbidden"},
		{"create anonymous", "", onDevice(testDevice.ID), `{"type":"tcp","port":80}`, 401, "auth.unauthenticated"},
		{"get ok", principal.RoleUser, onCheck(h.GetCheck, existing.ID), "", 200, ""},
		{"get missing", principal.RoleUser, onCheck(h.GetCheck, uuid.New()), "", 404, "check.not_found"},
		{"patch empty", principal.RoleAdmin, onCheck(h.UpdateCheck, existing.ID), `{}`, 400, "validation.failed"},
		{"patch type rejected", principal.RoleAdmin, onCheck(h.UpdateCheck, existing.ID), `{"type":"tcp"}`, 400, "request.malformed"},
		{"patch ok", principal.RoleAdmin, onCheck(h.UpdateCheck, existing.ID), `{"enabled":false}`, 200, ""},
		{"list ok", principal.RoleUser, func(w http.ResponseWriter, r *http.Request) {
			h.ListDeviceChecks(w, r, testDevice.ID, gen.ListDeviceChecksParams{})
		}, "", 200, ""},
		{"list unknown device", principal.RoleUser, func(w http.ResponseWriter, r *http.Request) {
			h.ListDeviceChecks(w, r, uuid.New(), gen.ListDeviceChecksParams{})
		}, "", 404, "device.not_found"},
		{"list bad limit", principal.RoleUser, func(w http.ResponseWriter, r *http.Request) {
			h.ListDeviceChecks(w, r, testDevice.ID, gen.ListDeviceChecksParams{Limit: ptr(500)})
		}, "", 400, "validation.failed"},
		{"delete as user", principal.RoleUser, onCheck(h.DeleteCheck, existing.ID), "", 403, "auth.forbidden"},
		{"delete missing", principal.RoleAdmin, onCheck(h.DeleteCheck, uuid.New()), "", 404, "check.not_found"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			r := httptest.NewRequest(http.MethodPost, "/api/v1/checks", strings.NewReader(tc.body))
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

func TestHandler_CreateResponse(t *testing.T) {
	t.Parallel()
	svc, _, _ := newService()
	h := NewHandler(svc)
	r := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"type":"icmp"}`))
	r.Header.Set("Content-Type", "application/json")
	r = r.WithContext(principal.With(r.Context(), principal.Principal{UserID: uuid.New(), Role: principal.RoleAdmin}))
	rec := httptest.NewRecorder()
	h.CreateDeviceCheck(rec, r, testDevice.ID)
	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, body %s", rec.Code, rec.Body)
	}

	var got map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if loc := rec.Header().Get("Location"); loc != "/api/v1/checks/"+got["id"].(string) {
		t.Fatalf("Location = %q", loc)
	}
	if _, ok := got["port"]; ok {
		t.Fatal("icmp check must not carry port")
	}
	if got["echoes"] != float64(3) {
		t.Fatalf("echoes = %v, want 3", got["echoes"])
	}
	state := got["state"].(map[string]any)
	for _, k := range []string{"reason", "lastResultAt", "lastOutcome", "latencyMs"} {
		if v, ok := state[k]; !ok || v != nil {
			t.Fatalf("state.%s = %v (present %v), want explicit null", k, v, ok)
		}
	}
	if state["status"] != "unknown" {
		t.Fatalf("state.status = %v", state["status"])
	}
}
