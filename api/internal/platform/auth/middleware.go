package auth

import (
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/jardelkuhnen/odontoluna/api/internal/platform/httpx"
)

// Authenticate exige "Authorization: Bearer <access token>" válido e coloca
// as claims no contexto. Sem token ou com token inválido: 401.
func Authenticate(j *JWT) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
			if !ok || token == "" {
				httpx.WriteError(w, httpx.ErrUnauthorized)
				return
			}
			claims, err := j.Parse(token, time.Now())
			if err != nil {
				httpx.WriteError(w, httpx.ErrUnauthorized)
				return
			}
			next.ServeHTTP(w, r.WithContext(WithClaims(r.Context(), claims)))
		})
	}
}

// RequireRole deixa passar só os papéis informados; os demais recebem 403.
// Usar depois do Authenticate:
//
//	r.With(auth.RequireRole(auth.Admin, auth.Dentist)).Post("/", h.Create)
func RequireRole(roles ...Role) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if !slices.Contains(roles, UserRole(r.Context())) {
				httpx.WriteError(w, httpx.ErrForbidden)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
