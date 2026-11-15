package receivables

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/jardelkuhnen/odontoluna/api/internal/db"
	"github.com/jardelkuhnen/odontoluna/api/internal/payments"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/br"
	"github.com/jardelkuhnen/odontoluna/api/internal/quotes"
)

type Repository struct {
	q *db.Queries
}

func NewRepository(q *db.Queries) *Repository {
	return &Repository{q: q}
}

// LockedQuote é o que a troca de parcelas lê do orçamento travado.
type LockedQuote struct {
	Status     quotes.Status
	TotalCents br.Cents
}

// LockQuote trava o orçamento até o fim da transação (a mesma trava do
// pagamento); inexistente ou de outra clínica é quotes.ErrQuoteNotFound.
func (r *Repository) LockQuote(ctx context.Context, clinicID, id uuid.UUID) (LockedQuote, error) {
	row, err := r.q.LockPayableQuote(ctx, db.LockPayableQuoteParams{ID: id, ClinicID: clinicID})
	if errors.Is(err, pgx.ErrNoRows) {
		return LockedQuote{}, quotes.ErrQuoteNotFound
	}
	return LockedQuote{Status: quotes.Status(row.Status), TotalCents: br.Cents(row.TotalCents)}, err
}

// List devolve as parcelas do orçamento em ordem de número.
func (r *Repository) List(ctx context.Context, clinicID, quoteID uuid.UUID) ([]Installment, error) {
	rows, err := r.q.ListQuoteInstallments(ctx, db.ListQuoteInstallmentsParams{ClinicID: clinicID, QuoteID: quoteID})
	if err != nil {
		return nil, err
	}
	out := make([]Installment, len(rows))
	for i, row := range rows {
		out[i] = toModel(row)
	}
	return out, nil
}

// Replace troca todas as parcelas do orçamento pelas informadas.
func (r *Repository) Replace(ctx context.Context, clinicID, quoteID uuid.UUID, in []InstallmentInput) error {
	if err := r.q.DeleteQuoteInstallments(ctx, db.DeleteQuoteInstallmentsParams{ClinicID: clinicID, QuoteID: quoteID}); err != nil {
		return err
	}
	for _, p := range in {
		var method *string
		if p.Method != nil {
			m := string(*p.Method)
			method = &m
		}
		err := r.q.InsertQuoteInstallment(ctx, db.InsertQuoteInstallmentParams{
			ClinicID: clinicID, QuoteID: quoteID, Number: p.Number, DueDate: p.DueDate,
			AmountCents: int64(p.AmountCents), Method: method,
		})
		if err != nil {
			return err
		}
	}
	return nil
}

func toModel(row db.QuoteInstallment) Installment {
	in := Installment{
		ID: row.ID, QuoteID: row.QuoteID, Number: row.Number, DueDate: row.DueDate, AmountCents: br.Cents(row.AmountCents),
	}
	if row.Method != nil {
		m := payments.Method(*row.Method)
		in.Method = &m
	}
	return in
}
