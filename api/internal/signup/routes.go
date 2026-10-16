package signup

import "github.com/go-chi/chi/v5"

// Routes monta as rotas públicas do cadastro, montadas em /api/v1/auth
// junto com as de sessão (internal/server).
func Routes(h *Handler) chi.Router {
	r := chi.NewRouter()
	r.Post("/signup", h.Signup)
	r.Post("/verify-email", h.VerifyEmail)
	r.Post("/resend-verification", h.ResendVerification)
	r.Post("/forgot-password", h.ForgotPassword)
	r.Post("/reset-password", h.ResetPassword)
	return r
}
