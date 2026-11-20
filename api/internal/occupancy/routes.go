package occupancy

import "github.com/go-chi/chi/v5"

// Routes monta /api/v1/occupancy. Qualquer papel autenticado lê: a agenda já
// é de todos (AGENTS.md §7) e a ocupação não traz valores.
func Routes(h *Handler) chi.Router {
	r := chi.NewRouter()
	r.Get("/", h.Get)
	r.Get("/heatmap", h.Heatmap)
	return r
}
