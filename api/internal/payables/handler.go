package payables

import (
	"encoding/csv"
	"log/slog"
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

// List atende GET /payables?status=&due=&category=&q=&page=&page_size=.
func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	f, err := parseFilter(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	page, err := httpx.ParsePagination(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	ps, total, err := h.svc.List(r.Context(), auth.ClinicID(r.Context()), f, page)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteList(w, toResponses(ps), page, total)
}

// Summary atende GET /payables/summary (mesmos filtros da lista, que só
// valem para groups).
func (h *Handler) Summary(w http.ResponseWriter, r *http.Request) {
	f, err := parseFilter(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	s, err := h.svc.Summary(r.Context(), auth.ClinicID(r.Context()), f)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, toSummary(s))
}

// Export atende GET /payables/export: o CSV do filtro atual, sem paginação.
// Vai com BOM para o Excel reconhecer o UTF-8.
func (h *Handler) Export(w http.ResponseWriter, r *http.Request) {
	f, err := parseFilter(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	ps, err := h.svc.Export(r.Context(), auth.ClinicID(r.Context()), f)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="contas-a-pagar-`+Today(time.Now()).Format(dateLayout)+`.csv"`)
	if _, err := w.Write([]byte("\xEF\xBB\xBF")); err != nil {
		slog.ErrorContext(r.Context(), "write csv", "err", err)
		return
	}
	cw := csv.NewWriter(w)
	cw.Comma = ';'
	cw.UseCRLF = true
	if err := cw.WriteAll(csvRecords(ps)); err != nil {
		slog.ErrorContext(r.Context(), "write csv", "err", err)
	}
}

// Create atende POST /payables.
func (h *Handler) Create(w http.ResponseWriter, r *http.Request) {
	var req createRequest
	if err := httpx.Bind(r, &req); err != nil {
		httpx.WriteError(w, err)
		return
	}
	ctx := r.Context()
	p, err := h.svc.Create(ctx, auth.ClinicID(ctx), auth.UserID(ctx), req.toFields())
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, toResponse(p))
}

// Get atende GET /payables/{id}.
func (h *Handler) Get(w http.ResponseWriter, r *http.Request) {
	id, ok := urlID(w, r)
	if !ok {
		return
	}
	p, err := h.svc.Get(r.Context(), auth.ClinicID(r.Context()), id)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, toResponse(p))
}

// Update atende PATCH /payables/{id}.
func (h *Handler) Update(w http.ResponseWriter, r *http.Request) {
	id, ok := urlID(w, r)
	if !ok {
		return
	}
	var req updateRequest
	if err := httpx.Bind(r, &req); err != nil {
		httpx.WriteError(w, err)
		return
	}
	p, err := h.svc.Update(r.Context(), auth.ClinicID(r.Context()), id, req.toPatch())
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, toResponse(p))
}

// Archive atende DELETE /payables/{id}.
func (h *Handler) Archive(w http.ResponseWriter, r *http.Request) {
	id, ok := urlID(w, r)
	if !ok {
		return
	}
	if err := h.svc.Archive(r.Context(), auth.ClinicID(r.Context()), id); err != nil {
		httpx.WriteError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// Pay atende POST /payables/{id}/pay.
func (h *Handler) Pay(w http.ResponseWriter, r *http.Request) {
	id, ok := urlID(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	p, err := h.svc.Pay(ctx, auth.ClinicID(ctx), auth.UserID(ctx), id)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, toResponse(p))
}

// Unpay atende POST /payables/{id}/unpay.
func (h *Handler) Unpay(w http.ResponseWriter, r *http.Request) {
	id, ok := urlID(w, r)
	if !ok {
		return
	}
	p, err := h.svc.Unpay(r.Context(), auth.ClinicID(r.Context()), id)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, toResponse(p))
}

// RequestAttachment atende POST /payables/{id}/attachment: devolve a URL
// para o cliente enviar o arquivo com PUT, com o Content-Type e o tamanho
// declarados.
func (h *Handler) RequestAttachment(w http.ResponseWriter, r *http.Request) {
	id, ok := urlID(w, r)
	if !ok {
		return
	}
	var req attachmentRequest
	if err := httpx.Bind(r, &req); err != nil {
		httpx.WriteError(w, err)
		return
	}
	url, expires, err := h.svc.RequestAttachment(r.Context(), auth.ClinicID(r.Context()), id, req.Name, req.ContentType, req.SizeBytes)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, uploadResponse{UploadURL: url, ExpiresAt: expires.UTC()})
}

// ConfirmAttachment atende POST /payables/{id}/attachment/confirm.
func (h *Handler) ConfirmAttachment(w http.ResponseWriter, r *http.Request) {
	id, ok := urlID(w, r)
	if !ok {
		return
	}
	p, err := h.svc.ConfirmAttachment(r.Context(), auth.ClinicID(r.Context()), id)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, toResponse(p))
}

// Attachment atende GET /payables/{id}/attachment: devolve a URL assinada,
// não o arquivo. `?disposition=inline` assina para exibir no navegador; o
// padrão (`attachment`) assina para baixar.
func (h *Handler) Attachment(w http.ResponseWriter, r *http.Request) {
	id, ok := urlID(w, r)
	if !ok {
		return
	}
	inline, ok := parseDisposition(r.URL.Query().Get("disposition"))
	if !ok {
		httpx.WriteError(w, errDisposition)
		return
	}
	a, url, expires, err := h.svc.AttachmentURL(r.Context(), auth.ClinicID(r.Context()), id, inline)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, downloadResponse{Name: a.Name, URL: url, ExpiresAt: expires.UTC()})
}

func parseFilter(r *http.Request) (Filter, error) {
	q := r.URL.Query()
	return newFilter(q.Get("status"), q.Get("due"), q.Get("category"), q.Get("q"))
}

// urlID lê o {id} da rota; id que não é UUID é "não encontrada".
func urlID(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, ErrPayableNotFound)
		return uuid.Nil, false
	}
	return id, true
}
