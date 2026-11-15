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

func TestSplitInstallments(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, time.November, 13, 15, 0, 0, 0, time.UTC)
	tests := []struct {
		name      string
		total     br.Cents
		count     int
		monthsAgo int
		amounts   []br.Cents
		dues      []string
	}{
		{"even split", 270_000, 6, 1, []br.Cents{45_000, 45_000, 45_000, 45_000, 45_000, 45_000},
			[]string{"2026-10-05", "2026-11-05", "2026-12-05", "2027-01-05", "2027-02-05", "2027-03-05"}},
		{"remainder goes to the last", 100_000, 3, 0, []br.Cents{33_333, 33_333, 33_334},
			[]string{"2026-11-05", "2026-12-05", "2027-01-05"}},
		{"crosses the year back", 20_000, 2, 11, []br.Cents{10_000, 10_000},
			[]string{"2025-12-05", "2026-01-05"}},
		{"single installment", 12_345, 1, 0, []br.Cents{12_345}, []string{"2026-11-05"}},
	}
	for _, tt := range tests {
		got := splitInstallments(tt.total, tt.count, tt.monthsAgo, payments.MethodBoleto, now)
		require.Len(t, got, tt.count, tt.name)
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

func TestSplitInstallmentsWithoutCount(t *testing.T) {
	t.Parallel()
	assert.Nil(t, splitInstallments(100_000, 0, 0, payments.MethodPix, time.Now()))
	assert.Nil(t, splitInstallments(100_000, -1, 0, payments.MethodPix, time.Now()))
}

// A hora de São Paulo decide o mês: 1º de dezembro às 01:00 UTC ainda é novembro lá.
func TestSplitInstallmentsUsesSaoPauloMonth(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, time.December, 1, 1, 0, 0, 0, time.UTC)
	got := splitInstallments(10_000, 1, 0, payments.MethodPix, now)
	require.Len(t, got, 1)
	assert.Equal(t, "2026-11-05", got[0].DueDate.Format("2006-01-02"))
}

func TestDemoInstallmentsAreValid(t *testing.T) {
	t.Parallel()
	seen := map[int]bool{}
	for i, di := range demoInstallments {
		require.Less(t, di.patient, len(demoPatients), "installment %d", i)
		var accepted bool
		for _, q := range demoQuotes {
			accepted = accepted || (q.patient == di.patient && q.status == quotes.StatusAccepted)
		}
		assert.True(t, accepted, "installment %d: orçamento precisa estar aceito", i)
		assert.False(t, seen[di.patient], "installment %d: um parcelamento por paciente", i)
		seen[di.patient] = true
		assert.Greater(t, di.count, 1, "installment %d", i)
		assert.LessOrEqual(t, di.count, 24, "installment %d", i)
		assert.GreaterOrEqual(t, di.firstMonthsAgo, 0, "installment %d", i)
	}
	// Ao menos um orçamento aceito fica sem parcelas, para mostrar o card vazio.
	accepted := 0
	for _, q := range demoQuotes {
		if q.status == quotes.StatusAccepted && !seen[q.patient] {
			accepted++
		}
	}
	assert.Positive(t, accepted)
}
