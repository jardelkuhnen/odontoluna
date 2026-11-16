package seed

import (
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jardelkuhnen/odontoluna/api/internal/payables"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/br"
)

// payableGroups são as contas a pagar demo contadas por situação em um dia.
// created conta o que o service cria na criação (uma por item de
// demoPayables); generated, as contas seguintes que a baixa das pagas mensais
// cria; os dois entram no resumo.
type payableGroups struct {
	overdue, dueToday, upcoming, paid int
	generated                         int
}

func countPayables(now time.Time) payableGroups {
	var g payableGroups
	today := validUntil(now, 0)
	for _, d := range demoPayables {
		due := d.fields(now).DueDate
		switch {
		case d.paid:
			g.paid++
			if d.recurrence == payables.RecurrenceMonthly {
				// A baixa cria a do mês seguinte, no mesmo dia (ou no último do mês).
				g.generated++
			}
		case due.Before(today):
			g.overdue++
		case due.Equal(today):
			g.dueToday++
		default:
			g.upcoming++
		}
	}
	g.upcoming += g.generated
	return g
}

// As contas demo fecham o cenário de contas a pagar em qualquer dia do ano:
// 1 vencida, 1 que vence hoje, 5 a vencer (3 criadas em aberto e 2 geradas
// pela baixa das mensais) e 3 pagas no mês.
func TestDemoPayablesFillThePayablesScenario(t *testing.T) {
	t.Parallel()
	for day := time.Date(2026, time.January, 1, 12, 0, 0, 0, br.SaoPaulo); day.Year() < 2029; day = day.AddDate(0, 0, 1) {
		assert.Equal(t, payableGroups{overdue: 1, dueToday: 1, upcoming: 5, paid: 3, generated: 2}, countPayables(day), day.Format("2006-01-02"))
	}
}

func TestDemoPayablesAreValid(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, time.November, 15, 15, 0, 0, 0, time.UTC)
	categories := map[string]bool{}
	for i, d := range demoPayables {
		assert.NotEmpty(t, d.description, "payable %d", i)
		assert.Positive(t, d.cents, "payable %d", i)
		assert.Contains(t, []string{
			payables.CategoryRent, payables.CategoryPayroll, payables.CategoryTaxes, payables.CategoryMaterials,
			payables.CategoryLab, payables.CategoryUtilities, payables.CategoryOther,
		}, d.category, "payable %d", i)
		assert.Contains(t, []string{payables.RecurrenceNone, payables.RecurrenceMonthly}, d.recurrence, "payable %d", i)
		assert.Contains(t, []string{
			payables.MethodPix, payables.MethodCash, payables.MethodDebitCard, payables.MethodCreditCard,
			payables.MethodBoleto, payables.MethodBankTransfer,
		}, d.method, "payable %d", i)
		categories[d.category] = true
		if d.paid {
			// Paga hoje pelo service: a conta já venceu ou vence hoje.
			assert.LessOrEqual(t, d.dueDays, 0, "payable %d", i)
		}
		f := d.fields(now)
		assert.Equal(t, d.description, f.Description)
		assert.Equal(t, d.cents, f.AmountCents)
		assert.Equal(t, d.category, f.Category)
		assert.Equal(t, d.recurrence, f.Recurrence)
		assert.Equal(t, d.method, f.Method)
		assert.Equal(t, d.supplier, f.Supplier)
	}
	// As seis categorias do protótipo, e ao menos uma conta mensal em aberto.
	for _, c := range []string{
		payables.CategoryRent, payables.CategoryPayroll, payables.CategoryTaxes,
		payables.CategoryMaterials, payables.CategoryLab, payables.CategoryUtilities,
	} {
		assert.True(t, categories[c], "falta a categoria %s", c)
	}
	assert.True(t, slices.ContainsFunc(demoPayables, func(d demoPayable) bool {
		return !d.paid && d.recurrence == payables.RecurrenceMonthly
	}))
	// A baixa cria a próxima conta com o mesmo vencimento do mês seguinte: a
	// paga mensal vence antes de hoje para a nova cair a até 30 dias, dentro do
	// filtro padrão da tela. Só no dia 1 de mês com 31 dias o vencimento fica
	// limitado ao dia 1 e a nova cai a 31 dias (seed_finance_test.go).
	for i, d := range demoPayables {
		if d.paid && d.recurrence == payables.RecurrenceMonthly {
			assert.Less(t, d.dueDays, 0, "payable %d", i)
		}
	}
}

func TestDemoPayablesDatesAreRelativeToTheSeedDay(t *testing.T) {
	t.Parallel()
	require.NotEmpty(t, demoPayables)
	a := time.Date(2026, time.November, 15, 15, 0, 0, 0, time.UTC)
	b := a.AddDate(0, 0, 3)
	for i, d := range demoPayables {
		if d.paid {
			continue
		}
		assert.Equal(t, 3, int(d.fields(b).DueDate.Sub(d.fields(a).DueDate).Hours()/24), "payable %d", i)
	}
}
