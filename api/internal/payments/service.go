package payments

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/jardelkuhnen/odontoluna/api/internal/db"
	"github.com/jardelkuhnen/odontoluna/api/internal/patients"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/br"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/database"
	"github.com/jardelkuhnen/odontoluna/api/internal/quotes"
)

type Service struct {
	pool     *pgxpool.Pool
	repo     *Repository
	quotes   *quotes.Service
	patients *patients.Service
}

func NewService(pool *pgxpool.Pool, repo *Repository, quotes *quotes.Service, patients *patients.Service) *Service {
	return &Service{pool: pool, repo: repo, quotes: quotes, patients: patients}
}

// Pay registra um pagamento do orçamento. Só orçamento aceito recebe, e o
// valor não passa do saldo devedor. O orçamento fica travado durante a
// transação: pagamentos simultâneos veem o saldo um do outro.
func (s *Service) Pay(ctx context.Context, clinicID, userID uuid.UUID, in Input) (Payment, error) {
	installments, err := checkInstallments(in.Method, in.Installments)
	if err != nil {
		return Payment{}, err
	}
	var out Payment
	err = database.WithTx(ctx, s.pool, func(q *db.Queries) error {
		repo := NewRepository(q)
		if err := repo.LockQuote(ctx, clinicID, in.QuoteID); err != nil {
			return err
		}
		quote, err := s.quotes.Get(ctx, clinicID, in.QuoteID)
		if err != nil {
			return err
		}
		if quote.Status != quotes.StatusAccepted {
			return ErrQuoteNotAccepted
		}
		paid, refunded, err := repo.Ledger(ctx, clinicID, in.QuoteID)
		if err != nil {
			return err
		}
		if err := checkPayment(in.AmountCents, newBalance(quote.TotalCents, paid, refunded).DueCents); err != nil {
			return err
		}
		out, err = repo.Insert(ctx, clinicID, NewEntry{
			PatientID: quote.PatientID, QuoteID: in.QuoteID, CreatedBy: userID, Kind: KindPayment,
			Method: in.Method, Installments: installments, AmountCents: in.AmountCents, PaidAt: in.PaidAt,
		})
		return err
	})
	return out, err
}

// Refund estorna parte ou todo um pagamento. A soma dos estornos de um
// pagamento não passa do valor pago; o estorno herda a forma de pagamento e
// leva a data de hoje. Estorno não se estorna.
func (s *Service) Refund(ctx context.Context, clinicID, userID, paymentID uuid.UUID, amount br.Cents, reason string, now time.Time) (Payment, error) {
	reason, err := cleanReason(reason)
	if err != nil {
		return Payment{}, err
	}
	orig, err := s.repo.Get(ctx, clinicID, paymentID) // registros não mudam: ler fora da transação é seguro
	if err != nil {
		return Payment{}, err
	}
	if orig.Kind != KindPayment {
		return Payment{}, ErrNotRefundable
	}
	var out Payment
	err = database.WithTx(ctx, s.pool, func(q *db.Queries) error {
		repo := NewRepository(q)
		if err := repo.LockQuote(ctx, clinicID, orig.QuoteID); err != nil {
			return err
		}
		already, err := repo.RefundedOf(ctx, clinicID, orig.ID)
		if err != nil {
			return err
		}
		if err := checkRefund(amount, orig.AmountCents, already); err != nil {
			return err
		}
		out, err = repo.Insert(ctx, clinicID, NewEntry{
			PatientID: orig.PatientID, QuoteID: orig.QuoteID, CreatedBy: userID, Kind: KindRefund,
			Method: orig.Method, AmountCents: amount, PaidAt: today(now),
			RefundOfID: &orig.ID, Reason: &reason,
		})
		return err
	})
	return out, err
}

// Balance devolve a posição financeira do orçamento.
func (s *Service) Balance(ctx context.Context, clinicID, quoteID uuid.UUID) (Balance, error) {
	quote, err := s.quotes.Get(ctx, clinicID, quoteID)
	if err != nil {
		return Balance{}, err
	}
	paid, refunded, err := s.repo.Ledger(ctx, clinicID, quoteID)
	if err != nil {
		return Balance{}, err
	}
	b := newBalance(quote.TotalCents, paid, refunded)
	b.QuoteID, b.Number = quoteID, quote.Number
	return b, nil
}

// Statement devolve o extrato do paciente: lançamentos do mais recente ao
// mais antigo e o saldo de cada orçamento aceito.
func (s *Service) Statement(ctx context.Context, clinicID, patientID uuid.UUID) (Statement, error) {
	ok, err := s.patients.Exists(ctx, clinicID, patientID)
	if err != nil {
		return Statement{}, err
	}
	if !ok {
		return Statement{}, patients.ErrPatientNotFound
	}
	list, err := s.repo.ListByPatient(ctx, clinicID, patientID)
	if err != nil {
		return Statement{}, err
	}
	balances, err := s.repo.QuoteBalances(ctx, clinicID, patientID)
	if err != nil {
		return Statement{}, err
	}
	return Statement{Payments: list, Quotes: balances}, nil
}
