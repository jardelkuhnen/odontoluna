package signup

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/jardelkuhnen/odontoluna/api/internal/db"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/auth"
	"github.com/jardelkuhnen/odontoluna/api/internal/users"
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

// CreateClinic cria a clínica do cadastro.
// TODO(T-12): trocar por clinics.Service quando o domínio existir.
func (r *Repository) CreateClinic(ctx context.Context, in ClinicInput) (Clinic, error) {
	c, err := r.q.CreateClinic(ctx, db.CreateClinicParams{
		TradeName: in.TradeName, DocumentType: in.DocumentType, Document: in.Document,
	})
	if err != nil {
		return Clinic{}, err
	}
	return Clinic{ID: c.ID, TradeName: c.TradeName}, nil
}

// CreateAdmin cria o primeiro admin da clínica, com o e-mail ainda por
// confirmar. Fica aqui, e não em users.Service, porque precisa da
// transação do cadastro.
func (r *Repository) CreateAdmin(ctx context.Context, clinicID uuid.UUID, in AdminInput, passwordHash string) (Account, error) {
	u, err := r.q.CreateUser(ctx, db.CreateUserParams{
		ClinicID:     clinicID,
		Name:         in.Name,
		Email:        in.Email,
		PasswordHash: passwordHash,
		Role:         string(auth.Admin),
	})
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.ConstraintName == "users_email_key" {
		return Account{}, users.ErrEmailTaken
	}
	if err != nil {
		return Account{}, err
	}
	return Account{ID: u.ID, Name: u.Name, Email: u.Email}, nil
}

func (r *Repository) CreateToken(ctx context.Context, userID uuid.UUID, p Purpose, hash string, expiresAt time.Time) error {
	return r.q.CreateUserToken(ctx, db.CreateUserTokenParams{
		UserID: userID, Purpose: string(p), TokenHash: hash, ExpiresAt: expiresAt,
	})
}

// GetTokenForUpdate trava o token até o fim da transação, para dois usos
// simultâneos do mesmo link não passarem os dois.
func (r *Repository) GetTokenForUpdate(ctx context.Context, p Purpose, hash string) (userToken, error) {
	t, err := r.q.GetUserTokenForUpdate(ctx, db.GetUserTokenForUpdateParams{TokenHash: hash, Purpose: string(p)})
	if errors.Is(err, pgx.ErrNoRows) {
		return userToken{}, ErrInvalidToken
	}
	if err != nil {
		return userToken{}, err
	}
	return userToken{UserID: t.UserID, ExpiresAt: t.ExpiresAt, UsedAt: t.UsedAt}, nil
}

// UseTokens marca como usados os tokens pendentes do usuário com o propósito.
func (r *Repository) UseTokens(ctx context.Context, userID uuid.UUID, p Purpose) error {
	return r.q.UseUserTokens(ctx, db.UseUserTokensParams{UserID: userID, Purpose: string(p)})
}

func (r *Repository) MarkEmailVerified(ctx context.Context, userID uuid.UUID) error {
	return r.q.MarkUserEmailVerified(ctx, userID)
}

func (r *Repository) SetPassword(ctx context.Context, userID uuid.UUID, passwordHash string) error {
	return r.q.SetUserPassword(ctx, db.SetUserPasswordParams{ID: userID, PasswordHash: passwordHash})
}

// RevokeSessions encerra todas as sessões (refresh tokens) do usuário.
func (r *Repository) RevokeSessions(ctx context.Context, userID uuid.UUID) error {
	return r.q.RevokeUserRefreshTokens(ctx, userID)
}
