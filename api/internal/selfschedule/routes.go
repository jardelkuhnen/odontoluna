package selfschedule

import (
	"github.com/go-chi/chi/v5"

	"github.com/jardelkuhnen/odontoluna/api/internal/platform/auth"
)

// Routes monta /api/v1/clinic/self-service: leitura para todos, alteração só
// admin (AGENTS.md §7).
func Routes(h *Handler) chi.Router {
	r := chi.NewRouter()
	r.Get("/", h.Get)
	r.With(auth.RequireRole(auth.Admin)).Put("/", h.Put)
	return r
}
