package reports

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

// Received atende GET /reports/received?from=&to=.
func (h *Handler) Received(w http.ResponseWriter, r *http.Request) {
	from, to, err := parseRange(r.URL.Query())
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	rep, err := h.svc.Received(r.Context(), auth.ClinicID(r.Context()), from, to)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, toReceived(rep))
}
