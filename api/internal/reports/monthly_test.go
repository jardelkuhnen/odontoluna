package reports

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jardelkuhnen/odontoluna/api/internal/platform/br"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/httpx"
)

func TestLocalDate(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		now  time.Time
		want string
	}{
		{"meio-dia em São Paulo", time.Date(2026, 11, 20, 15, 0, 0, 0, time.UTC), "2026-11-20"},
		// 02:00 UTC ainda é o dia anterior em São Paulo (UTC-3).
		{"madrugada UTC é o dia anterior local", time.Date(2026, 11, 21, 2, 0, 0, 0, time.UTC), "2026-11-20"},
		{"23:59 local", time.Date(2026, 11, 21, 2, 59, 0, 0, time.UTC), "2026-11-20"},
		{"00:00 local", time.Date(2026, 11, 21, 3, 0, 0, 0, time.UTC), "2026-11-21"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, day(tt.want), localDate(tt.now, br.SaoPaulo))
		})
	}
}

func TestMonthlyWindow(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		today    string
		months   int
		from, to string
	}{
		{"12 meses até 20/11", "2026-11-20", 12, "2025-12-01", "2026-11-20"},
		{"6 meses até 20/11", "2026-11-20", 6, "2026-06-01", "2026-11-20"},
		{"2 meses: o anterior e o atual", "2026-11-20", 2, "2026-10-01", "2026-11-20"},
		{"vira o ano", "2026-02-10", 3, "2025-12-01", "2026-02-10"},
		{"12 meses em ano bissexto cabe no limite do relatório", "2028-02-29", 12, "2027-03-01", "2028-02-29"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			from, to := monthlyWindow(day(tt.today), tt.months)
			assert.Equal(t, day(tt.from), from)
			assert.Equal(t, day(tt.to), to)
			assert.NoError(t, checkRange(from, to))
		})
	}
}

func TestCheckMonths(t *testing.T) {
	t.Parallel()
	bad := httpx.ValidationError(map[string]string{"months": "Deve ficar entre 2 e 12"})
	tests := []struct {
		months int
		want   error
	}{
		{1, bad}, {2, nil}, {6, nil}, {12, nil}, {13, bad}, {0, bad}, {-3, bad},
	}
	for _, tt := range tests {
		assert.Equal(t, tt.want, checkMonths(tt.months), "months=%d", tt.months)
	}
}

func row(date string, received, refunded br.Cents) Row {
	return Row{Date: day(date), Method: "pix", ReceivedCents: received, RefundedCents: refunded}
}

func TestAggregateMonthly(t *testing.T) {
	t.Parallel()
	rows := []Row{
		row("2026-09-30", 1000, 0),
		row("2026-10-01", 2000, 0),
		row("2026-10-15", 3000, 500),
		row("2026-10-21", 9000, 0), // depois do dia 20: fora da comparação
		row("2026-11-05", 4000, 0),
		row("2026-11-20", 1000, 250),
	}
	got := aggregateMonthly(day("2026-11-20"), 3, rows)

	assert.Equal(t, day("2026-11-20"), got.Through)
	require.Len(t, got.Months, 3)
	assert.Equal(t, MonthTotals{Month: day("2026-09-01"), Totals: Totals{1000, 0, 1000}}, got.Months[0])
	assert.Equal(t, MonthTotals{Month: day("2026-10-01"), Totals: Totals{14000, 500, 13500}}, got.Months[1])
	assert.Equal(t, MonthTotals{Month: day("2026-11-01"), Totals: Totals{5000, 250, 4750}, Partial: true}, got.Months[2])
	assert.Equal(t, Comparison{Month: day("2026-10-01"), ThroughDay: 20, NetCents: 4500}, got.Comparison)
}

func TestAggregateMonthlyFillsEmptyMonths(t *testing.T) {
	t.Parallel()
	got := aggregateMonthly(day("2026-11-20"), 4, []Row{row("2026-08-10", 700, 0)})

	require.Len(t, got.Months, 4)
	assert.Equal(t, []time.Time{day("2026-08-01"), day("2026-09-01"), day("2026-10-01"), day("2026-11-01")},
		[]time.Time{got.Months[0].Month, got.Months[1].Month, got.Months[2].Month, got.Months[3].Month})
	assert.Equal(t, br.Cents(700), got.Months[0].NetCents)
	for _, m := range got.Months[1:] {
		assert.Equal(t, Totals{}, m.Totals)
	}
	assert.False(t, got.Months[2].Partial)
	assert.True(t, got.Months[3].Partial)
	assert.Equal(t, br.Cents(0), got.Comparison.NetCents)
}

func TestAggregateMonthlyEmpty(t *testing.T) {
	t.Parallel()
	got := aggregateMonthly(day("2026-11-20"), 2, nil)
	assert.Len(t, got.Months, 2)
	assert.Equal(t, Comparison{Month: day("2026-10-01"), ThroughDay: 20}, got.Comparison)
}

func TestComparisonThroughDayIsCappedByPreviousMonthLength(t *testing.T) {
	t.Parallel()
	// 31/03 comparado com fevereiro: só existem 28 dias.
	got := aggregateMonthly(day("2026-03-31"), 2, []Row{row("2026-02-28", 800, 0), row("2026-03-01", 100, 0)})
	assert.Equal(t, Comparison{Month: day("2026-02-01"), ThroughDay: 28, NetCents: 800}, got.Comparison)
}

func TestComparisonKeepsRefundAsPostedDay(t *testing.T) {
	t.Parallel()
	// Estorno lançado em 25/10 (depois do dia 20) não entra na comparação.
	got := aggregateMonthly(day("2026-11-20"), 2, []Row{row("2026-10-10", 1000, 0), row("2026-10-25", 0, 400)})
	assert.Equal(t, br.Cents(1000), got.Comparison.NetCents)
	assert.Equal(t, br.Cents(600), got.Months[0].NetCents)
}

func TestAggregateMonthlyAcrossYearBoundary(t *testing.T) {
	t.Parallel()
	got := aggregateMonthly(day("2026-02-10"), 4, []Row{
		row("2025-11-30", 100, 0),
		row("2025-12-01", 200, 0),
		row("2026-01-31", 400, 0),
		row("2026-02-03", 800, 0),
	})
	require.Len(t, got.Months, 4)
	want := []struct {
		month string
		net   br.Cents
	}{{"2025-11-01", 100}, {"2025-12-01", 200}, {"2026-01-01", 400}, {"2026-02-01", 800}}
	for i, w := range want {
		assert.Equal(t, day(w.month), got.Months[i].Month)
		assert.Equal(t, w.net, got.Months[i].NetCents, w.month)
	}
	assert.Equal(t, Comparison{Month: day("2026-01-01"), ThroughDay: 10, NetCents: 0}, got.Comparison)
}

func TestAggregateMonthlyIgnoresRowsOutsideTheWindow(t *testing.T) {
	t.Parallel()
	got := aggregateMonthly(day("2026-11-20"), 2, []Row{
		row("2026-09-30", 1, 0), // antes do primeiro mês
		row("2026-10-10", 10, 0),
		row("2026-12-05", 100, 0), // depois do mês atual
	})
	assert.Equal(t, br.Cents(10), got.Months[0].NetCents)
	assert.Equal(t, br.Cents(0), got.Months[1].NetCents)
}
