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

func TestPaymentAmount(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name       string
		total, due int64
		percent    int64
		want       int64
	}{
		{"percent of total", 100_000, 100_000, 2500, 25_000},
		{"percent ignores due", 100_000, 40_000, 1000, 10_000},
		{"zero settles the due", 100_001, 50_001, 0, 50_001},
		{"rounds half cent up", 1_001, 1_001, 5000, 501},
	}
	for _, tt := range tests {
		assert.EqualValues(t, tt.want, paymentAmount(br.Cents(tt.total), br.Cents(tt.due), tt.percent), tt.name)
	}
}

func TestDemoPaymentsAreValid(t *testing.T) {
	t.Parallel()
	methods := map[payments.Method]bool{}
	refunds := 0
	sums := map[int]int64{}
	settled := map[int]bool{}
	for i, p := range demoPayments {
		require.Less(t, p.patient, len(demoPatients), "payment %d", i)
		var accepted bool
		for _, q := range demoQuotes {
			accepted = accepted || (q.patient == p.patient && q.status == quotes.StatusAccepted)
		}
		assert.True(t, accepted, "payment %d: orçamento precisa estar aceito", i)
		assert.False(t, settled[p.patient], "payment %d: nada depois de quitar", i)
		assert.Equal(t, p.method == payments.MethodCreditCard, p.installments > 0, "payment %d: parcelas só no crédito", i)
		assert.GreaterOrEqual(t, p.daysAgo, 0, "payment %d", i)
		methods[p.method] = true
		if p.percent == 0 {
			settled[p.patient] = true
		}
		sums[p.patient] += p.percent
		assert.LessOrEqual(t, sums[p.patient], int64(10_000), "payment %d passa do total", i)
		assert.Equal(t, p.refundPercent > 0, p.refundReason != "", "payment %d: motivo só no estorno", i)
		assert.LessOrEqual(t, p.refundPercent, int64(10_000), "payment %d", i)
		if p.refundPercent > 0 {
			refunds++
		}
	}
	assert.Equal(t, 1, refunds)
	assert.GreaterOrEqual(t, len(methods), 4)
	assert.NotEmpty(t, settled, "falta um orçamento quitado")
}

func TestPaymentDate(t *testing.T) {
	t.Parallel()
	nov15 := time.Date(2026, time.November, 15, 15, 0, 0, 0, time.UTC)
	nov1 := time.Date(2026, time.November, 1, 15, 0, 0, 0, time.UTC)
	jan2 := time.Date(2027, time.January, 2, 15, 0, 0, 0, time.UTC)
	tests := []struct {
		name    string
		now     time.Time
		daysAgo int
		rule    monthRule
		want    string
	}{
		{"any month is days ago as is", nov15, 20, anyMonth, "2026-10-26"},
		{"this month keeps a day inside it", nov15, 10, thisMonth, "2026-11-05"},
		{"this month clamps to day 1", nov15, 20, thisMonth, "2026-11-01"},
		{"this month, exactly day 1", nov15, 14, thisMonth, "2026-11-01"},
		{"previous month keeps a day before it", nov15, 20, previousMonth, "2026-10-26"},
		{"previous month clamps to the last day", nov15, 10, previousMonth, "2026-10-31"},
		{"previous month, today", nov15, 0, previousMonth, "2026-10-31"},
		{"on day 1 this month is today", nov1, 12, thisMonth, "2026-11-01"},
		{"on day 1 previous month is yesterday", nov1, 0, previousMonth, "2026-10-31"},
		{"previous month crosses the year", jan2, 0, previousMonth, "2026-12-31"},
		// 1º de dezembro às 01:00 UTC ainda é 30 de novembro em São Paulo.
		{"Sao Paulo decides the day", time.Date(2026, time.December, 1, 1, 0, 0, 0, time.UTC), 0, thisMonth, "2026-11-30"},
	}
	for _, tt := range tests {
		assert.Equal(t, tt.want, paymentDate(tt.now, tt.daysAgo, tt.rule).Format("2006-01-02"), tt.name)
	}
}
