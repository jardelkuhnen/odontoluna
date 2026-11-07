package assistantsettings

import (
	"net/http"

	"github.com/jardelkuhnen/odontoluna/api/internal/platform/auth"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/httpx"
)

// Handler expõe a escolha de provedor e modelo. Não recebe chave.
type Handler struct {
	svc *Service
}

func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

// Get devolve a escolha da clínica do token.
func (h *Handler) Get(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	sel, err := h.svc.Get(ctx, auth.ClinicID(ctx))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, toResponse(sel, h.svc.State(sel)))
}

// Put grava a escolha da clínica do token. clinic_id não vem do corpo.
func (h *Handler) Put(w http.ResponseWriter, r *http.Request) {
	var req settingsRequest
	if err := httpx.Bind(r, &req); err != nil {
		httpx.WriteError(w, err)
		return
	}
	ctx := r.Context()
	sel, err := h.svc.Update(ctx, auth.ClinicID(ctx), Selection(req))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, toResponse(sel, h.svc.State(sel)))
}
