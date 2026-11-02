package visitcharges

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/jardelkuhnen/odontoluna/api/internal/appointments"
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
	if c.SessionID != nil {
		exists, err := repo.ActiveExists(ctx, clinicID, *c.SessionID)
		if err != nil || exists {
			return err
		}
	}
	return repo.Insert(ctx, clinicID, c)
}

// AppointmentStatusChanged é o appointments.StatusHook das cobranças de
// procedimento avulso. Ao concluir a consulta, cobra o que foi registrado
// nela; ao reabri-la, cancela a cobrança ainda não paga (com pagamento, 409).
func (s *Service) AppointmentStatusChanged(ctx context.Context, q *db.Queries, clinicID uuid.UUID, appt appointments.Appointment, to appointments.Status, _ *appointments.Followup, _ *appointments.Signature, now time.Time) error {
	switch {
	case to == appointments.StatusCompleted:
		return s.ChargeAppointment(ctx, q, clinicID, appt.PatientID, appt.ID, now)
	case appt.Status == appointments.StatusCompleted:
		return s.cancelByAppointment(ctx, q, clinicID, appt.ID, "Consulta reaberta")
	}
	return nil
}

// ChargeAppointment gera, na transação de q, a cobrança de cada procedimento
// da consulta pelo preço do catálogo de hoje. Antes, os procedimentos que o
// paciente tem em orçamento avulso aceito consomem o saldo dele e só cobram
// o que passar (ver CoverProcedures); os de item de plano não cobram. Consulta que já tem cobrança ativa não gera
// outra, então chamar de novo não duplica nada.
func (s *Service) ChargeAppointment(ctx context.Context, q *db.Queries, clinicID, patientID, appointmentID uuid.UUID, now time.Time) error {
	repo := NewRepository(q)
	exists, err := repo.ProcedureChargeExists(ctx, clinicID, appointmentID)
	if err != nil || exists {
		return err
	}
	if err := repo.CoverProcedures(ctx, clinicID, patientID, appointmentID); err != nil {
		return err
	}
	lines, err := repo.Chargeable(ctx, clinicID, patientID, appointmentID)
	if err != nil {
		return err
	}
	y, m, d := now.In(br.SaoPaulo).Date()
	day := time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
	for _, c := range lines {
		c.ChargeDate = day
		if err := s.Create(ctx, q, clinicID, c); err != nil {
			return err
		}
	}
	return nil
}

// Preview devolve, linha a linha, o que concluir a consulta cobraria ou por
// que não cobraria (coberto pelo plano ou pelo orçamento #N).
func (s *Service) Preview(ctx context.Context, clinicID, appointmentID uuid.UUID) ([]PreviewItem, error) {
	return s.repo.Preview(ctx, clinicID, appointmentID)
}

// cancelByAppointment cancela as cobranças ativas de procedimento avulso da
// consulta e desfaz os vínculos com orçamento, devolvendo o saldo. Se alguma já tem valor recebido, é ErrChargePaid (409) e nada é
// cancelado: o pagamento precisa ser estornado antes.
func (s *Service) cancelByAppointment(ctx context.Context, q *db.Queries, clinicID, appointmentID uuid.UUID, reason string) error {
	repo := NewRepository(q)
	locked, err := repo.LockByAppointment(ctx, clinicID, appointmentID)
	if err != nil {
		return err
	}
	for _, l := range locked {
		if netPaid(l.PaidCents, l.RefundedCents) > 0 {
			return ErrChargePaid
		}
	}
	for _, l := range locked {
		if err := repo.Cancel(ctx, clinicID, l.ID, reason); err != nil {
			return err
		}
	}
	return repo.UncoverProcedures(ctx, clinicID, appointmentID)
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
