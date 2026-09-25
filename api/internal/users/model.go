// Package users é o domínio de usuários (membros da equipe): o que a
// autenticação precisa e o cadastro da equipe pelo admin.
package users

import (
	"strings"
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

// UserInput são os dados editáveis de um membro da equipe.
type UserInput struct {
	Name  string
	Email string
	Role  auth.Role
	CRO   *string
}

var (
	ErrUserNotFound   = httpx.NotFound("Usuário não encontrado")
	ErrEmailTaken     = httpx.Conflict("Já existe um usuário com este e-mail")
	ErrDeactivateSelf = httpx.Conflict("Você não pode desativar a sua própria conta")
	ErrDemoteSelf     = httpx.Conflict("Você não pode remover o seu próprio papel de administrador")
	ErrLastAdmin      = httpx.Conflict("A clínica precisa de pelo menos um administrador ativo")
)

// normalize tira espaços das pontas e trata CRO em branco como ausente.
// CRO é obrigatório para dentista.
func (in UserInput) normalize() (UserInput, error) {
	in.Name = strings.TrimSpace(in.Name)
	in.Email = strings.TrimSpace(in.Email)
	if in.CRO != nil {
		cro := strings.TrimSpace(*in.CRO)
		in.CRO = &cro
		if cro == "" {
			in.CRO = nil
		}
	}
	if in.Role == auth.Dentist && in.CRO == nil {
		return in, httpx.ValidationError(map[string]string{"cro": "Obrigatório para dentista"})
	}
	return in, nil
}

// checkDeactivate diz se actorID pode desativar target, sabendo quantos
// admins ativos a clínica tem.
func checkDeactivate(actorID uuid.UUID, target User, activeAdmins int) error {
	if target.ID == actorID {
		return ErrDeactivateSelf
	}
	return checkLastAdmin(target, activeAdmins)
}

// checkRoleChange diz se actorID pode trocar o papel de target para role.
// Só importa quando um admin deixa de ser admin.
func checkRoleChange(actorID uuid.UUID, target User, role auth.Role, activeAdmins int) error {
	if target.Role != auth.Admin || role == auth.Admin {
		return nil
	}
	if target.ID == actorID {
		return ErrDemoteSelf
	}
	return checkLastAdmin(target, activeAdmins)
}

// checkLastAdmin impede tirar o último admin ativo da clínica.
func checkLastAdmin(target User, activeAdmins int) error {
	if target.Role == auth.Admin && target.Active && activeAdmins <= 1 {
		return ErrLastAdmin
	}
	return nil
}
