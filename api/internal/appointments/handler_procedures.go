package appointments

import (
	"net/http"

	"github.com/jardelkuhnen/odontoluna/api/internal/platform/auth"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/httpx"
)

// Procedures atende GET /appointments/{id}/procedures.
func (h *Handler) Procedures(w http.ResponseWriter, r *http.Request) {
	id, ok := appointmentID(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	ps, err := h.svc.Procedures(ctx, auth.ClinicID(ctx), id)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, toProcedureResponses(ps))
}

// ReplaceProcedures atende PUT /appointments/{id}/procedures.
func (h *Handler) ReplaceProcedures(w http.ResponseWriter, r *http.Request) {
	id, ok := appointmentID(w, r)
	if !ok {
		return
	}
	var req proceduresRequest
	if err := httpx.Bind(r, &req); err != nil {
		httpx.WriteError(w, err)
		return
	}
	ctx := r.Context()
	ps, err := h.svc.ReplaceProcedures(ctx, auth.ClinicID(ctx), auth.UserID(ctx), id, req.toEntries())
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, toProcedureResponses(ps))
}
