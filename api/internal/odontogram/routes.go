package odontogram

import (
	"github.com/go-chi/chi/v5"

	"github.com/jardelkuhnen/odontoluna/api/internal/platform/auth"
)

// Routes registra o odontograma: leitura para todos os papéis e edição só
// para admin e dentist (AGENTS.md §7). Os caminhos ficam sob /patients, então
// internal/server chama Routes num r.Group do grupo autenticado em vez de
// montar um prefixo; o chi prefere estas rotas ao Mount de patients.
func Routes(h *Handler) func(chi.Router) {
	return func(r chi.Router) {
		r.Get("/patients/{id}/odontogram", h.List)
		r.Get("/patients/{id}/odontogram/teeth/{tooth}/history", h.History)
		r.Group(func(r chi.Router) {
			r.Use(auth.RequireRole(auth.Admin, auth.Dentist))
			r.Put("/patients/{id}/odontogram/marks", h.Set)
			r.Delete("/patients/{id}/odontogram/marks/{mark_id}", h.Remove)
			r.Post("/patients/{id}/odontogram/marks/{mark_id}/perform", h.Perform)
		})
	}
}
