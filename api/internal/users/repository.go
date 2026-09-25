package users

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/jardelkuhnen/odontoluna/api/internal/db"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/auth"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/httpx"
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

// List devolve uma página da equipe da clínica e o total, filtrando nome ou
// e-mail por q.
func (r *Repository) List(ctx context.Context, clinicID uuid.UUID, q string, p httpx.Pagination) ([]User, int64, error) {
	rows, err := r.q.ListUsers(ctx, db.ListUsersParams{
		ClinicID: clinicID, Q: q, PageLimit: p.Limit(), PageOffset: p.Offset(),
	})
	if err != nil {
		return nil, 0, err
	}
	total, err := r.q.CountUsers(ctx, db.CountUsersParams{ClinicID: clinicID, Q: q})
	if err != nil {
		return nil, 0, err
	}
	return toModels(rows), total, nil
}

// Professionals devolve os dentistas ativos da clínica.
func (r *Repository) Professionals(ctx context.Context, clinicID uuid.UUID) ([]User, error) {
	rows, err := r.q.ListProfessionals(ctx, clinicID)
	if err != nil {
		return nil, err
	}
	return toModels(rows), nil
}

func (r *Repository) Create(ctx context.Context, clinicID uuid.UUID, in UserInput, passwordHash string, emailVerifiedAt time.Time) (User, error) {
	return one(r.q.CreateUser(ctx, db.CreateUserParams{
		ClinicID:        clinicID,
		Name:            in.Name,
		Email:           in.Email,
		PasswordHash:    passwordHash,
		Role:            string(in.Role),
		Cro:             in.CRO,
		EmailVerifiedAt: &emailVerifiedAt,
	}))
}

func (r *Repository) Update(ctx context.Context, clinicID, id uuid.UUID, in UserInput) (User, error) {
	return one(r.q.UpdateUser(ctx, db.UpdateUserParams{
		ID: id, ClinicID: clinicID, Name: in.Name, Email: in.Email, Role: string(in.Role), Cro: in.CRO,
	}))
}

func (r *Repository) SetActive(ctx context.Context, clinicID, id uuid.UUID, active bool) (User, error) {
	return one(r.q.SetUserActive(ctx, db.SetUserActiveParams{ID: id, ClinicID: clinicID, Active: active}))
}

// LockActiveAdmins trava os admins ativos da clínica até o fim da transação
// e devolve quantos são.
func (r *Repository) LockActiveAdmins(ctx context.Context, clinicID uuid.UUID) (int, error) {
	ids, err := r.q.LockActiveAdmins(ctx, clinicID)
	return len(ids), err
}

func one(u db.User, err error) (User, error) {
	if errors.Is(err, pgx.ErrNoRows) {
		return User{}, ErrUserNotFound
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.ConstraintName == "users_email_key" {
		return User{}, ErrEmailTaken
	}
	if err != nil {
		return User{}, err
	}
	return toModel(u), nil
}

func toModels(rows []db.User) []User {
	out := make([]User, len(rows))
	for i, u := range rows {
		out[i] = toModel(u)
	}
	return out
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
