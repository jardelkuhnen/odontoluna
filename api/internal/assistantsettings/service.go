package assistantsettings

import (
	"context"

	"github.com/google/uuid"
)

type Service struct {
	repo  *Repository
	creds Credentials
}

// NewService recebe as chaves do ambiente do servidor. Elas decidem o
// State, nunca a escolha: quem escolhe é a clínica.
func NewService(repo *Repository, creds Credentials) *Service {
	return &Service{repo: repo, creds: creds}
}

// State diz o que o servidor faz com a escolha. É a mesma regra de Resolve.
func (s *Service) State(sel Selection) State {
	return stateOf(sel.Provider, s.creds)
}

// Resolve devolve a escolha gravada da clínica com o estado e a chave do
// provedor. O orquestrador chama com o clinic_id do destino validado; o
// valor nunca vem do frontend nem do modelo.
func (s *Service) Resolve(ctx context.Context, clinicID uuid.UUID) (Resolved, error) {
	sel, err := s.repo.Get(ctx, clinicID)
	if err != nil {
		return Resolved{}, err
	}
	return Resolved{Selection: sel, State: s.State(sel), apiKey: s.creds.key(sel.Provider)}, nil
}

// Get devolve a escolha gravada da clínica. O padrão da migração é simulação.
func (s *Service) Get(ctx context.Context, clinicID uuid.UUID) (Selection, error) {
	return s.repo.Get(ctx, clinicID)
}

// Update valida no servidor e grava só para a clínica do argumento.
// Não lê nem escreve variáveis de ambiente.
func (s *Service) Update(ctx context.Context, clinicID uuid.UUID, in Selection) (Selection, error) {
	sel, err := Normalize(in.Provider, in.Model)
	if err != nil {
		return Selection{}, err
	}
	return s.repo.Set(ctx, clinicID, sel)
}
