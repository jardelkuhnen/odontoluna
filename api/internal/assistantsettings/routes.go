package assistantsettings

import (
	"github.com/go-chi/chi/v5"

	"github.com/jardelkuhnen/odontoluna/api/internal/platform/auth"
)

// Routes monta /api/v1/clinic/assistant. Leitura e alteração só admin
// (AGENTS.md §7). O prazo de cancelamento continua em /clinic/self-service.
func Routes(h *Handler) chi.Router {
	r := chi.NewRouter()
	r.Use(auth.RequireRole(auth.Admin))
	r.Get("/", h.Get)
	r.Put("/", h.Put)
	return r
}
