package devices

import (
	"errors"
	"net/http"
	"unicode/utf8"

	"github.com/Mankeya/goops/internal/api/gen"
	"github.com/Mankeya/goops/internal/platform/httpserver"
	"github.com/Mankeya/goops/internal/platform/page"
	"github.com/Mankeya/goops/internal/platform/validation"
)

// Handler implements the devices operations of gen.ServerInterface.
type Handler struct {
	svc *Service
}

// NewHandler returns the HTTP adapter for svc.
func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

// ListDevices handles GET /api/v1/devices.
func (h *Handler) ListDevices(w http.ResponseWriter, r *http.Request, params gen.ListDevicesParams) {
	req, err := page.Parse(params.Limit, params.Cursor)
	var errs validation.Errors
	if err != nil {
		errors.As(err, &errs)
	}
	f := ListFilter{NetworkID: params.NetworkId, Group: params.Group}
	if params.Group != nil && utf8.RuneCountInString(*params.Group) > 100 {
		errs.Add("group", "group.length", "group must have at most 100 characters")
	}
	if params.Status != nil {
		if !params.Status.Valid() {
			errs.Add("status", "status.invalid", "status must be up, down or unknown")
		}
		s := string(*params.Status)
		f.Status = &s
	}
	if err := errs.Err(); err != nil {
		writeError(w, r, err)
		return
	}
	p, err := h.svc.List(r.Context(), f, req)
	if err != nil {
		writeError(w, r, err)
		return
	}
	out := gen.DeviceList{Items: make([]gen.Device, len(p.Items)), NextCursor: p.NextCursor}
	for i, d := range p.Items {
		out.Items[i] = toAPI(d)
	}
	httpserver.WriteJSON(w, http.StatusOK, out)
}

// CreateDevice handles POST /api/v1/devices.
func (h *Handler) CreateDevice(w http.ResponseWriter, r *http.Request) {
	var body gen.DeviceCreate
	if err := httpserver.DecodeJSON(w, r, &body); err != nil {
		writeError(w, r, err)
		return
	}
	in := CreateInput{
		NetworkID: body.NetworkId, Name: body.Name, Host: body.Host, Type: string(body.Type),
		Method: string(body.Method), IntervalSeconds: body.IntervalSeconds, TimeoutSeconds: body.TimeoutSeconds,
	}
	if body.Group != nil {
		in.Group = *body.Group
	}
	d, err := h.svc.Create(r.Context(), in)
	if err != nil {
		writeError(w, r, err)
		return
	}
	w.Header().Set("Location", "/api/v1/devices/"+d.ID.String())
	httpserver.WriteJSON(w, http.StatusCreated, toAPI(d))
}

// GetDevice handles GET /api/v1/devices/{deviceId}.
func (h *Handler) GetDevice(w http.ResponseWriter, r *http.Request, deviceID gen.DeviceId) {
	d, err := h.svc.Get(r.Context(), deviceID)
	if err != nil {
		writeError(w, r, err)
		return
	}
	httpserver.WriteJSON(w, http.StatusOK, toAPI(d))
}

// UpdateDevice handles PATCH /api/v1/devices/{deviceId}.
func (h *Handler) UpdateDevice(w http.ResponseWriter, r *http.Request, deviceID gen.DeviceId) {
	var body gen.DeviceUpdate
	if err := httpserver.DecodeJSON(w, r, &body); err != nil {
		writeError(w, r, err)
		return
	}
	in := UpdateInput{
		Name: body.Name, Host: body.Host, Group: body.Group,
		IntervalSeconds: body.IntervalSeconds, TimeoutSeconds: body.TimeoutSeconds,
	}
	if body.Type != nil {
		t := string(*body.Type)
		in.Type = &t
	}
	if body.Method != nil {
		m := string(*body.Method)
		in.Method = &m
	}
	if in == (UpdateInput{}) {
		writeError(w, r, validation.Errors{{Field: "body", Code: "body.empty", Message: "at least one field must be provided"}})
		return
	}
	d, err := h.svc.Update(r.Context(), deviceID, in)
	if err != nil {
		writeError(w, r, err)
		return
	}
	httpserver.WriteJSON(w, http.StatusOK, toAPI(d))
}

// DeleteDevice handles DELETE /api/v1/devices/{deviceId}.
func (h *Handler) DeleteDevice(w http.ResponseWriter, r *http.Request, deviceID gen.DeviceId) {
	if err := h.svc.Delete(r.Context(), deviceID); err != nil {
		writeError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func toAPI(d Device) gen.Device {
	return gen.Device{
		Id: d.ID, NetworkId: d.NetworkID, Name: d.Name, Host: d.Host, Type: gen.DeviceType(d.Type),
		Group: d.Group, Method: gen.DeviceMethod(d.Method), IntervalSeconds: d.IntervalSeconds,
		TimeoutSeconds: d.TimeoutSeconds, Status: gen.DeviceStatus(d.Status), IcmpBlocked: d.ICMPBlocked,
		CreatedAt: d.CreatedAt, UpdatedAt: d.UpdatedAt,
	}
}

func writeError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, ErrNotFound):
		httpserver.WriteProblem(w, r, http.StatusNotFound, "device.not_found", "The device does not exist.", nil)
	case errors.Is(err, ErrHostConflict):
		httpserver.WriteProblem(w, r, http.StatusConflict, "device.host_conflict", "This host is already registered in the network.", nil)
	case errors.Is(err, ErrNetworkNotFound):
		httpserver.WriteProblem(w, r, http.StatusBadRequest, "validation.failed", "One or more fields are invalid.",
			validation.Errors{{Field: "networkId", Code: "network.not_found", Message: "networkId does not reference an existing network"}})
	default:
		httpserver.WriteError(w, r, err)
	}
}
