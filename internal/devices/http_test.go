package devices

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
	existing, err := svc.Create(as(principal.RoleAdmin), validInput())
	if err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name     string
		role     principal.Role // "" = anonymous
		call     func(w http.ResponseWriter, r *http.Request)
		body     string
		want     int
		wantCode string
	}{
		{"create ok", principal.RoleAdmin, h.CreateDevice,
			`{"networkId":"00000000-0000-7000-8000-000000000001","name":"fw","host":"10.0.0.254","type":"firewall","method":"agentless"}`, 201, ""},
		{"create duplicate", principal.RoleAdmin, h.CreateDevice,
			`{"networkId":"00000000-0000-7000-8000-000000000001","name":"dup","host":"10.0.0.1","type":"server","method":"agent"}`, 409, "device.host_conflict"},
		{"create unknown field", principal.RoleAdmin, h.CreateDevice, `{"name":"x","status":"up"}`, 400, "request.malformed"},
		{"create invalid", principal.RoleAdmin, h.CreateDevice,
			`{"networkId":"00000000-0000-7000-8000-000000000001","name":"x","host":"not a host","type":"server","method":"agent"}`, 400, "validation.failed"},
		{"create unknown network", principal.RoleAdmin, h.CreateDevice,
			`{"networkId":"` + uuid.NewString() + `","name":"x","host":"10.1.1.1","type":"server","method":"agent"}`, 400, "validation.failed"},
		{"create as user", principal.RoleUser, h.CreateDevice,
			`{"networkId":"00000000-0000-7000-8000-000000000001","name":"x","host":"10.1.1.1","type":"server","method":"agent"}`, 403, "auth.forbidden"},
		{"create anonymous", "", h.CreateDevice, `{}`, 401, "auth.unauthenticated"},
		{"get missing", principal.RoleUser, func(w http.ResponseWriter, r *http.Request) { h.GetDevice(w, r, uuid.New()) }, "", 404, "device.not_found"},
		{"get ok", principal.RoleUser, func(w http.ResponseWriter, r *http.Request) { h.GetDevice(w, r, existing.ID) }, "", 200, ""},
		{"patch empty", principal.RoleAdmin, func(w http.ResponseWriter, r *http.Request) { h.UpdateDevice(w, r, existing.ID) }, `{}`, 400, "validation.failed"},
		{"patch status rejected", principal.RoleAdmin, func(w http.ResponseWriter, r *http.Request) { h.UpdateDevice(w, r, existing.ID) }, `{"status":"up"}`, 400, "request.malformed"},
		{"list bad limit", principal.RoleUser, func(w http.ResponseWriter, r *http.Request) {
			h.ListDevices(w, r, gen.ListDevicesParams{Limit: ptr(500)})
		}, "", 400, "validation.failed"},
		{"list bad status", principal.RoleUser, func(w http.ResponseWriter, r *http.Request) {
			h.ListDevices(w, r, gen.ListDevicesParams{Status: ptr(gen.DeviceStatus("broken"))})
		}, "", 400, "validation.failed"},
		{"delete as user", principal.RoleUser, func(w http.ResponseWriter, r *http.Request) { h.DeleteDevice(w, r, existing.ID) }, "", 403, "auth.forbidden"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			r := httptest.NewRequest(http.MethodPost, "/api/v1/devices", strings.NewReader(tc.body))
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
