package checks

import (
	"errors"
	"net/http"

	"github.com/Mankeya/goops/internal/api/gen"
	"github.com/Mankeya/goops/internal/platform/httpserver"
	"github.com/Mankeya/goops/internal/platform/page"
	"github.com/Mankeya/goops/internal/platform/validation"
)

// Handler implements the checks operations of gen.ServerInterface.
type Handler struct {
	svc *Service
}

// NewHandler returns the HTTP adapter for svc.
func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

// ListDeviceChecks handles GET /api/v1/devices/{deviceId}/checks.
func (h *Handler) ListDeviceChecks(w http.ResponseWriter, r *http.Request, deviceID gen.DeviceId, params gen.ListDeviceChecksParams) {
	req, err := page.Parse(params.Limit, params.Cursor)
	if err != nil {
		writeError(w, r, err)
		return
	}
	p, err := h.svc.ListByDevice(r.Context(), deviceID, req)
	if err != nil {
		writeError(w, r, err)
		return
	}
	out := gen.CheckList{Items: make([]gen.Check, len(p.Items)), NextCursor: p.NextCursor}
	for i, c := range p.Items {
		out.Items[i] = toAPI(c)
	}
	httpserver.WriteJSON(w, http.StatusOK, out)
}

// CreateDeviceCheck handles POST /api/v1/devices/{deviceId}/checks.
func (h *Handler) CreateDeviceCheck(w http.ResponseWriter, r *http.Request, deviceID gen.DeviceId) {
	var body gen.CheckCreate
	if err := httpserver.DecodeJSON(w, r, &body); err != nil {
		writeError(w, r, err)
		return
	}
	c, err := h.svc.Create(r.Context(), deviceID, CreateInput{
		Type: string(body.Type), Port: body.Port, Echoes: body.Echoes,
		HTTP:            httpInput(body.Scheme, body.Path, body.TlsVerify, body.ExpectedStatusMin, body.ExpectedStatusMax),
		IntervalSeconds: body.IntervalSeconds, TimeoutSeconds: body.TimeoutSeconds,
		FailThreshold: body.FailThreshold, RecoverThreshold: body.RecoverThreshold, Enabled: body.Enabled,
	})
	if err != nil {
		writeError(w, r, err)
		return
	}
	w.Header().Set("Location", "/api/v1/checks/"+c.ID.String())
	httpserver.WriteJSON(w, http.StatusCreated, toAPI(c))
}

// GetCheck handles GET /api/v1/checks/{checkId}.
func (h *Handler) GetCheck(w http.ResponseWriter, r *http.Request, checkID gen.CheckId) {
	c, err := h.svc.Get(r.Context(), checkID)
	if err != nil {
		writeError(w, r, err)
		return
	}
	httpserver.WriteJSON(w, http.StatusOK, toAPI(c))
}

// UpdateCheck handles PATCH /api/v1/checks/{checkId}.
func (h *Handler) UpdateCheck(w http.ResponseWriter, r *http.Request, checkID gen.CheckId) {
	var body gen.CheckUpdate
	if err := httpserver.DecodeJSON(w, r, &body); err != nil {
		writeError(w, r, err)
		return
	}
	in := UpdateInput{
		Port: body.Port, Echoes: body.Echoes, IntervalSeconds: body.IntervalSeconds, TimeoutSeconds: body.TimeoutSeconds,
		HTTP:          httpInput(body.Scheme, body.Path, body.TlsVerify, body.ExpectedStatusMin, body.ExpectedStatusMax),
		FailThreshold: body.FailThreshold, RecoverThreshold: body.RecoverThreshold, Enabled: body.Enabled,
	}
	if in == (UpdateInput{}) {
		writeError(w, r, validation.Errors{{Field: "body", Code: "body.empty", Message: "at least one field must be provided"}})
		return
	}
	c, err := h.svc.Update(r.Context(), checkID, in)
	if err != nil {
		writeError(w, r, err)
		return
	}
	httpserver.WriteJSON(w, http.StatusOK, toAPI(c))
}

