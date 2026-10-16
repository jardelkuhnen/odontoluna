package procedures

import (
	"context"

	"github.com/google/uuid"

	"github.com/jardelkuhnen/odontoluna/api/internal/db"
)

type Service struct {
	repo *Repository
}

func NewService(repo *Repository) *Service {
	return &Service{repo: repo}
}

func (s *Service) ListCategories(ctx context.Context, clinicID uuid.UUID) ([]Category, error) {
	return s.repo.ListCategories(ctx, clinicID)
}

func (s *Service) CreateCategory(ctx context.Context, clinicID uuid.UUID, d CategoryData) (Category, error) {
	d, err := normalizeCategory(d)
	if err != nil {
		return Category{}, err
	}
	return s.repo.CreateCategory(ctx, clinicID, d)
}

// UpdateCategory substitui nome e posição (obrigatória aqui).
func (s *Service) UpdateCategory(ctx context.Context, clinicID, id uuid.UUID, d CategoryData) (Category, error) {
	d, err := normalizeCategory(d)
	if err != nil {
		return Category{}, err
	}
	return s.repo.UpdateCategory(ctx, clinicID, id, d)
}

// ArchiveCategory tira a categoria da lista. Com procedimento ativo nela é
// conflito: o procedimento ficaria sem categoria visível.
func (s *Service) ArchiveCategory(ctx context.Context, clinicID, id uuid.UUID) error {
	n, err := s.repo.CountActiveInCategory(ctx, clinicID, id)
	if err != nil {
		return err
	}
	if n > 0 {
		return ErrCategoryInUse
	}
	return s.repo.ArchiveCategory(ctx, clinicID, id)
}

// List devolve a página de procedimentos ativos, na ordem das categorias, e
// o total.
func (s *Service) List(ctx context.Context, clinicID uuid.UUID, f ListFilter) ([]Procedure, int64, error) {
	return s.repo.List(ctx, clinicID, f)
}

func (s *Service) Create(ctx context.Context, clinicID uuid.UUID, d Data) (Procedure, error) {
	d, err := s.validate(ctx, clinicID, d)
	if err != nil {
		return Procedure{}, err
	}
	return s.repo.Create(ctx, clinicID, d)
}

// Update substitui os campos editáveis.
func (s *Service) Update(ctx context.Context, clinicID, id uuid.UUID, d Data) (Procedure, error) {
	d, err := s.validate(ctx, clinicID, d)
	if err != nil {
		return Procedure{}, err
	}
	return s.repo.Update(ctx, clinicID, id, d)
}

// Archive tira o procedimento do catálogo; o código fica livre.
func (s *Service) Archive(ctx context.Context, clinicID, id uuid.UUID) error {
	return s.repo.Archive(ctx, clinicID, id)
}

// SeedDefaults cria o catálogo padrão (defaults.go) numa clínica sem
// categorias; se ela já tem alguma, mesmo arquivada, não faz nada. q vem do
// chamador, que decide a transação (ex.: a mesma do cadastro da clínica).
func (s *Service) SeedDefaults(ctx context.Context, q *db.Queries, clinicID uuid.UUID) error {
	repo := NewRepository(q)
	has, err := repo.HasCategories(ctx, clinicID)
	if err != nil || has {
		return err
	}
	for i, c := range defaultCatalog {
		pos := int32(i)
		cat, err := repo.CreateCategory(ctx, clinicID, CategoryData{Name: c.name, Position: &pos})
		if err != nil {
			return err
		}
		for _, p := range c.procedures {
			if _, err := repo.Create(ctx, clinicID, p.data(cat.ID)); err != nil {
				return err
			}
		}
	}
	return nil
}

// validate normaliza os campos e confere que a categoria é ativa e desta
// clínica.
func (s *Service) validate(ctx context.Context, clinicID uuid.UUID, d Data) (Data, error) {
	d, err := normalize(d)
	if err != nil {
		return Data{}, err
	}
	ok, err := s.repo.CategoryIsActive(ctx, clinicID, d.CategoryID)
	if err != nil {
		return Data{}, err
	}
	if !ok {
		return Data{}, ErrInvalidCategory
	}
	return d, nil
}
