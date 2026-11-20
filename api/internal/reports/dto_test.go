package reports

import (
	"net/url"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/jardelkuhnen/odontoluna/api/internal/platform/httpx"
)

func TestParseMonths(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		query string
		want  int
		err   error
	}{
		{"padrão", "", 12, nil},
		{"seis", "months=6", 6, nil},
		{"não numérico", "months=abc", 0, httpx.ValidationError(map[string]string{"months": "Número inteiro inválido"})},
		{"decimal", "months=1.5", 0, httpx.ValidationError(map[string]string{"months": "Número inteiro inválido"})},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			q, _ := url.ParseQuery(tt.query)
			got, err := parseMonths(q)
			assert.Equal(t, tt.want, got)
			assert.Equal(t, tt.err, err)
		})
	}
}

func TestToMonthly(t *testing.T) {
	t.Parallel()
	got := toMonthly(aggregateMonthly(day("2026-11-20"), 2, []Row{
		row("2026-10-10", 1000, 100),
		row("2026-11-02", 500, 0),
	}))
	assert.Equal(t, monthlyResponse{
		Through: "2026-11-20",
		Months: []monthResponse{
			{Month: "2026-10", totalsResponse: totalsResponse{1000, 100, 900}},
			{Month: "2026-11", totalsResponse: totalsResponse{500, 0, 500}, Partial: true},
		},
		Comparison: comparisonResponse{Month: "2026-10", ThroughDay: 20, NetCents: 900},
	}, got)
}
