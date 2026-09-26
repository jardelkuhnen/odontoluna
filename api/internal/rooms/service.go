package rooms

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

func (s *Service) List(ctx context.Context, clinicID uuid.UUID) ([]Room, error) {
	return s.repo.List(ctx, clinicID)
}

func (s *Service) Create(ctx context.Context, clinicID uuid.UUID, d Data) (Room, error) {
	d, err := normalize(d)
	if err != nil {
		return Room{}, err
	}
	return s.repo.Create(ctx, clinicID, d)
}

// Update substitui nome, cor e posição (obrigatória aqui).
func (s *Service) Update(ctx context.Context, clinicID, id uuid.UUID, d Data) (Room, error) {
	d, err := normalize(d)
	if err != nil {
		return Room{}, err
	}
	return s.repo.Update(ctx, clinicID, id, d)
}

// Archive tira a sala da lista; o nome fica livre para uma sala nova.
func (s *Service) Archive(ctx context.Context, clinicID, id uuid.UUID) error {
	return s.repo.Archive(ctx, clinicID, id)
}
