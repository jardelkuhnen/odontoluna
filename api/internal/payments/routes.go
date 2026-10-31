package payments

import (
	"github.com/go-chi/chi/v5"

	"github.com/jardelkuhnen/odontoluna/api/internal/platform/auth"
)

// Routes registra pagamentos, estornos, saldo e extrato (AGENTS.md §7):
// leitura para todos, escrita só admin e reception. Os caminhos ficam sob
// /payments, /quotes e /patients, então internal/server chama Routes num
// r.Group do grupo autenticado; o chi prefere estas rotas aos Mount desses
// domínios.
func Routes(h *Handler) func(chi.Router) {
	return func(r chi.Router) {
		r.Get("/quotes/{id}/balance", h.Balance)
		r.Get("/patients/{id}/statement", h.Statement)
		r.Group(func(r chi.Router) {
			r.Use(auth.RequireRole(auth.Admin, auth.Reception))
			r.Post("/payments", h.Create)
			r.Post("/payments/{id}/refund", h.Refund)
		})
	}
}
