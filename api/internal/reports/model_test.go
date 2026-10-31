package reports

import (
	"net/url"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jardelkuhnen/odontoluna/api/internal/platform/httpx"
)

func day(s string) time.Time {
	t, err := time.Parse(dateLayout, s)
	if err != nil {
		panic(err)
	}
	return t
}

func TestCheckRange(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		from, to string
		want     error
	}{
		{"mesmo dia", "2026-10-30", "2026-10-30", nil},
		{"intervalo normal", "2026-10-01", "2026-10-31", nil},
		{"limite de 366 dias", "2026-01-01", "2027-01-01", nil},
		{"passa de 366 dias", "2026-01-01", "2027-01-02", ErrRangeTooLong},
		{"to antes de from", "2026-10-31", "2026-10-30", httpx.ValidationError(map[string]string{"to": "Deve ser igual ou posterior a from"})},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.want, checkRange(day(tt.from), day(tt.to)))
		})
	}
}

func TestAggregate(t *testing.T) {
	t.Parallel()
	from, to := day("2026-10-30"), day("2026-10-31")

	empty := aggregate(from, to, nil)
	assert.Equal(t, Received{From: from, To: to, Methods: []MethodTotals{}, Days: []DayTotals{}}, empty)

	got := aggregate(from, to, []Row{
		{Date: day("2026-10-30"), Method: "cash", ReceivedCents: 1000},
		{Date: day("2026-10-30"), Method: "pix", ReceivedCents: 5000, RefundedCents: 500},
		{Date: day("2026-10-31"), Method: "pix", ReceivedCents: 2000},
		{Date: day("2026-10-31"), Method: "credit_card", RefundedCents: 300},
	})
	assert.Equal(t, Totals{ReceivedCents: 8000, RefundedCents: 800, NetCents: 7200}, got.Totals)
	assert.Equal(t, MethodTotals{"pix", Totals{7000, 500, 6500}}, got.Methods[2])
	methods := make([]string, len(got.Methods))
	for i, m := range got.Methods {
		methods[i] = m.Method
	}
	assert.Equal(t, []string{"cash", "credit_card", "pix"}, methods, "ordenado por forma de pagamento")

	require.Len(t, got.Days, 2)
	assert.Equal(t, day("2026-10-30"), got.Days[0].Date)
	assert.Equal(t, Totals{6000, 500, 5500}, got.Days[0].Totals)
	assert.Len(t, got.Days[0].Methods, 2)
	assert.Equal(t, day("2026-10-31"), got.Days[1].Date)
	assert.Equal(t, Totals{2000, 300, 1700}, got.Days[1].Totals)
	assert.Len(t, got.Days[1].Methods, 2)
}

func TestParseRange(t *testing.T) {
	t.Parallel()
	from, to, err := parseRange(url.Values{"from": {"2026-10-01"}, "to": {"2026-10-31"}})
	require.NoError(t, err)
	assert.Equal(t, day("2026-10-01"), from)
	assert.Equal(t, day("2026-10-31"), to)

	tests := []struct {
		name string
		q    url.Values
		want map[string]string
	}{
		{"sem parâmetros", url.Values{}, map[string]string{"from": "Campo obrigatório", "to": "Campo obrigatório"}},
		{"data inválida", url.Values{"from": {"31/10/2026"}, "to": {"2026-02-30"}}, map[string]string{"from": "Data inválida", "to": "Data inválida"}},
		{"só from", url.Values{"from": {"2026-10-01"}}, map[string]string{"to": "Campo obrigatório"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			_, _, err := parseRange(tt.q)
			assert.Equal(t, httpx.ValidationError(tt.want), err)
		})
	}
}
