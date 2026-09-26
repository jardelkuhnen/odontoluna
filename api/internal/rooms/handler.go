package rooms

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/jardelkuhnen/odontoluna/api/internal/platform/auth"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/httpx"
)

type Handler struct {
	svc *Service
}

func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

// List devolve todas as salas ativas, sem paginação (são poucas).
func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	rs, err := h.svc.List(ctx, auth.ClinicID(ctx))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, toResponses(rs))
}

func (h *Handler) Create(w http.ResponseWriter, r *http.Request) {
	var req createRequest
	if err := httpx.Bind(r, &req); err != nil {
		httpx.WriteError(w, err)
		return
	}
	ctx := r.Context()
	room, err := h.svc.Create(ctx, auth.ClinicID(ctx), Data(req))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, toResponse(room))
}

func (h *Handler) Update(w http.ResponseWriter, r *http.Request) {
	id, ok := roomID(w, r)
	if !ok {
		return
	}
	var req updateRequest
	if err := httpx.Bind(r, &req); err != nil {
		httpx.WriteError(w, err)
		return
	}
	ctx := r.Context()
	room, err := h.svc.Update(ctx, auth.ClinicID(ctx), id, Data(req))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, toResponse(room))
}

// Delete arquiva a sala.
func (h *Handler) Delete(w http.ResponseWriter, r *http.Request) {
	id, ok := roomID(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	if err := h.svc.Archive(ctx, auth.ClinicID(ctx), id); err != nil {
		httpx.WriteError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func roomID(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, ErrRoomNotFound)
		return uuid.Nil, false
	}
	return id, true
}
