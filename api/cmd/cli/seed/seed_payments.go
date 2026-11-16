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
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/br"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/httpx"
	"github.com/jardelkuhnen/odontoluna/api/internal/procedures"
	"github.com/jardelkuhnen/odontoluna/api/internal/quotes"
	"github.com/jardelkuhnen/odontoluna/api/internal/users"
	"github.com/jardelkuhnen/odontoluna/api/internal/visitcharges"
)

// demoPayment é um pagamento do orçamento aceito do paciente `patient`
// (índice em demoPatients). percent é a parte do total do orçamento em
// centésimos de por cento; 0 quita o saldo devedor. refundPercent, quando
// maior que zero, estorna essa parte do pagamento logo depois.
type demoPayment struct {
	patient       int
	method        payments.Method
	installments  int32 // só crédito
	percent       int64
	daysAgo       int
	month         monthRule
	refundPercent int64
	refundReason  string
}

// monthRule prende o dia de um pagamento demo ao mês do seed. "Recebidas no
// mês" conta pelo dia do pagamento, então sem isso o cenário mudaria com o dia
// do mês em que o seed roda (30 dias atrás cai no mês passado a partir do dia 2).
type monthRule int

const (
	anyMonth      monthRule = iota // daysAgo como está
	thisMonth                      // nunca antes do dia 1 do mês corrente: conta em "recebidas no mês"
	previousMonth                  // nunca depois do último dia do mês passado: fica fora dele
)

// paymentDate é o dia do pagamento demo: daysAgo dias antes do dia local de
// now, ajustado pela regra de mês.
func paymentDate(now time.Time, daysAgo int, rule monthRule) time.Time {
	day := validUntil(now, -daysAgo)
	first := validUntil(now, 1-now.In(br.SaoPaulo).Day())
	switch {
	case rule == thisMonth && day.Before(first):
		return first
	case rule == previousMonth && !day.Before(first):
		return first.AddDate(0, 0, -1)
	}
	return day
}

// Três orçamentos aceitos (seed_quotes.go): o 1º com pagamentos parciais
// (saldo em aberto), o 2º quitado em duas formas, o 3º parcial com um
// estorno parcial.
//
// O 1º (paciente 2, parcelado em 6, seed_installments.go) mostra a regra da
// JBK-145: o 1º pagamento (34%, mês passado) quita as parcelas 1 e 2; o 2º
// (16%, neste mês) quita a 3, que venceu há mais de dois meses. Ela entra em
// "Recebidas" e no "Recebido no mês" pelo dia do pagamento, não pelo vencimento.
var demoPayments = []demoPayment{
	{patient: 2, method: payments.MethodPix, percent: 3400, daysAgo: 20, month: previousMonth},
	{patient: 2, method: payments.MethodCreditCard, installments: 3, percent: 1600, daysAgo: 10, month: thisMonth},
	{patient: 3, method: payments.MethodCash, percent: 5000, daysAgo: 12, month: thisMonth},
	{patient: 3, method: payments.MethodDebitCard, percent: 0, daysAgo: 5, month: thisMonth},
	{patient: 4, method: payments.MethodBoleto, percent: 3000, daysAgo: 15, month: thisMonth},
	{patient: 4, method: payments.MethodPix, percent: 2500, daysAgo: 7, month: thisMonth, refundPercent: 4000,
		refundReason: "Valor lançado em duplicidade; paciente já havia pago parte por boleto."},
}

// paymentAmount é o valor do pagamento: percent do total, ou o saldo
// devedor quando percent é 0.
func paymentAmount(total, due br.Cents, percent int64) br.Cents {
	if percent == 0 {
		return due
	}
	return total.Percent(percent)
}

// demoBilling reúne os services do faturamento que o seed usa: pacientes,
// orçamentos e pagamentos, montados sobre o pool como na API.
type demoBilling struct {
	patients *patients.Service
	quotes   *quotes.Service
	payments *payments.Service
}

