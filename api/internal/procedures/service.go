package procedures

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/jardelkuhnen/odontoluna/api/internal/db"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/database"
)

type Service struct {
	pool *pgxpool.Pool
	repo *Repository
}

func NewService(pool *pgxpool.Pool, repo *Repository) *Service {
	return &Service{pool: pool, repo: repo}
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
// conflito: o procedimento ficaria sem categoria visível. A categoria fica
// travada entre a contagem e o arquivamento, para que nenhum procedimento
// entre nela no meio (ver Create e Update).
func (s *Service) ArchiveCategory(ctx context.Context, clinicID, id uuid.UUID) error {
	return database.WithTx(ctx, s.pool, func(q *db.Queries) error {
		repo := NewRepository(q)
		active, err := repo.LockCategory(ctx, clinicID, id)
		if err != nil {
			return err
		}
		if !active {
			return ErrCategoryNotFound
		}
		n, err := repo.CountActiveInCategory(ctx, clinicID, id)
		if err != nil {
			return err
		}
		if n > 0 {
			return ErrCategoryInUse
		}
		return repo.ArchiveCategory(ctx, clinicID, id)
	})
}

// List devolve a página de procedimentos ativos, na ordem das categorias, e
// o total.
func (s *Service) List(ctx context.Context, clinicID uuid.UUID, f ListFilter) ([]Procedure, int64, error) {
	return s.repo.List(ctx, clinicID, f)
}

func (s *Service) Create(ctx context.Context, clinicID uuid.UUID, d Data) (Procedure, error) {
	d, err := normalize(d)
	if err != nil {
		return Procedure{}, err
	}
	var p Procedure
	err = s.inCategory(ctx, clinicID, d.CategoryID, func(repo *Repository) (err error) {
		p, err = repo.Create(ctx, clinicID, d)
		return err
	})
	return p, err
}

// Update substitui os campos editáveis.
func (s *Service) Update(ctx context.Context, clinicID, id uuid.UUID, d Data) (Procedure, error) {
	d, err := normalize(d)
	if err != nil {
		return Procedure{}, err
	}
	var p Procedure
	err = s.inCategory(ctx, clinicID, d.CategoryID, func(repo *Repository) (err error) {
		p, err = repo.Update(ctx, clinicID, id, d)
		return err
	})
	return p, err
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

// inCategory roda fn numa transação com a categoria travada, depois de
// conferir que ela é ativa e desta clínica. Assim um procedimento não entra
// numa categoria que está sendo arquivada.
func (s *Service) inCategory(ctx context.Context, clinicID, categoryID uuid.UUID, fn func(*Repository) error) error {
	return database.WithTx(ctx, s.pool, func(q *db.Queries) error {
		repo := NewRepository(q)
		active, err := repo.LockCategory(ctx, clinicID, categoryID)
		if err != nil {
			return err
		}
		if !active {
			return ErrInvalidCategory
		}
		return fn(repo)
	})
}

// Get devolve um procedimento ativo; arquivado, inexistente ou de outra
// clínica é ErrProcedureNotFound.
func (s *Service) Get(ctx context.Context, clinicID, id uuid.UUID) (Procedure, error) {
	return s.repo.Get(ctx, clinicID, id)
}
