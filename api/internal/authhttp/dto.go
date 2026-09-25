package authhttp

import (
	"github.com/google/uuid"

	"github.com/jardelkuhnen/odontoluna/api/internal/platform/auth"
	"github.com/jardelkuhnen/odontoluna/api/internal/users"
)

type loginRequest struct {
	Email    string `json:"email" validate:"required,email"`
	Password string `json:"password" validate:"required"`
}

type refreshRequest struct {
	RefreshToken string `json:"refresh_token" validate:"required"`
}

type sessionResponse struct {
	AccessToken  string       `json:"access_token"`
	RefreshToken string       `json:"refresh_token"`
	ExpiresIn    int          `json:"expires_in"` // segundos
	User         userResponse `json:"user"`
}

type userResponse struct {
	ID    uuid.UUID `json:"id"`
	Name  string    `json:"name"`
	Email string    `json:"email"`
	Role  auth.Role `json:"role"`
	CRO   *string   `json:"cro"`
}

type meResponse struct {
	User   userResponse   `json:"user"`
	Clinic clinicResponse `json:"clinic"`
}

type clinicResponse struct {
	ID        uuid.UUID `json:"id"`
	TradeName string    `json:"trade_name"`
}

func toSessionResponse(s Session) sessionResponse {
	return sessionResponse{
		AccessToken:  s.AccessToken,
		RefreshToken: s.RefreshToken,
		ExpiresIn:    int(s.ExpiresIn.Seconds()),
		User:         toUserResponse(s.User),
	}
}

func toUserResponse(u users.User) userResponse {
	return userResponse{ID: u.ID, Name: u.Name, Email: u.Email, Role: u.Role, CRO: u.CRO}
}

func toMeResponse(m Me) meResponse {
	return meResponse{
		User:   toUserResponse(m.User),
		Clinic: clinicResponse{ID: m.Clinic.ID, TradeName: m.Clinic.TradeName},
	}
}
