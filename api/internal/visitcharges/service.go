package visitcharges

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/jardelkuhnen/odontoluna/api/internal/db"
	"github.com/jardelkuhnen/odontoluna/api/internal/patients"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/br"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/database"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/httpx"
)

type Service struct {
	pool     *pgxpool.Pool
	repo     *Repository
	patients *patients.Service
}

func NewService(pool *pgxpool.Pool, repo *Repository, patients *patients.Service) *Service {
	return &Service{pool: pool, repo: repo, patients: patients}
}

// List devolve as cobranças com o saldo de cada uma, da mais recente à mais
// antiga.
func (s *Service) List(ctx context.Context, clinicID uuid.UUID, f ListFilter) ([]Charge, error) {
	if f.Status != nil && !f.Status.valid() {
		return nil, httpx.ValidationError(map[string]string{"status": "Status inválido"})
	}
	return s.repo.List(ctx, clinicID, f)
}

// Get devolve a cobrança com o saldo; inexistente ou de outra clínica é
// ErrChargeNotFound.
func (s *Service) Get(ctx context.Context, clinicID, id uuid.UUID) (Charge, error) {
	return s.repo.Get(ctx, clinicID, id)
}

// ListByPatient devolve as cobranças do paciente (extrato).
func (s *Service) ListByPatient(ctx context.Context, clinicID, patientID uuid.UUID) ([]Charge, error) {
	return s.repo.List(ctx, clinicID, ListFilter{PatientID: &patientID})
}

// Create grava, na transação de q, a cobrança de uma sessão. Valor zero não
// gera cobrança; sessão que já tem cobrança ativa não gera outra.
func (s *Service) Create(ctx context.Context, q *db.Queries, clinicID uuid.UUID, c NewCharge) error {
	if c.AmountCents <= 0 {
		return nil
	}
	repo := NewRepository(q)
	exists, err := repo.ActiveExists(ctx, clinicID, c.SessionID)
	if err != nil || exists {
		return err
	}
	return repo.Insert(ctx, clinicID, c)
}

// CancelBySession cancela, na transação de q, a cobrança ativa da sessão
// desfeita. Se ela já tem valor recebido, é ErrChargePaid (409): o
// pagamento precisa ser estornado antes. Sessão sem cobrança não faz nada.
func (s *Service) CancelBySession(ctx context.Context, q *db.Queries, clinicID, sessionID uuid.UUID, reason string) error {
	repo := NewRepository(q)
	l, ok, err := repo.LockBySession(ctx, clinicID, sessionID)
	if err != nil || !ok {
		return err
	}
	if netPaid(l.PaidCents, l.RefundedCents) > 0 {
		return ErrChargePaid
	}
	return repo.Cancel(ctx, clinicID, l.ID, reason)
}

// Payable trava a cobrança na transação de q para receber e a devolve com
// o saldo. Cobrança cancelada é ErrChargeCancelled.
func (s *Service) Payable(ctx context.Context, q *db.Queries, clinicID, id uuid.UUID) (Charge, error) {
	repo := NewRepository(q)
	l, err := repo.Lock(ctx, clinicID, id)
	if err != nil {
		return Charge{}, err
	}
	if l.Status == StatusCancelled {
		return Charge{}, ErrChargeCancelled
	}
	return repo.Get(ctx, clinicID, id)
}

// Lock trava a cobrança na transação de q sem exigir que esteja ativa (o
// estorno de cobrança cancelada continua possível).
func (s *Service) Lock(ctx context.Context, q *db.Queries, clinicID, id uuid.UUID) error {
	_, err := NewRepository(q).Lock(ctx, clinicID, id)
	return err
}

// Settle recalcula, na transação de q, o status da cobrança depois de um
// pagamento ou estorno: paga quando o recebido cobre o valor com desconto,
// senão aberta. Cobrança cancelada não muda.
func (s *Service) Settle(ctx context.Context, q *db.Queries, clinicID, id uuid.UUID) error {
	repo := NewRepository(q)
	l, err := repo.Lock(ctx, clinicID, id)
	if err != nil || l.Status == StatusCancelled {
		return err
	}
	next := settledStatus(l.AmountCents, l.DiscountCents, l.PaidCents, l.RefundedCents)
	if next == l.Status {
		return nil
	}
	return repo.SetStatus(ctx, clinicID, id, next)
}

// Discount lança o desconto da cobrança, com motivo obrigatório. Substitui o
// desconto anterior; 100% a torna cortesia. Cobrança cancelada não aceita.
func (s *Service) Discount(ctx context.Context, clinicID, userID, id uuid.UUID, discount br.Cents, reason string) (Charge, error) {
	reason, err := cleanReason(reason)
	if err != nil {
		return Charge{}, err
	}
	err = database.WithTx(ctx, s.pool, func(q *db.Queries) error {
		repo := NewRepository(q)
		l, err := repo.Lock(ctx, clinicID, id)
		if err != nil {
			return err
		}
		if l.Status == StatusCancelled {
			return ErrChargeCancelled
		}
		if err := checkDiscount(l.AmountCents, discount, l.PaidCents, l.RefundedCents); err != nil {
			return err
		}
		return repo.SetDiscount(ctx, clinicID, id, userID, discount, reason,
			settledStatus(l.AmountCents, discount, l.PaidCents, l.RefundedCents))
	})
	if err != nil {
		return Charge{}, err
	}
	return s.repo.Get(ctx, clinicID, id)
}
