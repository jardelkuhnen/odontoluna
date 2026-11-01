package visitcharges

import (
	"github.com/go-chi/chi/v5"

	"github.com/jardelkuhnen/odontoluna/api/internal/platform/auth"
)

// Routes monta /api/v1/visit-charges: leitura para todos, desconto só admin
// e reception (AGENTS.md §7). O pagamento da cobrança é o POST /payments.
func Routes(h *Handler) chi.Router {
	r := chi.NewRouter()
	r.Get("/", h.List)
	r.Get("/preview", h.Preview)
	r.Get("/{id}", h.Get)
	r.Group(func(r chi.Router) {
		r.Use(auth.RequireRole(auth.Admin, auth.Reception))
		r.Post("/{id}/discount", h.Discount)
	})
	return r
}
