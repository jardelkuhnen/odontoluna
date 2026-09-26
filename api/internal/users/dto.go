package users

import (
	"github.com/google/uuid"

	"github.com/jardelkuhnen/odontoluna/api/internal/platform/auth"
)

type userRequest struct {
	Name  string  `json:"name" validate:"required,max=200"`
	Email string  `json:"email" validate:"required,email,max=254"`
	Role  string  `json:"role" validate:"required,oneof=admin dentist reception"`
	CRO   *string `json:"cro" validate:"omitempty,max=30"`
}

// createUserRequest repete os campos de userRequest: com struct embutida o
// validador devolveria "userRequest.email" em vez de "email".
type createUserRequest struct {
	Name     string  `json:"name" validate:"required,max=200"`
	Email    string  `json:"email" validate:"required,email,max=254"`
	Role     string  `json:"role" validate:"required,oneof=admin dentist reception"`
	CRO      *string `json:"cro" validate:"omitempty,max=30"`
	Password string  `json:"password" validate:"required,min=8,max=72"`
}

func (r createUserRequest) input() UserInput {
	return userRequest{Name: r.Name, Email: r.Email, Role: r.Role, CRO: r.CRO}.input()
}

func (r userRequest) input() UserInput {
	return UserInput{Name: r.Name, Email: r.Email, Role: auth.Role(r.Role), CRO: r.CRO}
}

type userResponse struct {
	ID     uuid.UUID `json:"id"`
	Name   string    `json:"name"`
	Email  string    `json:"email"`
	Role   auth.Role `json:"role"`
	CRO    *string   `json:"cro"`
	Active bool      `json:"active"`
}

// professionalResponse é o dentista como a agenda o vê, sem dados de conta.
type professionalResponse struct {
	ID   uuid.UUID `json:"id"`
	Name string    `json:"name"`
	CRO  *string   `json:"cro"`
}

func toUserResponse(u User) userResponse {
	return userResponse{ID: u.ID, Name: u.Name, Email: u.Email, Role: u.Role, CRO: u.CRO, Active: u.Active}
}

func toProfessionalResponse(u User) professionalResponse {
	return professionalResponse{ID: u.ID, Name: u.Name, CRO: u.CRO}
}

func mapSlice[T, R any](in []T, f func(T) R) []R {
	out := make([]R, len(in))
	for i, v := range in {
		out[i] = f(v)
	}
	return out
}
