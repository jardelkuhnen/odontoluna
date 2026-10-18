package visitnotes

import (
	"github.com/go-chi/chi/v5"

	"github.com/jardelkuhnen/odontoluna/api/internal/platform/auth"
)

// Routes registra a nota da visita, só para admin e dentist (AGENTS.md §7).
// Os caminhos ficam sob /appointments e /patients, então internal/server
// chama Routes num r.Group do grupo autenticado em vez de montar um prefixo;
// o chi prefere estas rotas aos Mount desses domínios.
func Routes(h *Handler) func(chi.Router) {
	return func(r chi.Router) {
		r.Use(auth.RequireRole(auth.Admin, auth.Dentist))
		r.Get("/appointments/{id}/note", h.Get)
		r.Put("/appointments/{id}/note", h.Save)
		r.Get("/patients/{id}/notes", h.ListByPatient)
	}
}
