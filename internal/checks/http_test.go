package checks

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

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
		{"create http ok", principal.RoleAdmin, onDevice(testDevice.ID), `{"type":"http","scheme":"https","path":"/health"}`, 201, ""},
		{"create http other path", principal.RoleAdmin, onDevice(testDevice.ID), `{"type":"http","scheme":"https","path":"/ready"}`, 201, ""},
		{"create http duplicate", principal.RoleAdmin, onDevice(testDevice.ID), `{"type":"http","scheme":"https","path":"/health"}`, 409, "check.duplicate"},
		{"create http without scheme", principal.RoleAdmin, onDevice(testDevice.ID), `{"type":"http"}`, 400, "validation.failed"},
		{"create http bad scheme", principal.RoleAdmin, onDevice(testDevice.ID), `{"type":"http","scheme":"ftp"}`, 400, "validation.failed"},
		{"create tcp with path", principal.RoleAdmin, onDevice(testDevice.ID), `{"type":"tcp","port":8080,"path":"/"}`, 400, "validation.failed"},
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
		{"results ok", principal.RoleUser, func(w http.ResponseWriter, r *http.Request) {
			h.ListCheckResults(w, r, existing.ID, gen.ListCheckResultsParams{})
		}, "", 200, ""},
		{"results window and limit invalid", principal.RoleUser, func(w http.ResponseWriter, r *http.Request) {
			h.ListCheckResults(w, r, existing.ID, gen.ListCheckResultsParams{From: ptr(fixedNow.Add(-72 * time.Hour)), Limit: ptr(5000)})
		}, "", 400, "validation.failed"},
		{"results missing check", principal.RoleUser, func(w http.ResponseWriter, r *http.Request) {
			h.ListCheckResults(w, r, uuid.New(), gen.ListCheckResultsParams{})
		}, "", 404, "check.not_found"},
		{"results anonymous", "", func(w http.ResponseWriter, r *http.Request) {
			h.ListCheckResults(w, r, existing.ID, gen.ListCheckResultsParams{})
		}, "", 401, "auth.unauthenticated"},
		{"rollups ok", principal.RoleUser, func(w http.ResponseWriter, r *http.Request) {
			h.ListCheckRollups(w, r, existing.ID, gen.ListCheckRollupsParams{})
		}, "", 200, ""},
		{"rollups window too long", principal.RoleUser, func(w http.ResponseWriter, r *http.Request) {
			h.ListCheckRollups(w, r, existing.ID, gen.ListCheckRollupsParams{From: ptr(fixedNow.Add(-40 * 24 * time.Hour))})
		}, "", 400, "validation.failed"},
		{"rollups missing check", principal.RoleUser, func(w http.ResponseWriter, r *http.Request) {
			h.ListCheckRollups(w, r, uuid.New(), gen.ListCheckRollupsParams{})
		}, "", 404, "check.not_found"},
		{"transitions ok", principal.RoleUser, func(w http.ResponseWriter, r *http.Request) {
			h.ListCheckTransitions(w, r, existing.ID, gen.ListCheckTransitionsParams{})
		}, "", 200, ""},
		{"transitions bad cursor", principal.RoleUser, func(w http.ResponseWriter, r *http.Request) {
			h.ListCheckTransitions(w, r, existing.ID, gen.ListCheckTransitionsParams{Cursor: ptr("AAAA")})
		}, "", 400, "validation.failed"},
		{"transitions missing check", principal.RoleUser, func(w http.ResponseWriter, r *http.Request) {
			h.ListCheckTransitions(w, r, uuid.New(), gen.ListCheckTransitionsParams{})
		}, "", 404, "check.not_found"},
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

func TestHandler_HTTPCheckBody(t *testing.T) {
	t.Parallel()
	svc, _, _ := newService()
	h := NewHandler(svc)
	create := func(body string) map[string]any {
		t.Helper()
		r := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body))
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
		return got
	}

	https := create(`{"type":"http","scheme":"https","tlsVerify":false}`)
	want := map[string]any{
		"scheme": "https", "port": float64(443), "path": "/", "tlsVerify": false,
		"expectedStatusMin": float64(200), "expectedStatusMax": float64(399),
	}
	for k, v := range want {
		if https[k] != v {
			t.Fatalf("https %s = %v, want %v", k, https[k], v)
		}
	}
	if _, ok := https["echoes"]; ok {
		t.Fatal("http check must not carry echoes")
	}

	plain := create(`{"type":"http","scheme":"http","port":8080,"path":"/status","expectedStatusMax":299}`)
	if plain["port"] != float64(8080) || plain["path"] != "/status" || plain["expectedStatusMax"] != float64(299) {
		t.Fatalf("http = %v", plain)
	}
	if _, ok := plain["tlsVerify"]; ok {
		t.Fatal("plain http check must not carry tlsVerify")
	}
	tcp := create(`{"type":"tcp","port":22}`)
	for _, k := range []string{"scheme", "path", "tlsVerify", "expectedStatusMin", "expectedStatusMax"} {
		if _, ok := tcp[k]; ok {
			t.Fatalf("tcp check must not carry %s", k)
		}
	}
}

func TestHandler_ResultsBody(t *testing.T) {
	t.Parallel()
	svc, st, _ := newService()
	h := NewHandler(svc)
	c, err := svc.Create(as(principal.RoleAdmin), testDevice.ID, CreateInput{Type: TypeICMP})
	if err != nil {
		t.Fatal(err)
	}
	reason, ip, lat := ReasonNoReply, "10.0.0.1", 1.25
	st.results = []Result{
		{At: fixedNow.Add(-time.Second), Outcome: OutcomeOK, LatencyMs: &lat, ResolvedIP: &ip},
		{At: fixedNow.Add(-2 * time.Second), Outcome: OutcomeFail, Reason: &reason, DNSStale: true},
	}
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	r = r.WithContext(principal.With(r.Context(), principal.Principal{UserID: uuid.New(), Role: principal.RoleUser}))
	rec := httptest.NewRecorder()
	h.ListCheckResults(rec, r, c.ID, gen.ListCheckResultsParams{Limit: ptr(1)})
	var got gen.CheckResultList
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || rec.Code != 200 {
		t.Fatalf("status %d, %v", rec.Code, err)
	}
	if len(got.Items) != 1 || got.NextCursor == nil || *got.Items[0].LatencyMs != lat || *got.Items[0].ResolvedIp != ip || got.Items[0].Reason != nil {
		t.Fatalf("page = %+v", got)
	}
	// Explicit nulls for unmeasured metrics, as the contract requires.
	var raw map[string][]map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &raw)
	for _, k := range []string{"reason", "rttMinMs", "rttMaxMs", "jitterMs", "lossPct", "httpStatus", "tlsCertExpiresAt"} {
		if v, ok := raw["items"][0][k]; !ok || v != nil {
			t.Fatalf("%s = %v (present %v), want explicit null", k, v, ok)
		}
	}
}
