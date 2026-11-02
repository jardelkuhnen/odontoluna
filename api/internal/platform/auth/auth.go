// Package auth cuida de senha, tokens e do acesso por papel (AGENTS.md §7).
package auth

import (
	"context"

	"github.com/google/uuid"
)

// Role é o papel do usuário; os três são fixos (AGENTS.md §7).
type Role string

const (
	Admin     Role = "admin"
	Dentist   Role = "dentist"
	Reception Role = "reception"
)

// Claims identifica quem fez a requisição. Vem só do access token: o
// clinic_id de uma requisição nunca é lido do corpo, da query ou da URL.
type Claims struct {
	UserID   uuid.UUID
	ClinicID uuid.UUID
	Role     Role
	// SessionID é o jti do access token: identifica o login usado na
	// requisição (trilha de auditoria). Vazio em token emitido antes do jti.
	SessionID string
}

type ctxKey struct{}

// WithClaims guarda as claims no contexto; usado pelo Authenticate.
func WithClaims(ctx context.Context, c Claims) context.Context {
	return context.WithValue(ctx, ctxKey{}, c)
}

// ClinicID, UserID e UserRole leem as claims colocadas pelo Authenticate. Chamar
// fora de rota autenticada é erro de programação e entra em pânico (vira
// 500), em vez de seguir com um clinic_id vazio.
func ClinicID(ctx context.Context) uuid.UUID { return mustClaims(ctx).ClinicID }
func UserID(ctx context.Context) uuid.UUID   { return mustClaims(ctx).UserID }
func UserRole(ctx context.Context) Role      { return mustClaims(ctx).Role }

// SessionID devolve o jti do access token da requisição.
func SessionID(ctx context.Context) string { return mustClaims(ctx).SessionID }

func mustClaims(ctx context.Context) Claims {
	c, ok := ctx.Value(ctxKey{}).(Claims)
	if !ok {
		panic("auth: request without claims; route is missing auth.Authenticate")
	}
	return c
}
