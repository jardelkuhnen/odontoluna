package users

import (
	"context"

	"github.com/google/uuid"
)

type Service struct {
	repo *Repository
}

func NewService(repo *Repository) *Service {
	return &Service{repo: repo}
}

// Get busca o usuário dentro da clínica do token.
func (s *Service) Get(ctx context.Context, clinicID, id uuid.UUID) (User, error) {
	return s.repo.Get(ctx, clinicID, id)
}

// ByEmail serve ao login; o e-mail é comparado sem diferenciar maiúsculas.
func (s *Service) ByEmail(ctx context.Context, email string) (User, error) {
	return s.repo.GetByEmail(ctx, email)
}

// ByID serve ao refresh, em que o usuário vem do refresh token.
func (s *Service) ByID(ctx context.Context, id uuid.UUID) (User, error) {
	return s.repo.GetByID(ctx, id)
}
