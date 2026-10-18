package clinichours

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jardelkuhnen/odontoluna/api/internal/platform/httpx"
)

func hm(h, m int) time.Duration { return time.Duration(h)*time.Hour + time.Duration(m)*time.Minute }

func rg(day time.Weekday, oh, om, ch, cm int) Range {
	return Range{Weekday: day, OpensAt: hm(oh, om), ClosesAt: hm(ch, cm)}
}

func TestValidateWeek(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		in   []Range
		want map[string]string // nil = válido
	}{
		{"semana vazia", nil, nil},
		{"duas faixas no dia", []Range{rg(time.Monday, 8, 0, 12, 0), rg(time.Monday, 13, 0, 18, 0)}, nil},
		{"encostadas", []Range{rg(time.Monday, 12, 0, 13, 0), rg(time.Monday, 8, 0, 12, 0)}, nil},
		{"mesmo horário em dias diferentes", []Range{rg(time.Monday, 8, 0, 12, 0), rg(time.Tuesday, 8, 0, 12, 0), rg(time.Sunday, 8, 0, 12, 0)}, nil},
		{"um minuto", []Range{rg(time.Saturday, 8, 0, 8, 1)}, nil},
		{"fecha antes de abrir", []Range{rg(time.Monday, 8, 0, 12, 0), rg(time.Monday, 13, 0, 12, 0)},
			map[string]string{"hours[1].closes_at": "Deve ser depois da abertura"}},
		{"fecha quando abre", []Range{rg(time.Monday, 8, 0, 8, 0)},
			map[string]string{"hours[0].closes_at": "Deve ser depois da abertura"}},
		{"sobrepõe por um minuto", []Range{rg(time.Monday, 8, 0, 12, 0), rg(time.Monday, 11, 59, 13, 0)},
			map[string]string{"hours[1].opens_at": "Sobrepõe outra faixa do mesmo dia"}},
		{"aponta a que abre depois, fora da ordem do pedido", []Range{rg(time.Friday, 9, 0, 10, 0), rg(time.Friday, 8, 0, 12, 0)},
			map[string]string{"hours[0].opens_at": "Sobrepõe outra faixa do mesmo dia"}},
		{"faixa repetida", []Range{rg(time.Monday, 8, 0, 12, 0), rg(time.Monday, 8, 0, 12, 0)},
			map[string]string{"hours[1].opens_at": "Sobrepõe outra faixa do mesmo dia"}},
		{"contida numa faixa longa que não é a anterior", []Range{rg(time.Monday, 8, 0, 18, 0), rg(time.Monday, 9, 0, 10, 0), rg(time.Monday, 11, 0, 12, 0)},
			map[string]string{"hours[1].opens_at": "Sobrepõe outra faixa do mesmo dia", "hours[2].opens_at": "Sobrepõe outra faixa do mesmo dia"}},
		{"maior fechamento zera na troca de dia", []Range{rg(time.Monday, 8, 0, 18, 0), rg(time.Tuesday, 9, 0, 10, 0)}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			err := validateWeek(tt.in)
			if tt.want == nil {
				require.NoError(t, err)
				return
			}
			var e *httpx.Error
			require.ErrorAs(t, err, &e)
			assert.Equal(t, "validation_error", e.Code)
			assert.Equal(t, tt.want, e.Fields)
		})
	}
}
