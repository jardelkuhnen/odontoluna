package clinichours

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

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

// List devolve as faixas por dia da semana e abertura.
func (r *Repository) List(ctx context.Context, clinicID uuid.UUID) ([]Range, error) {
	rows, err := r.q.ListClinicHours(ctx, clinicID)
	if err != nil {
		return nil, err
	}
	out := make([]Range, len(rows))
	for i, row := range rows {
		out[i] = Range{
			Weekday:  time.Weekday(row.Weekday),
			OpensAt:  fromTime(row.OpensAt),
			ClosesAt: fromTime(row.ClosesAt),
		}
	}
	return out, nil
}

// Replace troca todas as faixas da clínica. Chamar dentro de transação,
// depois de Lock.
func (r *Repository) Replace(ctx context.Context, clinicID uuid.UUID, rs []Range) error {
	if err := r.q.DeleteClinicHours(ctx, clinicID); err != nil {
		return err
	}
	p := db.InsertClinicHoursParams{
		ClinicID: clinicID,
		Weekdays: make([]int16, len(rs)),
		OpensAt:  make([]pgtype.Time, len(rs)),
		ClosesAt: make([]pgtype.Time, len(rs)),
	}
	for i, rg := range rs {
		p.Weekdays[i] = int16(rg.Weekday)
		p.OpensAt[i] = toTime(rg.OpensAt)
		p.ClosesAt[i] = toTime(rg.ClosesAt)
	}
	return r.q.InsertClinicHours(ctx, p)
}

// Lock trava a clínica até o fim da transação, para que duas trocas da
// semana ao mesmo tempo não se misturem.
func (r *Repository) Lock(ctx context.Context, clinicID uuid.UUID) error {
	return r.q.LockClinicForHours(ctx, clinicID)
}

func toTime(d time.Duration) pgtype.Time {
	return pgtype.Time{Microseconds: d.Microseconds(), Valid: true}
}

func fromTime(t pgtype.Time) time.Duration {
	return time.Duration(t.Microseconds) * time.Microsecond
}
