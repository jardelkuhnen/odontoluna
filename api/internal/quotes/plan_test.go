package quotes

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jardelkuhnen/odontoluna/api/internal/platform/br"
)

func TestTotalsSkipsInformationalItems(t *testing.T) {
	t.Parallel()
	items := []Item{
		{TotalCents: 140000},
		{TotalCents: 30000},
		{TotalCents: 20000, Informational: true},
	}
	subtotal, total, err := totals(items, 10000)
	require.NoError(t, err)
	assert.Equal(t, br.Cents(170000), subtotal)
	assert.Equal(t, br.Cents(160000), total)

	// O desconto é conferido contra o subtotal sem a linha informativa.
	_, _, err = totals([]Item{{TotalCents: 100}, {TotalCents: 50000, Informational: true}}, 101)
	assert.Error(t, err)
}

func TestPlanItems(t *testing.T) {
	t.Parallel()
	fixedID, maintID := uuid.New(), uuid.New()
	items, err := planItems([]PlanLine{
		{PlanItemID: fixedID, Description: "Instalação", Quantity: 2, UnitPriceCents: 1000, DiscountCents: 500},
		// A linha informativa vale uma unidade e ignora desconto e quantidade.
		{PlanItemID: maintID, Description: "Manutenção", Quantity: 7, UnitPriceCents: 20000, DiscountCents: 99, Informational: true},
	})
	require.NoError(t, err)
	require.Len(t, items, 2)
	assert.Equal(t, br.Cents(1500), items[0].TotalCents)
	assert.False(t, items[0].Informational)
	assert.Equal(t, &fixedID, items[0].PlanItemID)
	assert.EqualValues(t, 1, items[1].Quantity)
	assert.Equal(t, br.Cents(0), items[1].DiscountCents)
	assert.Equal(t, br.Cents(20000), items[1].TotalCents)
	assert.True(t, items[1].Informational)

	_, err = planItems([]PlanLine{{Quantity: 1, UnitPriceCents: 100, DiscountCents: 101}})
	assert.Error(t, err)
	items, err = planItems(nil)
	require.NoError(t, err)
	assert.Empty(t, items)
}
