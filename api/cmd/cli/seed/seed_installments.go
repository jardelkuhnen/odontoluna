package seed

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/jardelkuhnen/odontoluna/api/internal/db"
	"github.com/jardelkuhnen/odontoluna/api/internal/payments"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/br"
	"github.com/jardelkuhnen/odontoluna/api/internal/receivables"
)

// demoInstallment parcela o orçamento aceito do paciente `patient` (índice em
// demoPatients) em `count` vezes mensais, a primeira vencendo no dia 5 de
// `firstMonthsAgo` meses atrás.
type demoInstallment struct {
	patient        int
	count          int
	firstMonthsAgo int
	method         payments.Method
}

// O orçamento do paciente 2 tem metade paga (seed_payments.go): com 6 parcelas
// iguais, as três primeiras saem quitadas e as outras ficam vencida, a vencer
// e em dia. Os orçamentos dos pacientes 3 (quitado) e 4 (em aberto) ficam sem
// parcelas, para mostrar o card vazio.
var demoInstallments = []demoInstallment{
	{patient: 2, count: 6, firstMonthsAgo: 4, method: payments.MethodBoleto},
}

// installmentDueDay é o dia do mês dos vencimentos demo; abaixo de 28, nunca
// precisa ser limitado ao fim do mês.
const installmentDueDay = 5

// splitInstallments divide total em count parcelas mensais iguais, em
// centavos (a sobra vai para a última); a primeira vence no dia 5, `monthsAgo`
// meses antes do mês de `now`.
func splitInstallments(total br.Cents, count, monthsAgo int, method payments.Method, now time.Time) []receivables.InstallmentInput {
	if count < 1 {
		return nil
	}
	y, month, _ := now.In(br.SaoPaulo).Date()
	each := total / br.Cents(count)
	out := make([]receivables.InstallmentInput, count)
	for i := range out {
		amount := each
		if i == count-1 {
			amount = total - each*br.Cents(count-1)
		}
		out[i] = receivables.InstallmentInput{
			Number:      int32(i + 1),
			DueDate:     time.Date(y, month-time.Month(monthsAgo)+time.Month(i), installmentDueDay, 0, 0, 0, 0, time.UTC),
			AmountCents: amount,
			Method:      &method,
		}
	}
	return out
}

// seedInstallments grava o parcelamento demo pelo service (mesmas regras da
// API). Orçamento que já tem parcelas é pulado, então rodar de novo não
// duplica nada.
func seedInstallments(ctx context.Context, pool *pgxpool.Pool, clinicID uuid.UUID, now time.Time) error {
	billing := newDemoBilling(pool)
	svc := receivables.NewService(pool, receivables.NewRepository(db.New(pool)), billing.payments)
	byPatient, err := billing.acceptedQuotes(ctx, clinicID)
	if err != nil {
		return err
	}
	for i, di := range demoInstallments {
		quote, ok := byPatient[di.patient]
		if !ok {
			return fmt.Errorf("demo installment %d: patient %d has no accepted quote", i, di.patient)
		}
		existing, err := svc.Installments(ctx, clinicID, quote.ID, now)
		if err != nil {
			return fmt.Errorf("list installments of quote %d: %w", quote.Number, err)
		}
		if len(existing) > 0 {
			continue
		}
		in := splitInstallments(quote.TotalCents, di.count, di.firstMonthsAgo, di.method, now)
		if _, err := svc.ReplaceInstallments(ctx, clinicID, quote.ID, in, now); err != nil {
			return fmt.Errorf("replace installments of quote %d: %w", quote.Number, err)
		}
	}
	return nil
}
