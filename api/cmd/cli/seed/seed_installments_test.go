package seed

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jardelkuhnen/odontoluna/api/internal/payments"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/br"
	"github.com/jardelkuhnen/odontoluna/api/internal/quotes"
)

func TestDueDate(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, time.November, 15, 15, 0, 0, 0, time.UTC)
	tests := []struct {
		name    string
		now     time.Time
		days    int
		inMonth bool
		want    string
	}{
		{"today", now, 0, false, "2026-11-15"},
		{"future", now, 25, false, "2026-12-10"},
		{"past crosses the month", now, -35, false, "2026-10-11"},
		{"past inside the month stays", now, -10, true, "2026-11-05"},
		{"past before the month is clamped to day 1", now, -35, true, "2026-11-01"},
		{"exactly day 1 stays", now, -14, true, "2026-11-01"},
		{"future is never clamped", now, 20, true, "2026-12-05"},
		{"on day 1 everything past is day 1", time.Date(2026, time.December, 1, 15, 0, 0, 0, time.UTC), -28, true, "2026-12-01"},
		// 1º de dezembro às 01:00 UTC ainda é 30 de novembro em São Paulo.
		{"Sao Paulo decides the day", time.Date(2026, time.December, 1, 1, 0, 0, 0, time.UTC), 0, false, "2026-11-30"},
		{"Sao Paulo decides the month", time.Date(2026, time.December, 1, 1, 0, 0, 0, time.UTC), -40, true, "2026-11-01"},
	}
	for _, tt := range tests {
		assert.Equal(t, tt.want, dueDate(tt.now, tt.days, tt.inMonth).Format("2006-01-02"), tt.name)
	}
}

func TestSplitInstallments(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, time.November, 13, 15, 0, 0, 0, time.UTC)
	tests := []struct {
		name        string
		total       br.Cents
		dueDays     []int
		paidInMonth int
		amounts     []br.Cents
		dues        []string
	}{
		{"even split", 270_000, []int{-35, -5, 25}, 0, []br.Cents{90_000, 90_000, 90_000},
			[]string{"2026-10-09", "2026-11-08", "2026-12-08"}},
		{"remainder goes to the last", 100_000, []int{0, 14, 28}, 0, []br.Cents{33_333, 33_333, 33_334},
			[]string{"2026-11-13", "2026-11-27", "2026-12-11"}},
		{"paid ones are clamped to the month", 100_000, []int{-28, -14, 14}, 2, []br.Cents{33_333, 33_333, 33_334},
			[]string{"2026-11-01", "2026-11-01", "2026-11-27"}},
		{"only the first paid ones are clamped", 100_000, []int{-28, -14, -7}, 1, []br.Cents{33_333, 33_333, 33_334},
			[]string{"2026-11-01", "2026-10-30", "2026-11-06"}},
		{"single installment", 12_345, []int{0}, 0, []br.Cents{12_345}, []string{"2026-11-13"}},
	}
	for _, tt := range tests {
		got := splitInstallments(tt.total, tt.dueDays, tt.paidInMonth, payments.MethodBoleto, now)
		require.Len(t, got, len(tt.dueDays), tt.name)
		var sum br.Cents
		for i, in := range got {
			assert.EqualValues(t, i+1, in.Number, tt.name)
			assert.Equal(t, tt.amounts[i], in.AmountCents, tt.name)
			assert.Equal(t, tt.dues[i], in.DueDate.Format("2006-01-02"), tt.name)
			require.NotNil(t, in.Method, tt.name)
			assert.Equal(t, payments.MethodBoleto, *in.Method, tt.name)
			sum += in.AmountCents
		}
		assert.Equal(t, tt.total, sum, tt.name)
	}
}

func TestSplitInstallmentsWithoutDueDays(t *testing.T) {
	t.Parallel()
	assert.Nil(t, splitInstallments(100_000, nil, 0, payments.MethodPix, time.Now()))
	assert.Nil(t, splitInstallments(100_000, []int{}, 0, payments.MethodPix, time.Now()))
}

// acceptedDemoPatients são os pacientes (índice em demoPatients) com orçamento
// aceito: os de demoQuotes e os dos planos de ortodontia (seed_plans.go).
func acceptedDemoPatients() map[int]bool {
	accepted := map[int]bool{orthoPatient: true, scheduledOrthoPatient: true}
	for _, q := range demoQuotes {
		if q.status == quotes.StatusAccepted {
			accepted[q.patient] = true
		}
	}
	return accepted
}

func TestDemoInstallmentsAreValid(t *testing.T) {
	t.Parallel()
	accepted := acceptedDemoPatients()
	seen := map[int]bool{}
	for i, di := range append(append([]demoInstallment{}, demoInstallments...), demoPlanInstallments...) {
		require.Less(t, di.patient, len(demoPatients), "installment %d", i)
		assert.True(t, accepted[di.patient], "installment %d: orçamento precisa estar aceito", i)
		assert.False(t, seen[di.patient], "installment %d: um parcelamento por paciente", i)
		seen[di.patient] = true
		assert.Greater(t, len(di.dueDays), 1, "installment %d", i)
		assert.LessOrEqual(t, len(di.dueDays), 24, "installment %d", i)
		assert.IsNonDecreasing(t, di.dueDays, "installment %d: vencimento não pode voltar", i)
		assert.GreaterOrEqual(t, di.paidInMonth, 0, "installment %d", i)
		assert.Less(t, di.paidInMonth, len(di.dueDays), "installment %d: sobra parcela em aberto", i)
		// A parcela quitada no mês vence até hoje; as demais não voltam no tempo.
		for j := 0; j < di.paidInMonth; j++ {
			assert.LessOrEqual(t, di.dueDays[j], 0, "installment %d.%d", i, j)
		}
	}
	// Ao menos um orçamento aceito fica sem parcelas, para mostrar o card vazio.
	withoutPlan := 0
	for p := range accepted {
		if !seen[p] {
			withoutPlan++
		}
	}
	assert.Positive(t, withoutPlan)
}
