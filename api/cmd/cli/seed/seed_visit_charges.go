package seed

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/jardelkuhnen/odontoluna/api/internal/db"
	"github.com/jardelkuhnen/odontoluna/api/internal/patients"
	"github.com/jardelkuhnen/odontoluna/api/internal/payments"
	"github.com/jardelkuhnen/odontoluna/api/internal/procedures"
	"github.com/jardelkuhnen/odontoluna/api/internal/quotes"
	"github.com/jardelkuhnen/odontoluna/api/internal/users"
	"github.com/jardelkuhnen/odontoluna/api/internal/visitcharges"
)

// demoVisitPayment é o pagamento de uma cobrança de manutenção; a posição é
// a da cobrança da mais antiga (0) à mais nova. percent é a parte do valor,
// em centésimos de por cento.
type demoVisitPayment struct {
	charge       int
	method       payments.Method
	installments int32 // só crédito
	percent      int64
}

// Seis cobranças de manutenção (seed_plans.go): as quatro mais antigas
// pagas (Pix e cartão), a quinta com pagamento parcial e a sexta, a única
// de depois do reajuste (R$ 220,00), em aberto.
var demoVisitPayments = []demoVisitPayment{
	{charge: 0, method: payments.MethodPix, percent: 10000},
	{charge: 1, method: payments.MethodCreditCard, installments: 2, percent: 10000},
	{charge: 2, method: payments.MethodPix, percent: 10000},
	{charge: 3, method: payments.MethodDebitCard, percent: 10000},
	{charge: 4, method: payments.MethodPix, percent: 5000},
}

// seedVisitPayments paga as cobranças de manutenção do paciente ortodôntico,
// pelo service (mesmas regras da API). Cobrança que já tem pagamento é
// pulada, então rodar de novo não duplica nada.
func seedVisitPayments(ctx context.Context, pool *pgxpool.Pool, clinicID uuid.UUID, now time.Time) error {
	q := db.New(pool)
	patientsSvc := patients.NewService(patients.NewRepository(q))
	proceduresSvc := procedures.NewService(pool, procedures.NewRepository(q))
	usersSvc := users.NewService(pool, users.NewRepository(q))
	quotesSvc := quotes.NewService(pool, quotes.NewRepository(q), patientsSvc, proceduresSvc, usersSvc)
	chargesSvc := visitcharges.NewService(pool, visitcharges.NewRepository(q), patientsSvc)
	svc := payments.NewService(pool, payments.NewRepository(q), quotesSvc, patientsSvc, chargesSvc)

	reception, err := q.GetUserByEmail(ctx, demoUsers[2].email)
	if err != nil {
		return fmt.Errorf("get demo reception: %w", err)
	}
	patientID, err := patientIDByCPF(ctx, patientsSvc, clinicID, demoPatients[orthoPatient])
	if err != nil {
		return err
	}
	list, err := chargesSvc.ListByPatient(ctx, clinicID, patientID)
	if err != nil {
		return fmt.Errorf("list visit charges: %w", err)
	}
	// A listagem vem da mais nova para a mais antiga; o seed segue a ordem inversa.
	charges := make([]visitcharges.Charge, 0, len(list))
	for i := len(list) - 1; i >= 0; i-- {
		charges = append(charges, list[i])
	}
	for i, dp := range demoVisitPayments {
		if dp.charge >= len(charges) {
			return fmt.Errorf("demo visit payment %d: charge %d not found", i, dp.charge)
		}
		c := charges[dp.charge]
		if c.PaidCents > 0 {
			continue
		}
		in := payments.Input{
			VisitChargeID: &c.ID, Method: dp.method, AmountCents: c.AmountCents.Percent(dp.percent),
			PaidAt: c.ChargeDate,
		}
		if dp.installments > 0 {
			in.Installments = &dp.installments
		}
		if _, err := svc.Pay(ctx, clinicID, reception.ID, in); err != nil {
			return fmt.Errorf("pay demo visit charge %d: %w", dp.charge, err)
		}
	}
	return nil
}
