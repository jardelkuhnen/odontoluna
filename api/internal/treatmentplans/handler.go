package treatmentplans

import (
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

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
	ps, total, err := h.svc.List(ctx, auth.ClinicID(ctx), f)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteList(w, toResponses(ps), f.Page, total)
}

func (h *Handler) Get(w http.ResponseWriter, r *http.Request) {
	id, ok := urlID(w, r, "id", ErrPlanNotFound)
	if !ok {
		return
	}
	ctx := r.Context()
	p, err := h.svc.Get(ctx, auth.ClinicID(ctx), id, time.Now())
	h.respond(w, http.StatusOK, p, err)
}

func (h *Handler) Create(w http.ResponseWriter, r *http.Request) {
	var req planRequest
	if err := httpx.Bind(r, &req); err != nil {
		httpx.WriteError(w, err)
		return
	}
	ctx := r.Context()
	p, err := h.svc.Create(ctx, auth.ClinicID(ctx), auth.UserID(ctx), req.toData(), req.toItems(), time.Now())
	h.respond(w, http.StatusCreated, p, err)
}

func (h *Handler) Update(w http.ResponseWriter, r *http.Request) {
	id, ok := urlID(w, r, "id", ErrPlanNotFound)
	if !ok {
		return
	}
	var req planRequest
	if err := httpx.Bind(r, &req); err != nil {
		httpx.WriteError(w, err)
		return
	}
	ctx := r.Context()
	p, err := h.svc.Update(ctx, auth.ClinicID(ctx), id, req.toData(), time.Now())
	h.respond(w, http.StatusOK, p, err)
}

func (h *Handler) Confirm(w http.ResponseWriter, r *http.Request) {
	h.transition(w, r, ActionConfirm, "")
}
func (h *Handler) Complete(w http.ResponseWriter, r *http.Request) {
	h.transition(w, r, ActionComplete, "")
}
func (h *Handler) Reopen(w http.ResponseWriter, r *http.Request) {
	h.transition(w, r, ActionReopen, "")
}

// Close atende POST /treatment-plans/{id}/close; o corpo {"reason"} é
// obrigatório.
func (h *Handler) Close(w http.ResponseWriter, r *http.Request) {
	var req closeRequest
	if err := httpx.Bind(r, &req); err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.transition(w, r, ActionClose, CloseReason(req.Reason))
}

func (h *Handler) transition(w http.ResponseWriter, r *http.Request, a Action, reason CloseReason) {
	id, ok := urlID(w, r, "id", ErrPlanNotFound)
	if !ok {
		return
	}
	ctx := r.Context()
	p, err := h.svc.Transition(ctx, auth.ClinicID(ctx), id, a, reason, time.Now())
	h.respond(w, http.StatusOK, p, err)
}

func (h *Handler) AddItem(w http.ResponseWriter, r *http.Request) {
	id, ok := urlID(w, r, "id", ErrPlanNotFound)
	if !ok {
		return
	}
	var req itemRequest
	if err := httpx.Bind(r, &req); err != nil {
		httpx.WriteError(w, err)
		return
	}
	ctx := r.Context()
	p, err := h.svc.AddItem(ctx, auth.ClinicID(ctx), auth.UserID(ctx), id, req.toItemData(), time.Now())
	h.respond(w, http.StatusCreated, p, err)
}

func (h *Handler) UpdateItem(w http.ResponseWriter, r *http.Request) {
	id, itemID, ok := ids(w, r)
	if !ok {
		return
	}
	var req itemRequest
	if err := httpx.Bind(r, &req); err != nil {
		httpx.WriteError(w, err)
		return
	}
	ctx := r.Context()
	p, err := h.svc.UpdateItem(ctx, auth.ClinicID(ctx), id, itemID, req.toItemData(), time.Now())
	h.respond(w, http.StatusOK, p, err)
}

func (h *Handler) DeleteItem(w http.ResponseWriter, r *http.Request) {
	id, itemID, ok := ids(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	_, err := h.svc.DeleteItem(ctx, auth.ClinicID(ctx), id, itemID, time.Now())
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) respond(w http.ResponseWriter, status int, p Plan, err error) {
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, status, toResponse(p))
}

