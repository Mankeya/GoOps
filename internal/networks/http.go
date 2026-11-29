package networks

import (
	"errors"
	"net/http"

	"github.com/Mankeya/goops/internal/api/gen"
	"github.com/Mankeya/goops/internal/platform/httpserver"
	"github.com/Mankeya/goops/internal/platform/page"
)

// Handler implements the networks operations of gen.ServerInterface.
type Handler struct {
	svc *Service
}

// NewHandler returns the HTTP adapter for svc.
func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

// ListNetworks handles GET /api/v1/networks.
func (h *Handler) ListNetworks(w http.ResponseWriter, r *http.Request, params gen.ListNetworksParams) {
	req, err := page.Parse(params.Limit, params.Cursor)
	if err != nil {
		writeError(w, r, err)
		return
	}
	p, err := h.svc.List(r.Context(), req)
	if err != nil {
		writeError(w, r, err)
		return
	}
	out := gen.NetworkList{Items: make([]gen.Network, len(p.Items)), NextCursor: p.NextCursor}
	for i, n := range p.Items {
		out.Items[i] = toAPI(n)
	}
	httpserver.WriteJSON(w, http.StatusOK, out)
}

// CreateNetwork handles POST /api/v1/networks.
func (h *Handler) CreateNetwork(w http.ResponseWriter, r *http.Request) {
	var body gen.NetworkCreate
	if err := httpserver.DecodeJSON(w, r, &body); err != nil {
		writeError(w, r, err)
		return
	}
	in := CreateInput{Name: body.Name}
	if body.Description != nil {
		in.Description = *body.Description
	}
	n, err := h.svc.Create(r.Context(), in)
	if err != nil {
		writeError(w, r, err)
		return
	}
	w.Header().Set("Location", "/api/v1/networks/"+n.ID.String())
	httpserver.WriteJSON(w, http.StatusCreated, toAPI(n))
}

// GetNetwork handles GET /api/v1/networks/{networkId}.
func (h *Handler) GetNetwork(w http.ResponseWriter, r *http.Request, networkID gen.NetworkId) {
	n, err := h.svc.Get(r.Context(), networkID)
	if err != nil {
		writeError(w, r, err)
		return
	}
	httpserver.WriteJSON(w, http.StatusOK, toAPI(n))
}

func toAPI(n Network) gen.Network {
	return gen.Network{Id: n.ID, Name: n.Name, Description: n.Description, CreatedAt: n.CreatedAt}
}

func writeError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, ErrNotFound):
		httpserver.WriteProblem(w, r, http.StatusNotFound, "network.not_found", "The network does not exist.", nil)
	case errors.Is(err, ErrNameConflict):
		httpserver.WriteProblem(w, r, http.StatusConflict, "network.name_conflict", "A network with this name already exists.", nil)
	default:
		httpserver.WriteError(w, r, err)
	}
}
