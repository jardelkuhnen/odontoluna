package appointments

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/jardelkuhnen/odontoluna/api/internal/inventory"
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

// List devolve as consultas do período, sem paginação (máximo de 31 dias).
func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	f, err := parseListFilter(r.URL.Query())
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	ctx := r.Context()
	as, err := h.svc.List(ctx, auth.ClinicID(ctx), f)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, toResponses(as))
}

// ListByPatient atende GET /patients/{id}/appointments?scope=upcoming|past.
func (h *Handler) ListByPatient(w http.ResponseWriter, r *http.Request) {
	patientID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, patients.ErrPatientNotFound)
		return
	}
	upcoming, err := parseScope(r.URL.Query().Get("scope"))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	page, err := httpx.ParsePagination(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	ctx := r.Context()
	as, total, err := h.svc.ListByPatient(ctx, auth.ClinicID(ctx), patientID, upcoming, page)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteList(w, toResponses(as), page, total)
}

func (h *Handler) Create(w http.ResponseWriter, r *http.Request) {
	var req createRequest
	if err := httpx.Bind(r, &req); err != nil {
		httpx.WriteError(w, err)
		return
	}
	ctx := r.Context()
	a, err := h.svc.Create(ctx, auth.ClinicID(ctx), uuid.MustParse(req.PatientID), req.toSchedule())
	if err != nil {
		WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, toResponse(a))
}

func (h *Handler) Get(w http.ResponseWriter, r *http.Request) {
	id, ok := appointmentID(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	a, err := h.svc.Get(ctx, auth.ClinicID(ctx), id)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, toResponse(a))
}

func (h *Handler) Update(w http.ResponseWriter, r *http.Request) {
	id, ok := appointmentID(w, r)
	if !ok {
		return
	}
	var req scheduleRequest
	if err := httpx.Bind(r, &req); err != nil {
		httpx.WriteError(w, err)
		return
	}
	ctx := r.Context()
	a, err := h.svc.Update(ctx, auth.ClinicID(ctx), id, req.toSchedule())
	if err != nil {
		WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, toResponse(a))
}

func (h *Handler) SetStatus(w http.ResponseWriter, r *http.Request) {
	id, ok := appointmentID(w, r)
	if !ok {
		return
	}
	var req statusRequest
	if err := httpx.Bind(r, &req); err != nil {
		httpx.WriteError(w, err)
		return
	}
	sig, err := req.toSignature()
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	ctx := r.Context()
	if sig != nil {
		sig.CollectedByRole, sig.SessionID, sig.Client = string(auth.UserRole(ctx)), auth.SessionID(ctx), httpx.ClientFrom(ctx)
	}
	a, err := h.svc.SetStatus(ctx, auth.ClinicID(ctx), auth.UserID(ctx), id, Status(req.Status), req.Reason, req.toUsages(), req.toFollowup(), sig)
	if err != nil {
		WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, toResponse(a))
}

// Reopen atende POST /appointments/{id}/reopen.
func (h *Handler) Reopen(w http.ResponseWriter, r *http.Request) {
	id, ok := appointmentID(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	a, err := h.svc.Reopen(ctx, auth.ClinicID(ctx), auth.UserID(ctx), id)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, toResponse(a))
}

// ExpectedMaterials atende GET /appointments/{id}/materials.
func (h *Handler) ExpectedMaterials(w http.ResponseWriter, r *http.Request) {
	id, ok := appointmentID(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	us, err := h.svc.ExpectedMaterials(ctx, auth.ClinicID(ctx), id)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, inventory.ToUsageResponses(us))
}

// WriteError escreve o conflito de horário com a consulta conflitante; os
// demais erros seguem httpx.WriteError.
func WriteError(w http.ResponseWriter, err error) {
	var ce *ConflictError
	if !errors.As(err, &ce) {
		httpx.WriteError(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusConflict)
	if err := json.NewEncoder(w).Encode(toConflictResponse(ce)); err != nil {
		slog.Error("write response", "err", err)
	}
}

// appointmentID lê o {id} da rota; id que não é UUID é "não encontrado".
func appointmentID(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, ErrAppointmentNotFound)
		return uuid.Nil, false
	}
	return id, true
}
