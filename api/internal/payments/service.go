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
	"github.com/jardelkuhnen/odontoluna/api/internal/visitcharges"
)

type Service struct {
	pool     *pgxpool.Pool
	repo     *Repository
	quotes   *quotes.Service
	patients *patients.Service
	charges  *visitcharges.Service
}

func NewService(pool *pgxpool.Pool, repo *Repository, quotes *quotes.Service, patients *patients.Service, charges *visitcharges.Service) *Service {
	return &Service{pool: pool, repo: repo, quotes: quotes, patients: patients, charges: charges}
}

// Pay registra um pagamento de um orçamento aceito ou de uma cobrança de
// visita ativa. O valor não passa do saldo devedor. O alvo fica travado
// durante a transação: pagamentos simultâneos veem o saldo um do outro.
func (s *Service) Pay(ctx context.Context, clinicID, userID uuid.UUID, in Input) (Payment, error) {
	if err := checkTarget(in.QuoteID, in.VisitChargeID); err != nil {
		return Payment{}, err
	}
	installments, err := checkInstallments(in.Method, in.Installments)
	if err != nil {
		return Payment{}, err
	}
	var out Payment
	err = database.WithTx(ctx, s.pool, func(q *db.Queries) error {
		entry := NewEntry{
			CreatedBy: userID, Kind: KindPayment, Method: in.Method, Installments: installments,
			AmountCents: in.AmountCents, PaidAt: in.PaidAt, QuoteID: in.QuoteID, VisitChargeID: in.VisitChargeID,
		}
		due, err := s.payable(ctx, q, clinicID, &entry)
		if err != nil {
			return err
		}
		if err := checkPayment(in.AmountCents, due); err != nil {
			return err
		}
		out, err = s.save(ctx, q, clinicID, entry)
		return err
	})
	return out, err
}

// payable trava o alvo do pagamento, preenche o paciente na entrada e devolve
// o saldo devedor.
func (s *Service) payable(ctx context.Context, q *db.Queries, clinicID uuid.UUID, e *NewEntry) (br.Cents, error) {
	if e.VisitChargeID != nil {
		c, err := s.charges.Payable(ctx, q, clinicID, *e.VisitChargeID)
		e.PatientID = c.PatientID
		return c.DueCents, err
	}
	repo := NewRepository(q)
	quote, err := repo.LockQuote(ctx, clinicID, *e.QuoteID)
	if err != nil {
		return 0, err
	}
	if quote.Status != quotes.StatusAccepted {
		return 0, ErrQuoteNotAccepted
	}
	paid, refunded, err := repo.Ledger(ctx, clinicID, *e.QuoteID)
	e.PatientID = quote.PatientID
	return newBalance(quote.TotalCents, paid, refunded).DueCents, err
}

// save grava o lançamento e, se é de cobrança, recalcula o status dela.
func (s *Service) save(ctx context.Context, q *db.Queries, clinicID uuid.UUID, e NewEntry) (Payment, error) {
	p, err := NewRepository(q).Insert(ctx, clinicID, e)
	if err != nil || e.VisitChargeID == nil {
		return p, err
	}
	return p, s.charges.Settle(ctx, q, clinicID, *e.VisitChargeID)
}

// Refund estorna parte ou todo um pagamento. A soma dos estornos de um
// pagamento não passa do valor pago; o estorno herda o alvo (orçamento ou
// cobrança) e a forma de pagamento, e leva a data de hoje. Estorno não se
// estorna.
func (s *Service) Refund(ctx context.Context, clinicID, userID, paymentID uuid.UUID, amount br.Cents, reason string, now time.Time) (Payment, error) {
	reason, err := cleanReason(reason)
	if err != nil {
		return Payment{}, err
	}
	// Lido antes de abrir a transação (não segura conexão): registros não mudam,
	// e só o alvo importa para a trava.
	orig, err := s.repo.Get(ctx, clinicID, paymentID)
	if err != nil {
		return Payment{}, err
	}
	if orig.Kind != KindPayment {
		return Payment{}, ErrNotRefundable
	}
	var out Payment
	err = database.WithTx(ctx, s.pool, func(q *db.Queries) error {
		repo := NewRepository(q)
		if orig.VisitChargeID != nil {
			err = s.charges.Lock(ctx, q, clinicID, *orig.VisitChargeID)
		} else {
			_, err = repo.LockQuote(ctx, clinicID, *orig.QuoteID)
		}
		if err != nil {
			return err
		}
		already, err := repo.RefundedOf(ctx, clinicID, orig.ID)
		if err != nil {
			return err
		}
		if err := checkRefund(amount, orig.AmountCents, already); err != nil {
			return err
		}
		out, err = s.save(ctx, q, clinicID, NewEntry{
			PatientID: orig.PatientID, QuoteID: orig.QuoteID, VisitChargeID: orig.VisitChargeID, CreatedBy: userID,
			Kind: KindRefund, Method: orig.Method, AmountCents: amount, PaidAt: today(now),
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
	charges, err := s.charges.ListByPatient(ctx, clinicID, patientID)
	if err != nil {
		return Statement{}, err
	}
	return Statement{Payments: list, Quotes: balances, VisitCharges: charges}, nil
}
