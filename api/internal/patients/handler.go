package patients

import (
	"net/http"
	"strconv"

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
	page, err := httpx.ParsePagination(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	archived, err := parseArchived(r.URL.Query().Get("archived"))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	ctx := r.Context()
	ps, total, err := h.svc.List(ctx, auth.ClinicID(ctx), ListFilter{
		Query: r.URL.Query().Get("q"), Archived: archived, Page: page,
	})
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteList(w, toResponses(ps), page, total)
}

func (h *Handler) Create(w http.ResponseWriter, r *http.Request) {
	var req patientRequest
	if err := httpx.Bind(r, &req); err != nil {
		httpx.WriteError(w, err)
		return
	}
	ctx := r.Context()
	p, err := h.svc.Create(ctx, auth.ClinicID(ctx), req.toData())
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, toResponse(p))
}

func (h *Handler) Get(w http.ResponseWriter, r *http.Request) {
	id, ok := patientID(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	p, err := h.svc.Get(ctx, auth.ClinicID(ctx), id)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, toResponse(p))
}

func (h *Handler) Update(w http.ResponseWriter, r *http.Request) {
	id, ok := patientID(w, r)
	if !ok {
		return
	}
	var req patientRequest
	if err := httpx.Bind(r, &req); err != nil {
		httpx.WriteError(w, err)
		return
	}
	ctx := r.Context()
	p, err := h.svc.Update(ctx, auth.ClinicID(ctx), id, req.toData())
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, toResponse(p))
}

func (h *Handler) Archive(w http.ResponseWriter, r *http.Request)   { h.setArchived(w, r, true) }
func (h *Handler) Unarchive(w http.ResponseWriter, r *http.Request) { h.setArchived(w, r, false) }

func (h *Handler) setArchived(w http.ResponseWriter, r *http.Request, archived bool) {
	id, ok := patientID(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	p, err := h.svc.SetArchived(ctx, auth.ClinicID(ctx), id, archived)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, toResponse(p))
}

// GetAnamnesis devolve a anamnese, ou "data": null quando o paciente ainda
// não tem anamnese.
func (h *Handler) GetAnamnesis(w http.ResponseWriter, r *http.Request) {
	id, ok := patientID(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	a, err := h.svc.GetAnamnesis(ctx, auth.ClinicID(ctx), id)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if a == nil {
		httpx.WriteJSON(w, http.StatusOK, nil)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, toAnamnesisResponse(*a))
}

// PutAnamnesis grava a anamnese inteira (admin e dentista).
func (h *Handler) PutAnamnesis(w http.ResponseWriter, r *http.Request) {
	id, ok := patientID(w, r)
	if !ok {
		return
	}
	var req anamnesisRequest
	if err := httpx.Bind(r, &req); err != nil {
		httpx.WriteError(w, err)
		return
	}
	ctx := r.Context()
	a, err := h.svc.SaveAnamnesis(ctx, auth.ClinicID(ctx), id, auth.UserID(ctx), req.toData())
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, toAnamnesisResponse(a))
}

// patientID lê o {id} da rota; id que não é UUID é "não encontrado".
func patientID(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, ErrPatientNotFound)
		return uuid.Nil, false
	}
	return id, true
}

// parseArchived: vazio é false (só ativos); "true" lista os arquivados.
func parseArchived(s string) (bool, error) {
	if s == "" {
		return false, nil
	}
	b, err := strconv.ParseBool(s)
	if err != nil {
		return false, httpx.ValidationError(map[string]string{"archived": "Deve ser true ou false"})
	}
	return b, nil
}
