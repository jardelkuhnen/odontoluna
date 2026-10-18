package clinics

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

func (s *Service) Get(ctx context.Context, clinicID uuid.UUID) (Clinic, error) {
	return s.repo.Get(ctx, clinicID)
}

// Update substitui os dados cadastrais da clínica.
func (s *Service) Update(ctx context.Context, clinicID uuid.UUID, d Data) (Clinic, error) {
	d, err := normalize(d)
	if err != nil {
		return Clinic{}, err
	}
	return s.repo.Update(ctx, clinicID, d)
}
