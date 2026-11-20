package reports

import (
	"github.com/go-chi/chi/v5"

	"github.com/jardelkuhnen/odontoluna/api/internal/platform/auth"
)

// Routes registra os relatórios, só para admin (AGENTS.md §7).
func Routes(h *Handler) chi.Router {
	r := chi.NewRouter()
	r.Use(auth.RequireRole(auth.Admin))
	r.Get("/received", h.Received)
	r.Get("/revenue-by-month", h.RevenueByMonth)
	return r
}
