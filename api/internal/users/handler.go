package users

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

func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	p, err := httpx.ParsePagination(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	ctx := r.Context()
	list, total, err := h.svc.List(ctx, auth.ClinicID(ctx), r.URL.Query().Get("q"), p)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteList(w, mapSlice(list, toUserResponse), p, total)
}

func (h *Handler) Create(w http.ResponseWriter, r *http.Request) {
	var req createUserRequest
	if err := httpx.Bind(r, &req); err != nil {
		httpx.WriteError(w, err)
		return
	}
	ctx := r.Context()
	u, err := h.svc.Create(ctx, auth.ClinicID(ctx), req.input(), req.Password)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, toUserResponse(u))
}

func (h *Handler) Get(w http.ResponseWriter, r *http.Request) {
	id, ok := userID(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	u, err := h.svc.Get(ctx, auth.ClinicID(ctx), id)
	h.respond(w, u, err)
}

func (h *Handler) Update(w http.ResponseWriter, r *http.Request) {
	id, ok := userID(w, r)
	if !ok {
		return
	}
	var req userRequest
	if err := httpx.Bind(r, &req); err != nil {
		httpx.WriteError(w, err)
		return
	}
	ctx := r.Context()
	u, err := h.svc.Update(ctx, auth.ClinicID(ctx), auth.UserID(ctx), id, req.input())
	h.respond(w, u, err)
}

func (h *Handler) Deactivate(w http.ResponseWriter, r *http.Request) {
	id, ok := userID(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	u, err := h.svc.Deactivate(ctx, auth.ClinicID(ctx), auth.UserID(ctx), id)
	h.respond(w, u, err)
}

func (h *Handler) Activate(w http.ResponseWriter, r *http.Request) {
	id, ok := userID(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	u, err := h.svc.Activate(ctx, auth.ClinicID(ctx), id)
	h.respond(w, u, err)
}

// Professionals lista os dentistas ativos para a agenda (todos os papéis).
func (h *Handler) Professionals(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	list, err := h.svc.Professionals(ctx, auth.ClinicID(ctx))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, mapSlice(list, toProfessionalResponse))
}

func (h *Handler) respond(w http.ResponseWriter, u User, err error) {
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, toUserResponse(u))
}

// userID lê o {id} da URL; id malformado é "não encontrado".
func userID(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, ErrUserNotFound)
		return uuid.Nil, false
	}
	return id, true
}
