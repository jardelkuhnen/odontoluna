package documents

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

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

// Upload atende POST /patients/{id}/documents.
func (h *Handler) Upload(w http.ResponseWriter, r *http.Request) {
	patientID, ok := urlID(w, r, patients.ErrPatientNotFound)
	if !ok {
		return
	}
	var req uploadRequest
	if err := httpx.Bind(r, &req); err != nil {
		httpx.WriteError(w, err)
		return
	}
	ctx := r.Context()
	d, url, expires, err := h.svc.Upload(ctx, auth.ClinicID(ctx), auth.UserID(ctx), auth.UserRole(ctx),
		patientID, req.Category, req.Name, req.ContentType, req.SizeBytes)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, uploadResponse{
		documentResponse: toResponse(d), UploadURL: url, ExpiresAt: expires.UTC(),
	})
}

// Confirm atende POST /documents/{id}/confirm.
func (h *Handler) Confirm(w http.ResponseWriter, r *http.Request) {
	id, ok := urlID(w, r, ErrDocumentNotFound)
	if !ok {
		return
	}
	ctx := r.Context()
	d, err := h.svc.Confirm(ctx, auth.ClinicID(ctx), auth.UserRole(ctx), id)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, toResponse(d))
}

// ListByPatient atende GET /patients/{id}/documents?category=.
func (h *Handler) ListByPatient(w http.ResponseWriter, r *http.Request) {
	patientID, ok := urlID(w, r, patients.ErrPatientNotFound)
	if !ok {
		return
	}
	page, err := httpx.ParsePagination(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	ctx := r.Context()
	ds, total, err := h.svc.List(ctx, auth.ClinicID(ctx), auth.UserRole(ctx), patientID, r.URL.Query().Get("category"), page)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteList(w, toResponses(ds), page, total)
}

// Download atende GET /documents/{id}/download: devolve a URL assinada, não
// o arquivo. `?disposition=inline` assina para exibir no navegador; o padrão
// (`attachment`) assina para baixar.
func (h *Handler) Download(w http.ResponseWriter, r *http.Request) {
	id, ok := urlID(w, r, ErrDocumentNotFound)
	if !ok {
		return
	}
	inline, ok := parseDisposition(r.URL.Query().Get("disposition"))
	if !ok {
		httpx.WriteError(w, httpx.ValidationError(map[string]string{"disposition": "Use inline ou attachment"}))
		return
	}
	ctx := r.Context()
	url, expires, err := h.svc.Download(ctx, auth.ClinicID(ctx), auth.UserID(ctx), auth.UserRole(ctx), id, inline)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, downloadResponse{URL: url, ExpiresAt: expires.UTC()})
}

// Delete atende DELETE /documents/{id}.
func (h *Handler) Delete(w http.ResponseWriter, r *http.Request) {
	id, ok := urlID(w, r, ErrDocumentNotFound)
	if !ok {
		return
	}
	ctx := r.Context()
	if err := h.svc.Delete(ctx, auth.ClinicID(ctx), auth.UserID(ctx), auth.UserRole(ctx), id); err != nil {
		httpx.WriteError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// urlID lê o {id} da rota; id que não é UUID é notFound.
func urlID(w http.ResponseWriter, r *http.Request, notFound error) (uuid.UUID, bool) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, notFound)
		return uuid.Nil, false
	}
	return id, true
}
