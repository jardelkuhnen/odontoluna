package authhttp

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/jardelkuhnen/odontoluna/api/internal/db"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/auth"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/database"
	"github.com/jardelkuhnen/odontoluna/api/internal/users"
)

type Service struct {
	pool  *pgxpool.Pool
	repo  *Repository
	users *users.Service
	jwt   *auth.JWT
	now   func() time.Time
}

func NewService(pool *pgxpool.Pool, repo *Repository, usersSvc *users.Service, jwt *auth.JWT) *Service {
	return &Service{pool: pool, repo: repo, users: usersSvc, jwt: jwt, now: time.Now}
}

// Login confere e-mail e senha e abre uma sessão. E-mail inexistente e
// senha errada dão o mesmo erro, no mesmo tempo.
func (s *Service) Login(ctx context.Context, email, password string) (Session, error) {
	u, err := s.users.ByEmail(ctx, email)
	if errors.Is(err, users.ErrUserNotFound) {
		auth.CheckPassword("", password) // mesmo custo de bcrypt sem usuário
		return Session{}, ErrInvalidCredentials
	}
	if err != nil {
		return Session{}, err
	}
	if !auth.CheckPassword(u.PasswordHash, password) {
		return Session{}, ErrInvalidCredentials
	}
	if err := canSignIn(u); err != nil {
		return Session{}, err
	}
	return s.newSession(ctx, s.repo, u)
}

// Refresh troca o refresh token por uma sessão nova; o antigo deixa de
// valer. Reusar um token já trocado encerra todas as sessões do usuário.
func (s *Service) Refresh(ctx context.Context, token string) (Session, error) {
	var (
		session Session
		reused  bool
	)
	err := database.WithTx(ctx, s.pool, func(q *db.Queries) error {
		repo := s.repo.with(q)
		rt, err := repo.GetRefreshTokenForUpdate(ctx, auth.HashRefreshToken(token))
		if err != nil {
			return err
		}
		if err := checkRefresh(rt, s.now()); errors.Is(err, errRefreshReused) {
			reused = true
			return repo.RevokeUserRefreshTokens(ctx, rt.UserID) // grava a revogação
		} else if err != nil {
			return err
		}

		u, err := s.users.ByID(ctx, rt.UserID)
		if err != nil {
			return err
		}
		if err := canSignIn(u); err != nil {
			return err
		}
		if err := repo.RevokeRefreshToken(ctx, rt.ID); err != nil {
			return err
		}
		session, err = s.newSession(ctx, repo, u)
		return err
	})
	if reused {
		return Session{}, ErrInvalidRefreshToken
	}
	return session, err
}

// Logout revoga o refresh token. Token desconhecido ou já revogado não é
// erro: o resultado para o cliente é o mesmo.
func (s *Service) Logout(ctx context.Context, token string) error {
	return database.WithTx(ctx, s.pool, func(q *db.Queries) error {
		repo := s.repo.with(q)
		rt, err := repo.GetRefreshTokenForUpdate(ctx, auth.HashRefreshToken(token))
		if errors.Is(err, ErrInvalidRefreshToken) {
			return nil
		}
		if err != nil {
			return err
		}
		return repo.RevokeRefreshToken(ctx, rt.ID)
	})
}

// Me devolve o usuário do token e a sua clínica.
func (s *Service) Me(ctx context.Context, clinicID, userID uuid.UUID) (Me, error) {
	u, err := s.users.Get(ctx, clinicID, userID)
	if err != nil {
		return Me{}, err
	}
	c, err := s.repo.GetClinic(ctx, clinicID)
	if err != nil {
		return Me{}, err
	}
	return Me{User: u, Clinic: c}, nil
}

func (s *Service) newSession(ctx context.Context, repo *Repository, u users.User) (Session, error) {
	now := s.now()
	access, err := s.jwt.Issue(auth.Claims{UserID: u.ID, ClinicID: u.ClinicID, Role: u.Role}, now)
	if err != nil {
		return Session{}, err
	}
	refresh, hash := auth.NewRefreshToken()
	if err := repo.CreateRefreshToken(ctx, u.ID, hash, now.Add(auth.RefreshTTL)); err != nil {
		return Session{}, err
	}
	return Session{AccessToken: access, RefreshToken: refresh, ExpiresIn: auth.AccessTTL, User: u}, nil
}
