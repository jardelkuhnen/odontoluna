package receivables

import (
	"github.com/go-chi/chi/v5"

	"github.com/jardelkuhnen/odontoluna/api/internal/platform/auth"
)

// Routes registra as parcelas do orçamento (AGENTS.md §7): leitura para
// todos, troca só admin e reception. A lista de contas a receber, o resumo e
// a exportação são só de admin e reception. Os caminhos ficam sob /quotes, então
// internal/server chama Routes num r.Group do grupo autenticado; o chi
// prefere estas rotas ao Mount do domínio quotes.
func Routes(h *Handler) func(chi.Router) {
	return func(r chi.Router) {
		r.Get("/quotes/{id}/installments", h.Installments)
		r.Group(func(r chi.Router) {
			r.Use(auth.RequireRole(auth.Admin, auth.Reception))
			r.Put("/quotes/{id}/installments", h.ReplaceInstallments)
			r.Get("/receivables", h.List)
			r.Get("/receivables/summary", h.Summary)
			r.Get("/receivables/export", h.Export)
		})
	}
}
