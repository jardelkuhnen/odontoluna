package quotes

import (
	"net/http"
	"time"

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
	f, err := parseFilter(r.URL.Query())
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if f.Page, err = httpx.ParsePagination(r); err != nil {
		httpx.WriteError(w, err)
		return
	}
	ctx := r.Context()
	qs, total, err := h.svc.List(ctx, auth.ClinicID(ctx), f)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteList(w, toResponses(qs), f.Page, total)
}

func (h *Handler) Create(w http.ResponseWriter, r *http.Request) {
	var req quoteRequest
	if err := httpx.Bind(r, &req); err != nil {
		httpx.WriteError(w, err)
		return
	}
	ctx := r.Context()
	q, err := h.svc.Create(ctx, auth.ClinicID(ctx), req.toData())
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, toResponse(q))
}

func (h *Handler) Get(w http.ResponseWriter, r *http.Request) {
	id, ok := urlID(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	q, err := h.svc.Get(ctx, auth.ClinicID(ctx), id)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, toResponse(q))
}

func (h *Handler) Update(w http.ResponseWriter, r *http.Request) {
	id, ok := urlID(w, r)
	if !ok {
		return
	}
	var req quoteRequest
	if err := httpx.Bind(r, &req); err != nil {
		httpx.WriteError(w, err)
		return
	}
	ctx := r.Context()
	q, err := h.svc.Update(ctx, auth.ClinicID(ctx), id, req.toData())
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, toResponse(q))
}

func (h *Handler) Present(w http.ResponseWriter, r *http.Request) { h.transition(w, r, ActionPresent) }
func (h *Handler) Accept(w http.ResponseWriter, r *http.Request)  { h.transition(w, r, ActionAccept) }
func (h *Handler) Reopen(w http.ResponseWriter, r *http.Request)  { h.transition(w, r, ActionReopen) }

// Reject atende POST /quotes/{id}/reject; o corpo {"reason"} é obrigatório.
func (h *Handler) Reject(w http.ResponseWriter, r *http.Request) {
	id, ok := urlID(w, r)
	if !ok {
		return
	}
	var req rejectRequest
	if err := httpx.Bind(r, &req); err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.apply(w, r, id, ActionReject, req.Reason)
}

func (h *Handler) transition(w http.ResponseWriter, r *http.Request, a Action) {
	id, ok := urlID(w, r)
	if !ok {
		return
	}
	h.apply(w, r, id, a, "")
}

func (h *Handler) apply(w http.ResponseWriter, r *http.Request, id uuid.UUID, a Action, reason string) {
	ctx := r.Context()
	q, err := h.svc.Transition(ctx, auth.ClinicID(ctx), id, a, reason, time.Now())
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, toResponse(q))
}

// urlID lê o {id} da rota; id que não é UUID é "não encontrado".
func urlID(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, ErrQuoteNotFound)
		return uuid.Nil, false
	}
	return id, true
}
