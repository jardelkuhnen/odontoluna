package procedures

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

// ListCategories devolve todas as categorias ativas, sem paginação (são
// poucas).
func (h *Handler) ListCategories(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	cs, err := h.svc.ListCategories(ctx, auth.ClinicID(ctx))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, toCategoryResponses(cs))
}

func (h *Handler) CreateCategory(w http.ResponseWriter, r *http.Request) {
	var req categoryCreateRequest
	if err := httpx.Bind(r, &req); err != nil {
		httpx.WriteError(w, err)
		return
	}
	ctx := r.Context()
	c, err := h.svc.CreateCategory(ctx, auth.ClinicID(ctx), CategoryData(req))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, toCategoryResponse(c))
}

func (h *Handler) UpdateCategory(w http.ResponseWriter, r *http.Request) {
	id, ok := urlID(w, r, ErrCategoryNotFound)
	if !ok {
		return
	}
	var req categoryUpdateRequest
	if err := httpx.Bind(r, &req); err != nil {
		httpx.WriteError(w, err)
		return
	}
	ctx := r.Context()
	c, err := h.svc.UpdateCategory(ctx, auth.ClinicID(ctx), id, CategoryData(req))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, toCategoryResponse(c))
}

// DeleteCategory arquiva a categoria.
func (h *Handler) DeleteCategory(w http.ResponseWriter, r *http.Request) {
	id, ok := urlID(w, r, ErrCategoryNotFound)
	if !ok {
		return
	}
	ctx := r.Context()
	if err := h.svc.ArchiveCategory(ctx, auth.ClinicID(ctx), id); err != nil {
		httpx.WriteError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// List aceita ?q= (nome ou código), ?category_id= e paginação.
func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	page, err := httpx.ParsePagination(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	categoryID, err := parseCategoryID(r.URL.Query().Get("category_id"))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	ctx := r.Context()
	ps, total, err := h.svc.List(ctx, auth.ClinicID(ctx), ListFilter{
		Query: r.URL.Query().Get("q"), CategoryID: categoryID, Page: page,
	})
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteList(w, toResponses(ps), page, total)
}

func (h *Handler) Create(w http.ResponseWriter, r *http.Request) {
	var req procedureRequest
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

func (h *Handler) Update(w http.ResponseWriter, r *http.Request) {
	id, ok := urlID(w, r, ErrProcedureNotFound)
	if !ok {
		return
	}
	var req procedureRequest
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

// Delete arquiva o procedimento.
func (h *Handler) Delete(w http.ResponseWriter, r *http.Request) {
	id, ok := urlID(w, r, ErrProcedureNotFound)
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

// urlID lê o {id} da URL; id que não é UUID responde notFound.
func urlID(w http.ResponseWriter, r *http.Request, notFound error) (uuid.UUID, bool) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, notFound)
		return uuid.Nil, false
	}
	return id, true
}

// parseCategoryID lê o filtro ?category_id=: vazio é nil (todas), valor que
// não é UUID é erro de validação.
func parseCategoryID(s string) (*uuid.UUID, error) {
	if s == "" {
		return nil, nil
	}
	id, err := uuid.Parse(s)
	if err != nil {
		return nil, httpx.ValidationError(map[string]string{"category_id": "Identificador inválido"})
	}
	return &id, nil
}
