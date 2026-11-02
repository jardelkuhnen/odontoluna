package clinicapp

import (
	"context"
	"net/http"
)

type ctxKey string

const (
	keyClinic ctxKey = "clinic_id"
	keyUser   ctxKey = "user_id"
	keyRole   ctxKey = "role"
)

const (
	RoleAdmin     = "admin"
	RoleDentist   = "dentist"
	RoleReception = "reception"
)

// Authenticate valida o JWT e coloca clinic_id, user_id e role no contexto.
func Authenticate(verify func(token string) (clinicID, userID, role string, err error)) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			clinicID, userID, role, err := verify(r.Header.Get("Authorization"))
			if err != nil {
				http.Error(w, "unauthorized", http.StatusUnauthorized)
				return
			}
			ctx := context.WithValue(r.Context(), keyClinic, clinicID)
			ctx = context.WithValue(ctx, keyUser, userID)
			ctx = context.WithValue(ctx, keyRole, role)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

func ClinicID(ctx context.Context) string { s, _ := ctx.Value(keyClinic).(string); return s }
func UserID(ctx context.Context) string   { s, _ := ctx.Value(keyUser).(string); return s }
func Role(ctx context.Context) string     { s, _ := ctx.Value(keyRole).(string); return s }

// RequireRole responde 403 quando o papel do token não está na lista.
func RequireRole(roles ...string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			for _, role := range roles {
				if Role(r.Context()) == role {
					next.ServeHTTP(w, r)
					return
				}
			}
			http.Error(w, "forbidden", http.StatusForbidden)
		})
	}
}
