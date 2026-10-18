package clinichours

import (
	"net/http"

	"github.com/jardelkuhnen/odontoluna/api/internal/platform/auth"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/httpx"
)

type Handler struct {
	svc *Service
}

func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

// Get devolve todas as faixas da semana, sem paginação.
func (h *Handler) Get(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	rs, err := h.svc.List(ctx, auth.ClinicID(ctx))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, toResponses(rs))
}

// Put substitui a semana inteira.
func (h *Handler) Put(w http.ResponseWriter, r *http.Request) {
	var req putRequest
	if err := httpx.Bind(r, &req); err != nil {
		httpx.WriteError(w, err)
		return
	}
	rs, err := toRanges(req)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	ctx := r.Context()
	rs, err = h.svc.Replace(ctx, auth.ClinicID(ctx), rs)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, toResponses(rs))
}
