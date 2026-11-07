package selfschedule

import (
	"net/http"

	"github.com/jardelkuhnen/odontoluna/api/internal/platform/auth"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/httpx"
)

// Handler expõe só a configuração administrativa. As operações de agenda não
// têm rota: quem as chama é o adaptador do canal, dentro do servidor.
type Handler struct {
	svc *Service
}

func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

// Get devolve a configuração da clínica do token.
func (h *Handler) Get(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	s, err := h.svc.Settings(ctx, auth.ClinicID(ctx))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, toResponse(s))
}

// Put grava a configuração da clínica do token.
func (h *Handler) Put(w http.ResponseWriter, r *http.Request) {
	var req settingsRequest
	if err := httpx.Bind(r, &req); err != nil {
		httpx.WriteError(w, err)
		return
	}
	ctx := r.Context()
	s, err := h.svc.UpdateSettings(ctx, auth.ClinicID(ctx), Settings{ChangeNoticeMinutes: *req.ChangeNoticeMinutes})
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, toResponse(s))
}
