package patients

import (
	"github.com/go-chi/chi/v5"

	"github.com/jardelkuhnen/odontoluna/api/internal/platform/auth"
)

// Routes monta /api/v1/patients. Todos os papéis (AGENTS.md §7), exceto
// gravar a anamnese: só admin e dentista.
func Routes(h *Handler) chi.Router {
	r := chi.NewRouter()
	r.Get("/", h.List)
	r.Post("/", h.Create)
	r.Get("/{id}", h.Get)
	r.Put("/{id}", h.Update)
	r.Post("/{id}/archive", h.Archive)
	r.Post("/{id}/unarchive", h.Unarchive)
	r.Get("/{id}/anamnesis", h.GetAnamnesis)
	r.With(auth.RequireRole(auth.Admin, auth.Dentist)).Put("/{id}/anamnesis", h.PutAnamnesis)
	return r
}
