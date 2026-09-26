package authhttp

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/jardelkuhnen/odontoluna/api/internal/db"
)

type Repository struct {
	q *db.Queries
}

func NewRepository(q *db.Queries) *Repository {
	return &Repository{q: q}
}

// with devolve o repository ligado às queries de uma transação.
func (r *Repository) with(q *db.Queries) *Repository {
	return &Repository{q: q}
}

func (r *Repository) CreateRefreshToken(ctx context.Context, userID uuid.UUID, hash string, expiresAt time.Time) error {
	_, err := r.q.CreateRefreshToken(ctx, db.CreateRefreshTokenParams{
		UserID: userID, TokenHash: hash, ExpiresAt: expiresAt,
	})
	return err
}

// GetRefreshTokenForUpdate trava a linha até o fim da transação, para dois
// refresh simultâneos com o mesmo token não gerarem duas sessões.
func (r *Repository) GetRefreshTokenForUpdate(ctx context.Context, hash string) (refreshToken, error) {
	rt, err := r.q.GetRefreshTokenForUpdate(ctx, hash)
	if errors.Is(err, pgx.ErrNoRows) {
		return refreshToken{}, ErrInvalidRefreshToken
	}
	if err != nil {
		return refreshToken{}, err
	}
	return refreshToken{ID: rt.ID, UserID: rt.UserID, ExpiresAt: rt.ExpiresAt, RevokedAt: rt.RevokedAt}, nil
}

func (r *Repository) RevokeRefreshToken(ctx context.Context, id uuid.UUID) error {
	return r.q.RevokeRefreshToken(ctx, id)
}

func (r *Repository) RevokeUserRefreshTokens(ctx context.Context, userID uuid.UUID) error {
	return r.q.RevokeUserRefreshTokens(ctx, userID)
}

// GetClinic lê a clínica do token para o /me.
// TODO(T-12): trocar por clinics.Service quando o domínio existir.
func (r *Repository) GetClinic(ctx context.Context, clinicID uuid.UUID) (Clinic, error) {
	c, err := r.q.GetClinic(ctx, clinicID)
	if err != nil {
		return Clinic{}, err
	}
	return Clinic{ID: c.ID, TradeName: c.TradeName}, nil
}
