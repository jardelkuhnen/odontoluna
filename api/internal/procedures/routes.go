package procedures

import (
	"github.com/go-chi/chi/v5"

	"github.com/jardelkuhnen/odontoluna/api/internal/platform/auth"
)

// CategoryRoutes monta /api/v1/procedure-categories: leitura para todos,
// escrita só admin (AGENTS.md §7).
func CategoryRoutes(h *Handler) chi.Router {
	r := chi.NewRouter()
	r.Get("/", h.ListCategories)
	r.Group(func(r chi.Router) {
		r.Use(auth.RequireRole(auth.Admin))
		r.Post("/", h.CreateCategory)
		r.Put("/{id}", h.UpdateCategory)
		r.Delete("/{id}", h.DeleteCategory)
	})
	return r
}

// Routes monta /api/v1/procedures: leitura para todos, escrita só admin
// (AGENTS.md §7).
func Routes(h *Handler) chi.Router {
	r := chi.NewRouter()
	r.Get("/", h.List)
	r.Group(func(r chi.Router) {
		r.Use(auth.RequireRole(auth.Admin))
		r.Post("/", h.Create)
		r.Put("/{id}", h.Update)
		r.Delete("/{id}", h.Delete)
	})
	return r
}
