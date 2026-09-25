package authhttp

import "github.com/go-chi/chi/v5"

// Routes monta as rotas públicas em /api/v1/auth. O /me fica no grupo
// autenticado do router (internal/server).
func Routes(h *Handler) chi.Router {
	r := chi.NewRouter()
	r.Post("/login", h.Login)
	r.Post("/refresh", h.Refresh)
	r.Post("/logout", h.Logout)
	return r
}
