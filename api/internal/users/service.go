package users

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/crypto/bcrypt"

	"github.com/jardelkuhnen/odontoluna/api/internal/db"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/auth"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/database"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/httpx"
)

type Service struct {
	pool *pgxpool.Pool
	repo *Repository
	now  func() time.Time
}

func NewService(pool *pgxpool.Pool, repo *Repository) *Service {
	return &Service{pool: pool, repo: repo, now: time.Now}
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

// List devolve uma página da equipe, ativos primeiro.
func (s *Service) List(ctx context.Context, clinicID uuid.UUID, q string, p httpx.Pagination) ([]User, int64, error) {
	return s.repo.List(ctx, clinicID, q, p)
}

// Professionals devolve os dentistas ativos, para a agenda.
func (s *Service) Professionals(ctx context.Context, clinicID uuid.UUID) ([]User, error) {
	return s.repo.Professionals(ctx, clinicID)
}

// Create cadastra um membro da equipe com a senha definida pelo admin. O
// e-mail já nasce verificado: quem o informou foi o admin da clínica.
func (s *Service) Create(ctx context.Context, clinicID uuid.UUID, in UserInput, password string) (User, error) {
	in, err := in.normalize()
	if err != nil {
		return User{}, err
	}
	hash, err := auth.HashPassword(password)
	if errors.Is(err, bcrypt.ErrPasswordTooLong) { // acentos contam mais de 1 byte
		return User{}, httpx.ValidationError(map[string]string{"password": "Senha longa demais"})
	}
	if err != nil {
		return User{}, err
	}
	return s.repo.Create(ctx, clinicID, in, hash, s.now())
}

// Update altera os dados do membro. Um admin não deixa de ser admin se for
// quem está pedindo ou o último admin ativo.
func (s *Service) Update(ctx context.Context, clinicID, actorID, id uuid.UUID, in UserInput) (User, error) {
	in, err := in.normalize()
	if err != nil {
		return User{}, err
	}
	var u User
	err = database.WithTx(ctx, s.pool, func(q *db.Queries) error {
		repo := s.repo.with(q)
		admins, err := repo.LockActiveAdmins(ctx, clinicID)
		if err != nil {
			return err
		}
		target, err := repo.Get(ctx, clinicID, id)
		if err != nil {
			return err
		}
		if err := checkRoleChange(actorID, target, in.Role, admins); err != nil {
			return err
		}
		u, err = repo.Update(ctx, clinicID, id, in)
		return err
	})
	return u, err
}

// Deactivate impede o login do membro. O admin não desativa a si mesmo nem
// o último admin ativo.
func (s *Service) Deactivate(ctx context.Context, clinicID, actorID, id uuid.UUID) (User, error) {
	var u User
	err := database.WithTx(ctx, s.pool, func(q *db.Queries) error {
		repo := s.repo.with(q)
		admins, err := repo.LockActiveAdmins(ctx, clinicID)
		if err != nil {
			return err
		}
		target, err := repo.Get(ctx, clinicID, id)
		if err != nil {
			return err
		}
		if err := checkDeactivate(actorID, target, admins); err != nil {
			return err
		}
		u, err = repo.SetActive(ctx, clinicID, id, false)
		return err
	})
	return u, err
}

// Activate devolve o acesso ao membro.
func (s *Service) Activate(ctx context.Context, clinicID, id uuid.UUID) (User, error) {
	return s.repo.SetActive(ctx, clinicID, id, true)
}
