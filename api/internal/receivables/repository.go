package receivables

import (
	"context"
	"errors"
	"time"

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

// Scope é o recorte que as queries de leitura da lista aplicam: dentista e
// busca (nulos e vazio não filtram) e o mês corrente.
type Scope struct {
	DentistID   *uuid.UUID
	NamePattern string
	QuoteNumber *int32
	MonthStart  time.Time
	MonthEnd    time.Time
}

// Sources lê as três origens das contas a receber: orçamentos aceitos (com as
// parcelas, ou sem elas) e cobranças de visita.
func (r *Repository) Sources(ctx context.Context, clinicID uuid.UUID, sc Scope) ([]QuoteSource, []ChargeSource, error) {
	insts, err := r.q.ListReceivableInstallments(ctx, db.ListReceivableInstallmentsParams{
		ClinicID: clinicID, DentistID: sc.DentistID, NamePattern: sc.NamePattern, QuoteNumber: sc.QuoteNumber,
		MonthStart: sc.MonthStart, MonthEnd: sc.MonthEnd,
	})
	if err != nil {
		return nil, nil, err
	}
	balances, err := r.q.ListReceivableQuoteBalances(ctx, db.ListReceivableQuoteBalancesParams{
		ClinicID: clinicID, DentistID: sc.DentistID, NamePattern: sc.NamePattern, QuoteNumber: sc.QuoteNumber,
		MonthStart: sc.MonthStart, MonthEnd: sc.MonthEnd,
	})
	if err != nil {
		return nil, nil, err
	}
	charges, err := r.q.ListReceivableVisitCharges(ctx, db.ListReceivableVisitChargesParams{
		ClinicID: clinicID, DentistID: sc.DentistID, NamePattern: sc.NamePattern,
		MonthStart: sc.MonthStart, MonthEnd: sc.MonthEnd,
	})
	if err != nil {
		return nil, nil, err
	}

	var quotes []QuoteSource
	// as parcelas vêm ordenadas por orçamento e número
	for _, row := range insts {
		if n := len(quotes); n == 0 || quotes[n-1].QuoteID != row.QuoteID {
			quotes = append(quotes, QuoteSource{
				QuoteID: row.QuoteID, PatientID: row.PatientID, PatientName: row.PatientName, Number: row.QuoteNumber,
				NetPaidCents: br.Cents(row.NetPaidCents), Last: lastPayment(row.LastMethod, row.LastInstallments),
			})
		}
		q := &quotes[len(quotes)-1]
		in := Installment{
			ID: row.InstallmentID, QuoteID: row.QuoteID, Number: row.InstallmentNumber, DueDate: row.DueDate,
			AmountCents: br.Cents(row.AmountCents),
		}
		if row.Method != nil {
			m := payments.Method(*row.Method)
			in.Method = &m
		}
		q.Installments = append(q.Installments, in)
	}
	for _, row := range balances {
		quotes = append(quotes, QuoteSource{
			QuoteID: row.QuoteID, PatientID: row.PatientID, PatientName: row.PatientName, Number: row.QuoteNumber,
			TotalCents: br.Cents(row.TotalCents), NetPaidCents: br.Cents(row.NetPaidCents), AcceptedOn: row.AcceptedOn,
			Last: lastPayment(row.LastMethod, row.LastInstallments),
		})
	}

	chargeSources := make([]ChargeSource, len(charges))
	for i, row := range charges {
		chargeSources[i] = ChargeSource{
			ID: row.ChargeID, PatientID: row.PatientID, PatientName: row.PatientName, PlanNumber: row.PlanNumber,
			ProcedureName: row.ProcedureName, ChargeDate: row.ChargeDate, AmountCents: br.Cents(row.AmountCents),
			NetPaidCents: br.Cents(row.NetPaidCents), Last: lastPayment(row.LastMethod, row.LastInstallments),
		}
	}
	if err := r.attachLedgers(ctx, clinicID, quotes, chargeSources); err != nil {
		return nil, nil, err
	}
	return quotes, chargeSources, nil
}

// attachLedgers lê o livro dos orçamentos e das cobranças lidos e põe os
// lançamentos de cada um em Ledger, na ordem em que aconteceram.
func (r *Repository) attachLedgers(ctx context.Context, clinicID uuid.UUID, quotes []QuoteSource, charges []ChargeSource) error {
	if len(quotes)+len(charges) == 0 {
		return nil
	}
	quoteIDs := make([]uuid.UUID, len(quotes))
	for i, q := range quotes {
		quoteIDs[i] = q.QuoteID
	}
	chargeIDs := make([]uuid.UUID, len(charges))
	for i, c := range charges {
		chargeIDs[i] = c.ID
	}
	entries, err := r.q.ListReceivableLedger(ctx, db.ListReceivableLedgerParams{ClinicID: clinicID, QuoteIds: quoteIDs, ChargeIds: chargeIDs})
	if err != nil {
		return err
	}
	byQuote := map[uuid.UUID][]Entry{}
	byCharge := map[uuid.UUID][]Entry{}
	for _, e := range entries {
		entry := Entry{PaidAt: e.PaidAt, Cents: br.Cents(e.SignedCents)}
		switch {
		case e.QuoteID != nil:
			byQuote[*e.QuoteID] = append(byQuote[*e.QuoteID], entry)
		case e.VisitChargeID != nil:
			byCharge[*e.VisitChargeID] = append(byCharge[*e.VisitChargeID], entry)
		}
	}
	for i := range quotes {
		quotes[i].Ledger = byQuote[quotes[i].QuoteID]
	}
	for i := range charges {
		charges[i].Ledger = byCharge[charges[i].ID]
	}
	return nil
}

// ReceivedInMonth é o líquido do livro (pagamentos menos estornos) no mês que
// começa em monthStart, pelo dia do pagamento.
func (r *Repository) ReceivedInMonth(ctx context.Context, clinicID uuid.UUID, monthStart, monthEnd time.Time) (br.Cents, error) {
	n, err := r.q.SumReceivedInMonth(ctx, db.SumReceivedInMonthParams{ClinicID: clinicID, MonthStart: monthStart, MonthEnd: monthEnd})
	return br.Cents(n), err
}
