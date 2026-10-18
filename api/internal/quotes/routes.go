package quotes

import (
	"github.com/go-chi/chi/v5"

	"github.com/jardelkuhnen/odontoluna/api/internal/platform/auth"
)

// Routes monta /api/v1/quotes: leitura para todos, escrita e mudança de
// estado só admin e dentist (AGENTS.md §7).
func Routes(h *Handler) chi.Router {
	r := chi.NewRouter()
	r.Get("/", h.List)
	r.Get("/{id}", h.Get)
	r.Group(func(r chi.Router) {
		r.Use(auth.RequireRole(auth.Admin, auth.Dentist))
		r.Post("/", h.Create)
		r.Put("/{id}", h.Update)
		r.Post("/{id}/present", h.Present)
		r.Post("/{id}/accept", h.Accept)
		r.Post("/{id}/reject", h.Reject)
		r.Post("/{id}/reopen", h.Reopen)
	})
	return r
}
