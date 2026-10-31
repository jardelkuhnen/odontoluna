package payments

import (
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/jardelkuhnen/odontoluna/api/internal/patients"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/auth"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/br"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/httpx"
	"github.com/jardelkuhnen/odontoluna/api/internal/quotes"
)

type Handler struct {
	svc *Service
}

func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

// Create atende POST /payments.
func (h *Handler) Create(w http.ResponseWriter, r *http.Request) {
	var req paymentRequest
	if err := httpx.Bind(r, &req); err != nil {
		httpx.WriteError(w, err)
		return
	}
	ctx := r.Context()
	p, err := h.svc.Pay(ctx, auth.ClinicID(ctx), auth.UserID(ctx), req.toInput())
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, toResponse(p))
}

// Refund atende POST /payments/{id}/refund.
func (h *Handler) Refund(w http.ResponseWriter, r *http.Request) {
	id, ok := urlID(w, r, ErrPaymentNotFound)
	if !ok {
		return
	}
	var req refundRequest
	if err := httpx.Bind(r, &req); err != nil {
		httpx.WriteError(w, err)
		return
	}
	ctx := r.Context()
	p, err := h.svc.Refund(ctx, auth.ClinicID(ctx), auth.UserID(ctx), id, br.Cents(req.AmountCents), req.Reason, time.Now())
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, toResponse(p))
}

// Balance atende GET /quotes/{id}/balance.
func (h *Handler) Balance(w http.ResponseWriter, r *http.Request) {
	id, ok := urlID(w, r, quotes.ErrQuoteNotFound)
	if !ok {
		return
	}
	ctx := r.Context()
	b, err := h.svc.Balance(ctx, auth.ClinicID(ctx), id)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, toBalance(b))
}

// Statement atende GET /patients/{id}/statement.
func (h *Handler) Statement(w http.ResponseWriter, r *http.Request) {
	id, ok := urlID(w, r, patients.ErrPatientNotFound)
	if !ok {
		return
	}
	ctx := r.Context()
	s, err := h.svc.Statement(ctx, auth.ClinicID(ctx), id)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, toStatement(s))
}

// urlID lê o {id} da rota; id que não é UUID é o "não encontrado" informado.
func urlID(w http.ResponseWriter, r *http.Request, notFound error) (uuid.UUID, bool) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, notFound)
		return uuid.Nil, false
	}
	return id, true
}