// DeleteCheck handles DELETE /api/v1/checks/{checkId}.
func (h *Handler) DeleteCheck(w http.ResponseWriter, r *http.Request, checkID gen.CheckId) {
	if err := h.svc.Delete(r.Context(), checkID); err != nil {
		writeError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func toAPI(c Check) gen.Check {
	out := gen.Check{
		Id: c.ID, DeviceId: c.DeviceID, Type: gen.CheckType(c.Type),
		IntervalSeconds: c.IntervalSeconds, TimeoutSeconds: c.TimeoutSeconds,
		FailThreshold: c.FailThreshold, RecoverThreshold: c.RecoverThreshold, Enabled: c.Enabled,
		CreatedAt: c.CreatedAt, UpdatedAt: c.UpdatedAt,
		State: gen.CheckState{
			Status: gen.CheckStatus(c.State.Status), Since: c.State.Since, LastResultAt: c.State.LastResultAt,
			LatencyMs: c.State.LatencyMs, Flapping: c.State.Flapping,
		},
	}
	if c.Port != 0 {
		out.Port = &c.Port
	}
	if c.Echoes != 0 {
		out.Echoes = &c.Echoes
	}
	if c.Type == TypeHTTP {
		h := c.HTTP
		scheme := gen.HttpScheme(h.Scheme)
		out.Scheme, out.Path = &scheme, &h.Path
		out.ExpectedStatusMin, out.ExpectedStatusMax = &h.StatusMin, &h.StatusMax
		if h.Scheme == SchemeHTTPS {
			out.TlsVerify = &h.TLSVerify
		}
	}
	if c.State.Reason != nil {
		reason := gen.CheckReason(*c.State.Reason)
		out.State.Reason = &reason
	}
	if c.State.LastOutcome != nil {
		outcome := gen.CheckOutcome(*c.State.LastOutcome)
		out.State.LastOutcome = &outcome
	}
	return out
}

// httpInput maps the optional http fields of a request body.
func httpInput(scheme *gen.HttpScheme, path *string, tlsVerify *bool, statusMin, statusMax *int) HTTPInput {
	in := HTTPInput{Path: path, TLSVerify: tlsVerify, StatusMin: statusMin, StatusMax: statusMax}
	if scheme != nil {
		s := string(*scheme)
		in.Scheme = &s
	}
	return in
}

func writeError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, ErrNotFound):
		httpserver.WriteProblem(w, r, http.StatusNotFound, "check.not_found", "The check does not exist.", nil)
	case errors.Is(err, ErrDeviceNotFound):
		httpserver.WriteProblem(w, r, http.StatusNotFound, "device.not_found", "The device does not exist.", nil)
	case errors.Is(err, ErrDuplicate):
		httpserver.WriteProblem(w, r, http.StatusConflict, "check.duplicate",
			"The device already has a check with this type, port and path.", nil)
	case errors.Is(err, ErrDeviceLimit):
		httpserver.WriteProblem(w, r, http.StatusUnprocessableEntity, "check.device_limit",
			"The device already has the maximum of 20 checks.", nil)
	case errors.Is(err, ErrCapacityExceeded):
		httpserver.WriteProblem(w, r, http.StatusUnprocessableEntity, "check.capacity_exceeded",
			"Enabled checks would plan more than 300 results per second; raise intervals or disable checks.", nil)
	case errors.Is(err, ErrTargetDenied):
		httpserver.WriteProblem(w, r, http.StatusUnprocessableEntity, "check.target_denied",
			"The device address is not allowed as a probe target (link-local, metadata, multicast or loopback).", nil)
	default:
		httpserver.WriteError(w, r, err)
	}
}

