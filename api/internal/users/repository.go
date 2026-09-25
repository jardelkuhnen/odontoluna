package users

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/jardelkuhnen/odontoluna/api/internal/db"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/auth"
)

type Repository struct {
	q *db.Queries
}

func NewRepository(q *db.Queries) *Repository {
	return &Repository{q: q}
}

// Get busca o usuário dentro da clínica; de outra clínica é "não encontrado".
func (r *Repository) Get(ctx context.Context, clinicID, id uuid.UUID) (User, error) {
	return one(r.q.GetUser(ctx, db.GetUserParams{ID: id, ClinicID: clinicID}))
}

// GetByEmail e GetByID não filtram por clínica: servem ao login e ao
// refresh, que acontecem antes de haver access token.
func (r *Repository) GetByEmail(ctx context.Context, email string) (User, error) {
	return one(r.q.GetUserByEmail(ctx, email))
}

func (r *Repository) GetByID(ctx context.Context, id uuid.UUID) (User, error) {
	return one(r.q.GetUserByID(ctx, id))
}

func one(u db.User, err error) (User, error) {
	if errors.Is(err, pgx.ErrNoRows) {
		return User{}, ErrUserNotFound
	}
	if err != nil {
		return User{}, err
	}
	return toModel(u), nil
}

func toModel(u db.User) User {
	return User{
		ID:              u.ID,
		ClinicID:        u.ClinicID,
		Name:            u.Name,
		Email:           u.Email,
		PasswordHash:    u.PasswordHash,
		Role:            auth.Role(u.Role),
		CRO:             u.Cro,
		EmailVerifiedAt: u.EmailVerifiedAt,
		Active:          u.Active,
	}
}
