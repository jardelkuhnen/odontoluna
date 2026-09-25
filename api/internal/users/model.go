// Package users é o domínio de usuários (membros da equipe). Por enquanto só
// o que a autenticação precisa; o cadastro da equipe entra na T-13.
package users

import (
	"time"

	"github.com/google/uuid"

	"github.com/jardelkuhnen/odontoluna/api/internal/platform/auth"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/httpx"
)

type User struct {
	ID              uuid.UUID
	ClinicID        uuid.UUID
	Name            string
	Email           string
	PasswordHash    string
	Role            auth.Role
	CRO             *string
	EmailVerifiedAt *time.Time
	Active          bool
}

var ErrUserNotFound = httpx.NotFound("Usuário não encontrado")
