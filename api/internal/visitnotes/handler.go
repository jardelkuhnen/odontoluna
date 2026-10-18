package visitnotes

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/jardelkuhnen/odontoluna/api/internal/appointments"
	"github.com/jardelkuhnen/odontoluna/api/internal/patients"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/auth"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/httpx"
)

type Handler struct {
	svc *Service
}

func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

// Get atende GET /appointments/{id}/note. Consulta sem nota responde
// {"data": null}.
func (h *Handler) Get(w http.ResponseWriter, r *http.Request) {
	id, ok := urlID(w, r, appointments.ErrAppointmentNotFound)
	if !ok {
		return
	}
	ctx := r.Context()
	n, err := h.svc.Get(ctx, auth.ClinicID(ctx), id)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if n == nil {
		httpx.WriteJSON(w, http.StatusOK, nil)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, toResponse(*n))
}

// Save atende PUT /appointments/{id}/note: cria ou substitui a nota, com o
// usuário do token como autor.
func (h *Handler) Save(w http.ResponseWriter, r *http.Request) {
	id, ok := urlID(w, r, appointments.ErrAppointmentNotFound)
	if !ok {
		return
	}
	var req saveRequest
	if err := httpx.Bind(r, &req); err != nil {
		httpx.WriteError(w, err)
		return
	}
	ctx := r.Context()
	n, err := h.svc.Save(ctx, auth.ClinicID(ctx), id, auth.UserID(ctx), req.Body)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, toResponse(n))
}

// ListByPatient atende GET /patients/{id}/notes.
func (h *Handler) ListByPatient(w http.ResponseWriter, r *http.Request) {
	id, ok := urlID(w, r, patients.ErrPatientNotFound)
	if !ok {
		return
	}
	page, err := httpx.ParsePagination(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	ctx := r.Context()
	ns, total, err := h.svc.ListByPatient(ctx, auth.ClinicID(ctx), id, page)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteList(w, toResponses(ns), page, total)
}

// urlID lê o {id} da rota; id que não é UUID é notFound.
func urlID(w http.ResponseWriter, r *http.Request, notFound error) (uuid.UUID, bool) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, notFound)
		return uuid.Nil, false
	}
	return id, true
}
