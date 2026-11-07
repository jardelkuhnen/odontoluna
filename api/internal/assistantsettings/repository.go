package assistantsettings

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/jardelkuhnen/odontoluna/api/internal/db"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/httpx"
)

// checkViolation é o código do Postgres para um CHECK recusado.
const checkViolation = "23514"

type Repository struct {
	q *db.Queries
}

func NewRepository(q *db.Queries) *Repository {
	return &Repository{q: q}
}

func (r *Repository) Get(ctx context.Context, clinicID uuid.UUID) (Selection, error) {
	row, err := r.q.GetAssistantSettings(ctx, clinicID)
	if errors.Is(err, pgx.ErrNoRows) {
		return Selection{}, httpx.ErrNotFound
	}
	if err != nil {
		return Selection{}, err
	}
	return Selection{Provider: row.AssistantProvider, Model: row.AssistantModel}, nil
}

func (r *Repository) Set(ctx context.Context, clinicID uuid.UUID, s Selection) (Selection, error) {
	row, err := r.q.SetAssistantSettings(ctx, db.SetAssistantSettingsParams{
		ClinicID: clinicID, AssistantProvider: s.Provider, AssistantModel: s.Model,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return Selection{}, httpx.ErrNotFound
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == checkViolation {
		return Selection{}, httpx.ValidationError(map[string]string{"model": msgModelFormat})
	}
	if err != nil {
		return Selection{}, err
	}
	return Selection{Provider: row.AssistantProvider, Model: row.AssistantModel}, nil
}
