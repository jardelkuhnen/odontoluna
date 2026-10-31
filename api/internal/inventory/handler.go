package inventory

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/jardelkuhnen/odontoluna/api/internal/platform/auth"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/httpx"
	"github.com/jardelkuhnen/odontoluna/api/internal/procedures"
)

type Handler struct {
	svc *Service
}

func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

// List atende GET /materials?below_min=true&q=.
func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	p, err := httpx.ParsePagination(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	qs := r.URL.Query()
	f := ListFilter{BelowMin: qs.Get("below_min") == "true", Search: qs.Get("q")}
	ctx := r.Context()
	ms, total, err := h.svc.List(ctx, auth.ClinicID(ctx), f, p)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteList(w, toMaterialResponses(ms), p, total)
}

func (h *Handler) Get(w http.ResponseWriter, r *http.Request) {
	id, ok := urlID(w, r, ErrMaterialNotFound)
	if !ok {
		return
	}
	ctx := r.Context()
	m, err := h.svc.Get(ctx, auth.ClinicID(ctx), id)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, toMaterialResponse(m))
}

func (h *Handler) Create(w http.ResponseWriter, r *http.Request) {
	var req materialRequest
	if err := httpx.Bind(r, &req); err != nil {
		httpx.WriteError(w, err)
		return
	}
	ctx := r.Context()
	m, err := h.svc.Create(ctx, auth.ClinicID(ctx), req.toData())
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, toMaterialResponse(m))
}

func (h *Handler) Update(w http.ResponseWriter, r *http.Request) {
	id, ok := urlID(w, r, ErrMaterialNotFound)
	if !ok {
		return
	}
	var req materialRequest
	if err := httpx.Bind(r, &req); err != nil {
		httpx.WriteError(w, err)
		return
	}
	ctx := r.Context()
	m, err := h.svc.Update(ctx, auth.ClinicID(ctx), id, req.toData())
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, toMaterialResponse(m))
}

// Movements atende GET /materials/{id}/movements.
func (h *Handler) Movements(w http.ResponseWriter, r *http.Request) {
	id, ok := urlID(w, r, ErrMaterialNotFound)
	if !ok {
		return
	}
	p, err := httpx.ParsePagination(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	ctx := r.Context()
	ms, total, err := h.svc.Movements(ctx, auth.ClinicID(ctx), id, p)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteList(w, toMovementResponses(ms), p, total)
}

// Receive atende POST /materials/{id}/entries.
func (h *Handler) Receive(w http.ResponseWriter, r *http.Request) {
	id, ok := urlID(w, r, ErrMaterialNotFound)
	if !ok {
		return
	}
	var req entryRequest
	if err := httpx.Bind(r, &req); err != nil {
		httpx.WriteError(w, err)
		return
	}
	ctx := r.Context()
	m, err := h.svc.Receive(ctx, auth.ClinicID(ctx), auth.UserID(ctx), id, req.Quantity, req.UnitCostCents)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, toMaterialResponse(m))
}

// Adjust atende POST /materials/{id}/adjustments.
func (h *Handler) Adjust(w http.ResponseWriter, r *http.Request) {
	id, ok := urlID(w, r, ErrMaterialNotFound)
	if !ok {
		return
	}
	var req adjustmentRequest
	if err := httpx.Bind(r, &req); err != nil {
		httpx.WriteError(w, err)
		return
	}
	ctx := r.Context()
	m, err := h.svc.Adjust(ctx, auth.ClinicID(ctx), auth.UserID(ctx), id, req.Counted, req.Reason)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, toMaterialResponse(m))
}

// ProcedureMaterials atende GET /procedures/{id}/materials.
func (h *Handler) ProcedureMaterials(w http.ResponseWriter, r *http.Request) {
	id, ok := urlID(w, r, procedures.ErrProcedureNotFound)
	if !ok {
		return
	}
	ctx := r.Context()
	us, err := h.svc.ProcedureMaterials(ctx, auth.ClinicID(ctx), id)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, ToUsageResponses(us))
}

// ReplaceProcedureMaterials atende PUT /procedures/{id}/materials.
func (h *Handler) ReplaceProcedureMaterials(w http.ResponseWriter, r *http.Request) {
	id, ok := urlID(w, r, procedures.ErrProcedureNotFound)
	if !ok {
		return
	}
	var req usagesRequest
	if err := httpx.Bind(r, &req); err != nil {
		httpx.WriteError(w, err)
		return
	}
	ctx := r.Context()
	us, err := h.svc.ReplaceProcedureMaterials(ctx, auth.ClinicID(ctx), id, req.toUsages())
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, ToUsageResponses(us))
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
