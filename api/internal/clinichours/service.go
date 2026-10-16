package clinichours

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

func (s *Service) List(ctx context.Context, clinicID uuid.UUID) ([]Range, error) {
	return s.repo.List(ctx, clinicID)
}

// Replace substitui a semana inteira e devolve como ficou.
func (s *Service) Replace(ctx context.Context, clinicID uuid.UUID, rs []Range) ([]Range, error) {
	if err := validateWeek(rs); err != nil {
		return nil, err
	}
	var out []Range
	err := database.WithTx(ctx, s.pool, func(q *db.Queries) error {
		repo := s.repo.with(q)
		if err := repo.Lock(ctx, clinicID); err != nil {
			return err
		}
		if err := repo.Replace(ctx, clinicID, rs); err != nil {
			return err
		}
		var err error
		out, err = repo.List(ctx, clinicID)
		return err
	})
	return out, err
}
