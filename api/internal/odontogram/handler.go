package odontogram

import (
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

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

// List atende GET /patients/{id}/odontogram.
func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	id, ok := urlUUID(w, r, "id", patients.ErrPatientNotFound)
	if !ok {
		return
	}
	ctx := r.Context()
	ms, err := h.svc.List(ctx, auth.ClinicID(ctx), id)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, toResponses(ms))
}

// Set atende PUT /patients/{id}/odontogram/marks.
func (h *Handler) Set(w http.ResponseWriter, r *http.Request) {
	id, ok := urlUUID(w, r, "id", patients.ErrPatientNotFound)
	if !ok {
		return
	}
	var req setRequest
	if err := httpx.Bind(r, &req); err != nil {
		httpx.WriteError(w, err)
		return
	}
	ctx := r.Context()
	m, err := h.svc.Set(ctx, auth.ClinicID(ctx), id, auth.UserID(ctx), req.change(), req.AppointmentID)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, toResponse(m))
}

// Remove atende DELETE /patients/{id}/odontogram/marks/{mark_id}; a consulta
// em que foi feito vem em ?appointment_id=.
func (h *Handler) Remove(w http.ResponseWriter, r *http.Request) {
	id, ok := urlUUID(w, r, "id", patients.ErrPatientNotFound)
	if !ok {
		return
	}
	markID, ok := urlUUID(w, r, "mark_id", ErrMarkNotFound)
	if !ok {
		return
	}
	var appointmentID *uuid.UUID
	if q := r.URL.Query().Get("appointment_id"); q != "" {
		a, err := uuid.Parse(q)
		if err != nil {
			httpx.WriteError(w, httpx.ValidationError(map[string]string{"appointment_id": "Consulta inválida"}))
			return
		}
		appointmentID = &a
	}
	ctx := r.Context()
	if err := h.svc.Remove(ctx, auth.ClinicID(ctx), id, auth.UserID(ctx), markID, appointmentID); err != nil {
		httpx.WriteError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// Perform atende POST /patients/{id}/odontogram/marks/{mark_id}/perform; o
// corpo é opcional e traz a consulta em que foi feito ({"appointment_id"}).
func (h *Handler) Perform(w http.ResponseWriter, r *http.Request) {
	id, ok := urlUUID(w, r, "id", patients.ErrPatientNotFound)
	if !ok {
		return
	}
	markID, ok := urlUUID(w, r, "mark_id", ErrMarkNotFound)
	if !ok {
		return
	}
	var req performRequest
	if r.ContentLength != 0 {
		if err := httpx.Bind(r, &req); err != nil {
			httpx.WriteError(w, err)
			return
		}
	}
	ctx := r.Context()
	m, err := h.svc.Perform(ctx, auth.ClinicID(ctx), id, auth.UserID(ctx), markID, req.AppointmentID)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, toResponse(m))
}

// History atende GET /patients/{id}/odontogram/teeth/{tooth}/history.
func (h *Handler) History(w http.ResponseWriter, r *http.Request) {
	id, ok := urlUUID(w, r, "id", patients.ErrPatientNotFound)
	if !ok {
		return
	}
	tooth, err := strconv.ParseInt(chi.URLParam(r, "tooth"), 10, 16)
	if err != nil {
		tooth = 0 // o service recusa como dente inválido
	}
	page, err := httpx.ParsePagination(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	ctx := r.Context()
	es, total, err := h.svc.History(ctx, auth.ClinicID(ctx), id, int16(tooth), page)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteList(w, toEventResponses(es), page, total)
}

// urlUUID lê um UUID da rota; valor que não é UUID é notFound.
func urlUUID(w http.ResponseWriter, r *http.Request, name string, notFound error) (uuid.UUID, bool) {
	id, err := uuid.Parse(chi.URLParam(r, name))
	if err != nil {
		httpx.WriteError(w, notFound)
		return uuid.Nil, false
	}
	return id, true
}