// ids lê o {id} do plano e o {itemId} da rota; id que não é UUID é "não
// encontrado".
func ids(w http.ResponseWriter, r *http.Request) (plan, item uuid.UUID, ok bool) {
	if plan, ok = urlID(w, r, "id", ErrPlanNotFound); !ok {
		return
	}
	item, ok = urlID(w, r, "itemId", ErrItemNotFound)
	return
}

func urlID(w http.ResponseWriter, r *http.Request, param string, notFound error) (uuid.UUID, bool) {
	id, err := uuid.Parse(chi.URLParam(r, param))
	if err != nil {
		httpx.WriteError(w, notFound)
		return uuid.Nil, false
	}
	return id, true
}

// AddPrice atende POST /treatment-plans/{id}/items/{itemId}/maintenance-prices.
func (h *Handler) AddPrice(w http.ResponseWriter, r *http.Request) {
	id, itemID, ok := ids(w, r)
	if !ok {
		return
	}
	var req priceRequest
	if err := httpx.Bind(r, &req); err != nil {
		httpx.WriteError(w, err)
		return
	}
	startsOn, _ := time.Parse(dateLayout, req.StartsOn)
	ctx := r.Context()
	p, err := h.svc.AddPrice(ctx, auth.ClinicID(ctx), auth.UserID(ctx), id, itemID, br.Cents(req.PriceCents), startsOn, time.Now())
	h.respond(w, http.StatusCreated, p, err)
}

func (h *Handler) DeletePrice(w http.ResponseWriter, r *http.Request) {
	id, itemID, ok := ids(w, r)
	if !ok {
		return
	}
	priceID, ok := urlID(w, r, "priceId", ErrPriceNotFound)
	if !ok {
		return
	}
	ctx := r.Context()
	p, err := h.svc.DeletePrice(ctx, auth.ClinicID(ctx), id, itemID, priceID, time.Now())
	h.respond(w, http.StatusOK, p, err)
}

func (h *Handler) RegisterSession(w http.ResponseWriter, r *http.Request) {
	id, ok := urlID(w, r, "id", ErrPlanNotFound)
	if !ok {
		return
	}
	var req sessionRequest
	if err := httpx.Bind(r, &req); err != nil {
		httpx.WriteError(w, err)
		return
	}
	ctx := r.Context()
	s, err := h.svc.RegisterSession(ctx, auth.ClinicID(ctx), auth.UserID(ctx), id,
		uuid.MustParse(req.ItemID), uuid.MustParse(req.AppointmentID), time.Now())
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, toSessionResponse(s))
}

func (h *Handler) UndoSession(w http.ResponseWriter, r *http.Request) {
	id, ok := urlID(w, r, "id", ErrPlanNotFound)
	if !ok {
		return
	}
	sessionID, ok := urlID(w, r, "sessionId", ErrSessionNotFound)
	if !ok {
		return
	}
	ctx := r.Context()
	if err := h.svc.UndoSession(ctx, auth.ClinicID(ctx), auth.UserID(ctx), id, sessionID); err != nil {
		httpx.WriteError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// ListSessions atende GET /treatment-plans/{id}/sessions[?appointment_id=].
func (h *Handler) ListSessions(w http.ResponseWriter, r *http.Request) {
	id, ok := urlID(w, r, "id", ErrPlanNotFound)
	if !ok {
		return
	}
	var appointmentID *uuid.UUID
	if v := r.URL.Query().Get("appointment_id"); v != "" {
		a, err := uuid.Parse(v)
		if err != nil {
			httpx.WriteError(w, httpx.ValidationError(map[string]string{"appointment_id": "Identificador inválido"}))
			return
		}
		appointmentID = &a
	}
	ctx := r.Context()
	list, err := h.svc.Sessions(ctx, auth.ClinicID(ctx), id, appointmentID)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	out := make([]sessionResponse, len(list))
	for i, s := range list {
		out[i] = toSessionResponse(s)
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}
