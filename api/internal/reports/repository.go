package reports

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/jardelkuhnen/odontoluna/api/internal/db"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/br"
)

type Repository struct {
	q *db.Queries
}

func NewRepository(q *db.Queries) *Repository {
	return &Repository{q: q}
}

// ReceivedRows devolve o recebido e o estornado por dia e forma de pagamento,
// no intervalo de datas inclusivo.
func (r *Repository) ReceivedRows(ctx context.Context, clinicID uuid.UUID, from, to time.Time) ([]Row, error) {
	rows, err := r.q.ReceivedByDayMethod(ctx, db.ReceivedByDayMethodParams{ClinicID: clinicID, FromDate: from, ToDate: to})
	if err != nil {
		return nil, err
	}
	out := make([]Row, len(rows))
	for i, row := range rows {
		out[i] = Row{
			Date: row.PaidAt, Method: row.Method,
			ReceivedCents: br.Cents(row.ReceivedCents), RefundedCents: br.Cents(row.RefundedCents),
		}
	}
	return out, nil
}
