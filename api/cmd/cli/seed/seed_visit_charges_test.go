package seed

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/jardelkuhnen/odontoluna/api/internal/platform/br"
	"github.com/jardelkuhnen/odontoluna/api/internal/treatmentplans"
)

func TestPriceForSession(t *testing.T) {
	t.Parallel()
	prices := []treatmentplans.Price{{PriceCents: 20000}, {PriceCents: 22000}}
	tests := []struct {
		name string
		item treatmentplans.Item
		want br.Cents
	}{
		{"vigente na data", treatmentplans.Item{CurrentPriceCents: 22000, Prices: prices}, 22000},
		{"antes do primeiro preço usa o mais antigo", treatmentplans.Item{Prices: prices}, 20000},
		{"sem preço algum", treatmentplans.Item{}, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.want, priceForSession(tt.item))
		})
	}
}