// ListCheckResults handles GET /api/v1/checks/{checkId}/results.
func (h *Handler) ListCheckResults(w http.ResponseWriter, r *http.Request, checkID gen.CheckId, params gen.ListCheckResultsParams) {
	win, werr := ParseWindow(params.From, params.To, h.svc.now(), DefaultResultsWindow, MaxResultsWindow)
	limit, after, perr := ParseHistoryPage(params.Limit, params.Cursor, DefaultResultsLimit, MaxResultsLimit)
	if err := joinValidation(werr, perr); err != nil {
		writeError(w, r, err)
		return
	}
	p, err := h.svc.Results(r.Context(), checkID, win, after, limit)
	if err != nil {
		writeError(w, r, err)
		return
	}
	out := gen.CheckResultList{Items: make([]gen.CheckResult, len(p.Items)), NextCursor: p.NextCursor}
	for i, x := range p.Items {
		out.Items[i] = gen.CheckResult{
			At: x.At, Outcome: gen.CheckOutcome(x.Outcome), Reason: reasonAPI(x.Reason),
			LatencyMs: x.LatencyMs, RttMinMs: x.RTTMinMs, RttMaxMs: x.RTTMaxMs, JitterMs: x.JitterMs,
			LossPct: x.LossPct, ResolvedIp: x.ResolvedIP, DnsStale: x.DNSStale,
			HttpStatus: x.HTTPStatus, TlsCertExpiresAt: x.TLSCertExpiresAt,
		}
	}
	httpserver.WriteJSON(w, http.StatusOK, out)
}

// ListCheckRollups handles GET /api/v1/checks/{checkId}/rollups.
func (h *Handler) ListCheckRollups(w http.ResponseWriter, r *http.Request, checkID gen.CheckId, params gen.ListCheckRollupsParams) {
	win, err := ParseWindow(params.From, params.To, h.svc.now(), DefaultRollupsWindow, MaxRollupsWindow)
	if err != nil {
		writeError(w, r, err)
		return
	}
	rows, err := h.svc.Rollups(r.Context(), checkID, win)
	if err != nil {
		writeError(w, r, err)
		return
	}
	out := gen.CheckRollupList{Items: make([]gen.CheckRollup, len(rows))}
	for i, x := range rows {
		out.Items[i] = gen.CheckRollup{
			Bucket: x.Bucket, Results: x.Results, Ok: x.OK, Fail: x.Fail, Timeouts: x.Timeouts, Errors: x.Errors,
			LatencyAvgMs: x.LatencyAvg, LatencyMinMs: x.LatencyMin, LatencyMaxMs: x.LatencyMax, LossAvgPct: x.LossAvgPct,
		}
	}
	httpserver.WriteJSON(w, http.StatusOK, out)
}

// ListCheckTransitions handles GET /api/v1/checks/{checkId}/transitions.
func (h *Handler) ListCheckTransitions(w http.ResponseWriter, r *http.Request, checkID gen.CheckId, params gen.ListCheckTransitionsParams) {
	limit, after, err := ParseHistoryPage(params.Limit, params.Cursor, page.DefaultLimit, page.MaxLimit)
	if err != nil {
		writeError(w, r, err)
		return
	}
	p, err := h.svc.Transitions(r.Context(), checkID, after, limit)
	if err != nil {
		writeError(w, r, err)
		return
	}
	out := gen.CheckTransitionList{Items: make([]gen.CheckTransition, len(p.Items)), NextCursor: p.NextCursor}
	for i, x := range p.Items {
		out.Items[i] = gen.CheckTransition{At: x.At, From: gen.CheckStatus(x.From), To: gen.CheckStatus(x.To), Reason: reasonAPI(x.Reason)}
	}
	httpserver.WriteJSON(w, http.StatusOK, out)
}

func reasonAPI(r *string) *gen.CheckReason {
	if r == nil {
		return nil
	}
	v := gen.CheckReason(*r)
	return &v
}

// joinValidation merges field errors of several parsers into one problem.
func joinValidation(errs ...error) error {
	var all validation.Errors
	for _, err := range errs {
		var v validation.Errors
		if errors.As(err, &v) {
			all = append(all, v...)
		} else if err != nil {
			return err
		}
	}
	return all.Err()
}
