package receivables

import (
	"encoding/csv"
	"log/slog"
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

// parseFilter lê ?status=&due=&dentist_id=&q= da lista, do resumo e da exportação.
func parseFilter(r *http.Request) (Filter, error) {
	q := r.URL.Query()
	return newFilter(q.Get("status"), q.Get("due"), q.Get("dentist_id"), q.Get("q"))
}

// List atende GET /receivables?status=&due=&dentist_id=&q=&page=&page_size=.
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
	ctx := r.Context()
	rows, total, err := h.svc.List(ctx, auth.ClinicID(ctx), f, page, time.Now())
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteList(w, toReceivables(rows), page, total)
}

// Summary atende GET /receivables/summary (mesmos filtros da lista, que só
// valem para groups).
func (h *Handler) Summary(w http.ResponseWriter, r *http.Request) {
	f, err := parseFilter(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	ctx := r.Context()
	s, err := h.svc.Summary(ctx, auth.ClinicID(ctx), f, time.Now())
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, toSummary(s))
}

// Export atende GET /receivables/export: o CSV do filtro atual, sem
// paginação. Vai com BOM para o Excel reconhecer o UTF-8.
func (h *Handler) Export(w http.ResponseWriter, r *http.Request) {
	f, err := parseFilter(r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	ctx, now := r.Context(), time.Now()
	rows, err := h.svc.Export(ctx, auth.ClinicID(ctx), f, now)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="contas-a-receber-`+dateOf(now).Format(dateLayout)+`.csv"`)
	if _, err := w.Write([]byte("\xEF\xBB\xBF")); err != nil {
		slog.ErrorContext(ctx, "write csv", "err", err)
		return
	}
	cw := csv.NewWriter(w)
	cw.Comma = ';'
	cw.UseCRLF = true
	if err := cw.WriteAll(csvRecords(rows)); err != nil {
		slog.ErrorContext(ctx, "write csv", "err", err)
	}
}
