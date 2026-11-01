package visitcharges

import (
	"errors"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/jardelkuhnen/odontoluna/api/internal/appointments"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/auth"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/br"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/httpx"
)

type Handler struct {
	svc *Service
}

func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

// List atende GET /visit-charges?patient_id=&status=&plan_id=.
func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	var f ListFilter
	qs := r.URL.Query()
	for key, dst := range map[string]**uuid.UUID{"patient_id": &f.PatientID, "plan_id": &f.PlanID} {
		if v := qs.Get(key); v != "" {
			id, err := uuid.Parse(v)
			if err != nil {
				httpx.WriteError(w, httpx.ValidationError(map[string]string{key: "Identificador inválido"}))
				return
			}
			*dst = &id
		}
	}
	if v := qs.Get("status"); v != "" {
		st := Status(v)
		f.Status = &st
	}
	ctx := r.Context()
	cs, err := h.svc.List(ctx, auth.ClinicID(ctx), f)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, ToResponses(cs))
}

// Preview atende GET /visit-charges/preview?appointment_id=: o que concluir a
// consulta cobraria, para o modal de conclusão.
func (h *Handler) Preview(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(r.URL.Query().Get("appointment_id"))
	if err != nil {
		httpx.WriteError(w, httpx.ValidationError(map[string]string{"appointment_id": "Identificador inválido"}))
		return
	}
	ctx := r.Context()
	items, err := h.svc.Preview(ctx, auth.ClinicID(ctx), id)
	if errors.Is(err, appointments.ErrAppointmentNotFound) {
		httpx.WriteError(w, httpx.NotFound("Consulta não encontrada"))
		return
	}
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, toPreviewResponses(items))
}

// Get atende GET /visit-charges/{id}.
func (h *Handler) Get(w http.ResponseWriter, r *http.Request) {
	id, ok := urlID(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	c, err := h.svc.Get(ctx, auth.ClinicID(ctx), id)
	h.respond(w, c, err)
}

// Discount atende POST /visit-charges/{id}/discount.
func (h *Handler) Discount(w http.ResponseWriter, r *http.Request) {
	id, ok := urlID(w, r)
	if !ok {
		return
	}
	var req discountRequest
	if err := httpx.Bind(r, &req); err != nil {
		httpx.WriteError(w, err)
		return
	}
	ctx := r.Context()
	c, err := h.svc.Discount(ctx, auth.ClinicID(ctx), auth.UserID(ctx), id, br.Cents(req.DiscountCents), req.Reason)
	h.respond(w, c, err)
}

func (h *Handler) respond(w http.ResponseWriter, c Charge, err error) {
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, ToResponse(c))
}

// urlID lê o {id} da rota; id que não é UUID é "não encontrado".
func urlID(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, ErrChargeNotFound)
		return uuid.Nil, false
	}
	return id, true
}
