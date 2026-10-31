package treatmentplans

import (
	"net/http"
	"time"

	"github.com/google/uuid"

	"github.com/jardelkuhnen/odontoluna/api/internal/appointments"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/auth"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/httpx"
)

// NextMaintenance atende GET /treatment-plans/next-maintenance?appointment_id=:
// a sugestão do modal de conclusão; data nulo se a consulta não registrou
// manutenção de plano ativo.
func (h *Handler) NextMaintenance(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(r.URL.Query().Get("appointment_id"))
	if err != nil {
		httpx.WriteError(w, httpx.ValidationError(map[string]string{"appointment_id": "Identificador inválido"}))
		return
	}
	ctx := r.Context()
	s, err := h.svc.NextMaintenance(ctx, auth.ClinicID(ctx), id)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if s == nil {
		httpx.WriteJSON(w, http.StatusOK, nil)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, toSuggestionResponse(*s))
}

// ScheduleMaintenance atende POST /treatment-plans/{id}/next-maintenance.
func (h *Handler) ScheduleMaintenance(w http.ResponseWriter, r *http.Request) {
	id, ok := urlID(w, r, "id", ErrPlanNotFound)
	if !ok {
		return
	}
	var req maintenanceRequest
	if err := httpx.Bind(r, &req); err != nil {
		httpx.WriteError(w, err)
		return
	}
	ctx := r.Context()
	a, err := h.svc.ScheduleMaintenance(ctx, auth.ClinicID(ctx), id, req.toSchedule(), time.Now())
	if err != nil {
		appointments.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, toMaintenanceResponse(&a))
}

// PendingMaintenance atende GET /treatment-plans/pending-maintenance.
func (h *Handler) PendingMaintenance(w http.ResponseWriter, r *http.Request) {
	page, err := httpx.ParsePagination(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	ctx := r.Context()
	ps, total, err := h.svc.PendingMaintenance(ctx, auth.ClinicID(ctx), page)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteList(w, toPendingResponses(ps), page, total)
}