func newDemoBilling(pool *pgxpool.Pool) demoBilling {
	q := db.New(pool)
	patientsSvc := patients.NewService(patients.NewRepository(q))
	proceduresSvc := procedures.NewService(pool, procedures.NewRepository(q))
	usersSvc := users.NewService(pool, users.NewRepository(q))
	quotesSvc := quotes.NewService(pool, quotes.NewRepository(q), patientsSvc, proceduresSvc, usersSvc)
	return demoBilling{
		patients: patientsSvc,
		quotes:   quotesSvc,
		payments: payments.NewService(pool, payments.NewRepository(q), quotesSvc, patientsSvc, visitcharges.NewService(pool, visitcharges.NewRepository(q), patientsSvc)),
	}
}

// acceptedQuotes devolve o orçamento aceito (o mais recente) de cada paciente
// demo, pelo índice em demoPatients; paciente sem orçamento aceito fica de fora.
func (b demoBilling) acceptedQuotes(ctx context.Context, clinicID uuid.UUID) (map[int]quotes.Quote, error) {
	accepted := quotes.StatusAccepted
	byPatient := map[int]quotes.Quote{}
	for i, p := range demoPatients {
		id, err := patientIDByCPF(ctx, b.patients, clinicID, p)
		if err != nil {
			return nil, err
		}
		list, _, err := b.quotes.List(ctx, clinicID, quotes.ListFilter{
			PatientID: &id, Status: &accepted, Page: httpx.Pagination{Page: 1, PageSize: 1},
		})
		if err != nil {
			return nil, fmt.Errorf("list accepted quotes: %w", err)
		}
		if len(list) > 0 {
			byPatient[i] = list[0]
		}
	}
	return byPatient, nil
}

// seedPayments grava pagamentos e um estorno nos orçamentos aceitos, pelo
// service (mesmas regras da API). Usa o pool, como seedQuotes. Orçamento que
// já tem pagamento é pulado, então rodar de novo não duplica nada.
func seedPayments(ctx context.Context, pool *pgxpool.Pool, clinicID uuid.UUID, now time.Time) error {
	return applyPayments(ctx, pool, clinicID, now, demoPayments)
}

// applyPayments grava os pagamentos de list nos orçamentos aceitos dos
// pacientes, pulando o orçamento que já tem pagamento.
func applyPayments(ctx context.Context, pool *pgxpool.Pool, clinicID uuid.UUID, now time.Time, list []demoPayment) error {
	q := db.New(pool)
	billing := newDemoBilling(pool)
	svc := billing.payments

	reception, err := q.GetUserByEmail(ctx, demoUsers[2].email)
	if err != nil {
		return fmt.Errorf("get demo reception: %w", err)
	}
	byPatient, err := billing.acceptedQuotes(ctx, clinicID)
	if err != nil {
		return err
	}

	// Orçamento que já tem pagamento (rodada anterior) é pulado inteiro.
	done := map[int]bool{}
	for patient, quote := range byPatient {
		bal, err := svc.Balance(ctx, clinicID, quote.ID)
		if err != nil {
			return fmt.Errorf("balance of quote %d: %w", quote.Number, err)
		}
		done[patient] = bal.PaidCents > 0
	}
	for i, dp := range list {
		quote, ok := byPatient[dp.patient]
		if !ok {
			return fmt.Errorf("demo payment %d: patient %d has no accepted quote", i, dp.patient)
		}
		if done[dp.patient] {
			continue
		}
		bal, err := svc.Balance(ctx, clinicID, quote.ID)
		if err != nil {
			return fmt.Errorf("balance demo payment %d: %w", i, err)
		}
		in := payments.Input{
			QuoteID: &quote.ID, Method: dp.method,
			AmountCents: paymentAmount(bal.TotalCents, bal.DueCents, dp.percent),
			PaidAt:      paymentDate(now, dp.daysAgo, dp.month),
		}
		if dp.installments > 0 {
			in.Installments = &dp.installments
		}
		paid, err := svc.Pay(ctx, clinicID, reception.ID, in)
		if err != nil {
			return fmt.Errorf("pay demo payment %d: %w", i, err)
		}
		if dp.refundPercent > 0 {
			if _, err := svc.Refund(ctx, clinicID, reception.ID, paid.ID, paid.AmountCents.Percent(dp.refundPercent), dp.refundReason, now); err != nil {
				return fmt.Errorf("refund demo payment %d: %w", i, err)
			}
		}
	}
	return nil
}
