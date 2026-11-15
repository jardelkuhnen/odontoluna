package seed

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jardelkuhnen/odontoluna/api/internal/payments"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/br"
)

// demoQuoteTotals são totais de orçamento aceito no tamanho dos do seed; a
// conta só precisa da proporção entre pagamento e parcelas.
var demoQuoteTotals = map[int]br.Cents{
	2:                     680_000, // seed_quotes.go: ortodontia com desconto
	orthoPatient:          250_000, // plano "Aparelho fixo estético"
	scheduledOrthoPatient: 200_000, // plano "Aparelho fixo (manutenção marcada)"
}

// installmentGroups são as parcelas demo contadas por situação em um dia, como
// GET /receivables as agrupa; upcomingLater é o que vence depois de 30 dias
// (fora do filtro padrão da tela) e paidOutside, o quitado de fora do mês.
type installmentGroups struct {
	overdue, dueToday, upcoming, upcomingLater, paidMonth, paidOutside int
	maxOverdueDays                                                     int
}

// paidParts é quantas parcelas de di os pagamentos demo quitam, na ordem.
func paidParts(t *testing.T, di demoInstallment, total br.Cents, now time.Time) int {
	t.Helper()
	var net br.Cents
	for _, p := range append(append([]demoPayment{}, demoPayments...), demoPlanPayments...) {
		if p.patient != di.patient {
			continue
		}
		require.NotZero(t, p.percent, "pagamento de parcelamento não quita o saldo")
		net += total.Percent(p.percent)
		if p.refundPercent > 0 {
			net -= total.Percent(p.percent).Percent(p.refundPercent)
		}
	}
	paid := 0
	for _, in := range splitInstallments(total, di.dueDays, di.paidInMonth, di.method, now) {
		if net < in.AmountCents {
			break
		}
		net -= in.AmountCents
		paid++
	}
	return paid
}

func countInstallments(t *testing.T, now time.Time) installmentGroups {
	t.Helper()
	var g installmentGroups
	today := validUntil(now, 0)
	monthStart := validUntil(now, 1-now.In(br.SaoPaulo).Day())
	nextMonth := time.Date(monthStart.Year(), monthStart.Month()+1, 1, 0, 0, 0, 0, time.UTC)
	for _, di := range append(append([]demoInstallment{}, demoInstallments...), demoPlanInstallments...) {
		total, ok := demoQuoteTotals[di.patient]
		require.True(t, ok, "sem total para o paciente %d", di.patient)
		paid := paidParts(t, di, total, now)
		for i, in := range splitInstallments(total, di.dueDays, di.paidInMonth, di.method, now) {
			days := int(in.DueDate.Sub(today).Hours() / 24)
			switch {
			case i < paid && !in.DueDate.Before(monthStart) && in.DueDate.Before(nextMonth):
				g.paidMonth++
			case i < paid:
				g.paidOutside++
			case days < 0:
				g.overdue++
				g.maxOverdueDays = max(g.maxOverdueDays, -days)
			case days == 0:
				g.dueToday++
			case days <= 30:
				g.upcoming++
			default:
				g.upcomingLater++
			}
		}
	}
	return g
}

// As parcelas demo fecham o que o cenário de contas a receber pede delas, em
// qualquer dia do ano: o resto (cobranças de visita e saldos de orçamento sem
// parcelas) vem de seed_visit_charges.go e seed_payments.go (ver seed_receivables.go).
func TestDemoInstallmentsFillTheReceivablesScenario(t *testing.T) {
	t.Parallel()
	for day := time.Date(2026, time.January, 1, 12, 0, 0, 0, br.SaoPaulo); day.Year() < 2029; day = day.AddDate(0, 0, 1) {
		g := countInstallments(t, day)
		assert.Equal(t, installmentGroups{
			overdue: 2, dueToday: 0, upcoming: 3 + 1, upcomingLater: 0, paidMonth: 4, paidOutside: 3, maxOverdueDays: g.maxOverdueDays,
		}, g, day.Format("2006-01-02"))
		assert.Greater(t, g.maxOverdueDays, 30, "uma parcela vencida há mais de 30 dias: %s", day.Format("2006-01-02"))
	}
}

func TestDemoPlanPaymentsAreValid(t *testing.T) {
	t.Parallel()
	accepted := acceptedDemoPatients()
	methods := map[payments.Method]bool{}
	sums := map[int]int64{}
	for i, p := range demoPlanPayments {
		assert.True(t, accepted[p.patient], "payment %d: orçamento precisa estar aceito", i)
		assert.NotZero(t, p.percent, "payment %d: parcelamento não quita o saldo", i)
		assert.Equal(t, p.method == payments.MethodCreditCard, p.installments > 0, "payment %d: parcelas só no crédito", i)
		assert.GreaterOrEqual(t, p.daysAgo, 0, "payment %d", i)
		assert.Zero(t, p.refundPercent, "payment %d", i)
		methods[p.method] = true
		sums[p.patient] += p.percent
		assert.LessOrEqual(t, sums[p.patient], int64(10_000), "payment %d passa do total", i)
	}
	assert.GreaterOrEqual(t, len(methods), 2)
	// Cada pagamento é de um orçamento já coberto por demoPlanInstallments.
	planned := map[int]bool{}
	for _, di := range demoPlanInstallments {
		planned[di.patient] = true
		// Os pagamentos quitam exatamente as parcelas marcadas como pagas no mês.
		assert.Equal(t, di.paidInMonth, paidParts(t, di, demoQuoteTotals[di.patient], time.Now()), "patient %d", di.patient)
	}
	for _, p := range demoPlanPayments {
		assert.True(t, planned[p.patient], "patient %d paga sem parcelas", p.patient)
	}
	// Os pagamentos dos orçamentos de demoPayments não são tocados aqui.
	for _, p := range demoPlanPayments {
		for _, o := range demoPayments {
			assert.NotEqual(t, o.patient, p.patient)
		}
	}
}
