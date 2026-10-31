package payments

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/jardelkuhnen/odontoluna/api/internal/db"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/br"
	"github.com/jardelkuhnen/odontoluna/api/internal/quotes"
)

type Repository struct {
	q *db.Queries
}

func NewRepository(q *db.Queries) *Repository {
	return &Repository{q: q}
}

// LockedQuote é o que o pagamento lê do orçamento travado.
type LockedQuote struct {
	PatientID  uuid.UUID
	Status     quotes.Status
	TotalCents br.Cents
}

// LockQuote trava o orçamento até o fim da transação e o devolve;
// inexistente ou de outra clínica é quotes.ErrQuoteNotFound.
func (r *Repository) LockQuote(ctx context.Context, clinicID, id uuid.UUID) (LockedQuote, error) {
	row, err := r.q.LockPayableQuote(ctx, db.LockPayableQuoteParams{ID: id, ClinicID: clinicID})
	if errors.Is(err, pgx.ErrNoRows) {
		return LockedQuote{}, quotes.ErrQuoteNotFound
	}
	return LockedQuote{PatientID: row.PatientID, Status: quotes.Status(row.Status), TotalCents: br.Cents(row.TotalCents)}, err
}

func (r *Repository) Get(ctx context.Context, clinicID, id uuid.UUID) (Payment, error) {
	row, err := r.q.GetPayment(ctx, db.GetPaymentParams{ID: id, ClinicID: clinicID})
	if errors.Is(err, pgx.ErrNoRows) {
		return Payment{}, ErrPaymentNotFound
	}
	return toModel(row), err
}

// NewEntry é um lançamento a gravar.
type NewEntry struct {
	PatientID, CreatedBy   uuid.UUID
	QuoteID, VisitChargeID *uuid.UUID
	Kind                   Kind
	Method                 Method
	Installments           *int32
	AmountCents            br.Cents
	PaidAt                 time.Time
	RefundOfID             *uuid.UUID
	Reason                 *string
}

func (r *Repository) Insert(ctx context.Context, clinicID uuid.UUID, e NewEntry) (Payment, error) {
	row, err := r.q.InsertPayment(ctx, db.InsertPaymentParams{
		ClinicID: clinicID, PatientID: e.PatientID, QuoteID: e.QuoteID, VisitChargeID: e.VisitChargeID, Kind: string(e.Kind),
		Method: string(e.Method), Installments: e.Installments, AmountCents: int64(e.AmountCents),
		PaidAt: e.PaidAt, RefundOfID: e.RefundOfID, Reason: e.Reason, CreatedBy: e.CreatedBy,
	})
	return toModel(row), err
}

// Ledger devolve o total pago e o total estornado do orçamento.
func (r *Repository) Ledger(ctx context.Context, clinicID, quoteID uuid.UUID) (paid, refunded br.Cents, err error) {
	row, err := r.q.QuoteLedger(ctx, db.QuoteLedgerParams{ClinicID: clinicID, QuoteID: &quoteID})
	return br.Cents(row.PaidCents), br.Cents(row.RefundedCents), err
}

// RefundedOf devolve a soma dos estornos do pagamento.
func (r *Repository) RefundedOf(ctx context.Context, clinicID, paymentID uuid.UUID) (br.Cents, error) {
	n, err := r.q.RefundedOf(ctx, db.RefundedOfParams{ClinicID: clinicID, PaymentID: &paymentID})
	return br.Cents(n), err
}

func (r *Repository) ListByPatient(ctx context.Context, clinicID, patientID uuid.UUID) ([]Payment, error) {
	rows, err := r.q.ListPatientPayments(ctx, db.ListPatientPaymentsParams{ClinicID: clinicID, PatientID: patientID})
	if err != nil {
		return nil, err
	}
	out := make([]Payment, len(rows))
	for i, row := range rows {
		out[i] = toModel(row)
	}
	return out, nil
}

// QuoteBalances devolve o saldo de cada orçamento aceito do paciente.
func (r *Repository) QuoteBalances(ctx context.Context, clinicID, patientID uuid.UUID) ([]Balance, error) {
	rows, err := r.q.PatientQuoteBalances(ctx, db.PatientQuoteBalancesParams{ClinicID: clinicID, PatientID: patientID})
	if err != nil {
		return nil, err
	}
	out := make([]Balance, len(rows))
	for i, row := range rows {
		b := newBalance(br.Cents(row.TotalCents), br.Cents(row.PaidCents), br.Cents(row.RefundedCents))
		b.QuoteID, b.Number = row.QuoteID, row.Number
		out[i] = b
	}
	return out, nil
}

func toModel(p db.Payment) Payment {
	return Payment{
		ID: p.ID, ClinicID: p.ClinicID, PatientID: p.PatientID, QuoteID: p.QuoteID, VisitChargeID: p.VisitChargeID,
		Kind: Kind(p.Kind), Method: Method(p.Method), Installments: p.Installments,
		AmountCents: br.Cents(p.AmountCents), PaidAt: p.PaidAt, RefundOfID: p.RefundOfID,
		Reason: p.Reason, CreatedBy: p.CreatedBy, CreatedAt: p.CreatedAt,
	}
}
