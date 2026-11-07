package assistantsettings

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

// Get devolve a escolha gravada da clínica. O padrão da migração é simulação.
func (s *Service) Get(ctx context.Context, clinicID uuid.UUID) (Selection, error) {
	return s.repo.Get(ctx, clinicID)
}

// Update valida no servidor e grava só para a clínica do argumento.
// Não lê nem escreve AI_PROVIDER, AI_MODEL ou AI_API_KEY.
func (s *Service) Update(ctx context.Context, clinicID uuid.UUID, in Selection) (Selection, error) {
	sel, err := Normalize(in.Provider, in.Model)
	if err != nil {
		return Selection{}, err
	}
	return s.repo.Set(ctx, clinicID, sel)
}
