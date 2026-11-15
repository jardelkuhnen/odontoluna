package receivables

import (
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/jardelkuhnen/odontoluna/api/internal/platform/auth"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/httpx"
	"github.com/jardelkuhnen/odontoluna/api/internal/quotes"
)

type Handler struct {
	svc *Service
}

func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

// Installments atende GET /quotes/{id}/installments.
func (h *Handler) Installments(w http.ResponseWriter, r *http.Request) {
	id, ok := quoteID(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	list, err := h.svc.Installments(ctx, auth.ClinicID(ctx), id, time.Now())
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, toResponses(list))
}

// ReplaceInstallments atende PUT /quotes/{id}/installments.
func (h *Handler) ReplaceInstallments(w http.ResponseWriter, r *http.Request) {
	id, ok := quoteID(w, r)
	if !ok {
		return
	}
	var req replaceRequest
	if err := httpx.Bind(r, &req); err != nil {
		httpx.WriteError(w, err)
		return
	}
	ctx := r.Context()
	list, err := h.svc.ReplaceInstallments(ctx, auth.ClinicID(ctx), id, req.toInputs(), time.Now())
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, toResponses(list))
}

// quoteID lê o {id} da rota; id que não é UUID é orçamento não encontrado.
func quoteID(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, quotes.ErrQuoteNotFound)
		return uuid.Nil, false
	}
	return id, true
}
