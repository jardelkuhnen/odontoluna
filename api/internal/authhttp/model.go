// Package authhttp expõe login, refresh, logout e /me (AGENTS.md §7).
package authhttp

import (
	"errors"
	"time"

	"github.com/google/uuid"

	"github.com/jardelkuhnen/odontoluna/api/internal/platform/httpx"
	"github.com/jardelkuhnen/odontoluna/api/internal/users"
)

var (
	ErrInvalidCredentials  = httpx.Unauthorized("invalid_credentials", "E-mail ou senha inválidos")
	ErrUserInactive        = httpx.Unauthorized("user_inactive", "Usuário desativado. Fale com o administrador da clínica.")
	ErrEmailNotVerified    = httpx.Unauthorized("email_not_verified", "Confirme seu e-mail antes de entrar")
	ErrInvalidRefreshToken = httpx.Unauthorized("invalid_refresh_token", "Sessão expirada. Entre novamente.")

	// errRefreshReused: token já rotacionado usado de novo. Pode ter vazado,
	// então todas as sessões do usuário são encerradas.
	errRefreshReused = errors.New("authhttp: refresh token reused")
)

// Session é o resultado do login e do refresh.
type Session struct {
	AccessToken  string
	RefreshToken string
	ExpiresIn    time.Duration
	User         users.User
}

// Me é o usuário autenticado com a sua clínica.
type Me struct {
	User   users.User
	Clinic Clinic
}

type Clinic struct {
	ID        uuid.UUID
	TradeName string
}

type refreshToken struct {
	ID        uuid.UUID
	UserID    uuid.UUID
	ExpiresAt time.Time
	RevokedAt *time.Time
}

// canSignIn diz se o usuário, com a senha já conferida, pode ter sessão.
func canSignIn(u users.User) error {
	if !u.Active {
		return ErrUserInactive
	}
	if u.EmailVerifiedAt == nil {
		return ErrEmailNotVerified
	}
	return nil
}

// checkRefresh diz se o refresh token ainda pode ser trocado em now.
func checkRefresh(rt refreshToken, now time.Time) error {
	if rt.RevokedAt != nil {
		return errRefreshReused
	}
	if !now.Before(rt.ExpiresAt) {
		return ErrInvalidRefreshToken
	}
	return nil
}
