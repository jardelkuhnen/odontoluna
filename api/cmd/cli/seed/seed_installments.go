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
// demoPatients): uma parcela por item de dueDays, de valor igual, com o
// vencimento em dias a partir de hoje (negativo = já passou). As `paidInMonth`
// primeiras parcelas são as que os pagamentos demo quitam e vencem no mês
// corrente (veja dueDate); com zero, o vencimento vale como está.
type demoInstallment struct {
	patient     int
	dueDays     []int
	paidInMonth int
	method      payments.Method
}

// O orçamento do paciente 2 tem metade paga (seed_payments.go): com 6 parcelas
// iguais, as três primeiras saem quitadas (as duas primeiras no mês passado e a
// terceira neste mês, atrasada: "recebidas" é pelo dia do pagamento) e as outras
// ficam duas vencidas (uma com mais de 30 dias) e uma a vencer.
// Os orçamentos dos pacientes 3 (quitado) e 4 (em aberto) ficam sem parcelas,
// para mostrar o card vazio. Os parcelamentos dos orçamentos dos planos de
// ortodontia estão em seed_receivables.go.
var demoInstallments = []demoInstallment{
	{patient: 2, dueDays: []int{-125, -95, -65, -35, -5, 25}, method: payments.MethodBoleto},
}

// dueDate é o vencimento de uma parcela demo: `days` dias a partir do dia
// local de now. Com inMonth, nunca antes do dia 1 do mês corrente, para a
// parcela quitada contar em "recebidas no mês"; no dia 1 todas caem nele.
func dueDate(now time.Time, days int, inMonth bool) time.Time {
	due := validUntil(now, days)
	if first := validUntil(now, 1-now.In(br.SaoPaulo).Day()); inMonth && due.Before(first) {
		return first
	}
	return due
}

// splitInstallments divide total em uma parcela por item de dueDays, iguais
// em centavos (a sobra vai para a última); os `paidInMonth` primeiros
// vencimentos ficam dentro do mês de now (dueDate).
func splitInstallments(total br.Cents, dueDays []int, paidInMonth int, method payments.Method, now time.Time) []receivables.InstallmentInput {
	count := len(dueDays)
	if count < 1 {
		return nil
	}
	each := total / br.Cents(count)
	out := make([]receivables.InstallmentInput, count)
	for i, days := range dueDays {
		amount := each
		if i == count-1 {
			amount = total - each*br.Cents(count-1)
		}
		out[i] = receivables.InstallmentInput{
			Number:      int32(i + 1),
			DueDate:     dueDate(now, days, i < paidInMonth),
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
	return applyInstallments(ctx, pool, clinicID, now, demoInstallments)
}

// applyInstallments parcela o orçamento aceito de cada item de list, pulando
// o que já tem parcelas.
func applyInstallments(ctx context.Context, pool *pgxpool.Pool, clinicID uuid.UUID, now time.Time, list []demoInstallment) error {
	billing := newDemoBilling(pool)
	svc := receivables.NewService(pool, receivables.NewRepository(db.New(pool)), billing.payments)
	byPatient, err := billing.acceptedQuotes(ctx, clinicID)
	if err != nil {
		return err
	}
	for i, di := range list {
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
		in := splitInstallments(quote.TotalCents, di.dueDays, di.paidInMonth, di.method, now)
		if _, err := svc.ReplaceInstallments(ctx, clinicID, quote.ID, in, now); err != nil {
			return fmt.Errorf("replace installments of quote %d: %w", quote.Number, err)
		}
	}
	return nil
}
