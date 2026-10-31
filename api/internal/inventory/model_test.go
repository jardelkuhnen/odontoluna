package inventory

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jardelkuhnen/odontoluna/api/internal/platform/httpx"
)

func TestQuantityError(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		q    float64
		want string
	}{
		{"inteira", 3, ""},
		{"fração", 2.5, ""},
		{"três casas", 0.001, ""},
		{"máximo", maxQuantity, ""},
		{"zero", 0, "Deve ser maior que zero"},
		{"negativa", -1, "Deve ser maior que zero"},
		{"quatro casas", 1.0005, "No máximo três casas decimais"},
		{"acima do máximo", maxQuantity + 1, "Valor muito alto"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.want, quantityError(tt.q))
		})
	}
}

func TestUnitValid(t *testing.T) {
	t.Parallel()
	for _, u := range []Unit{UnitUnit, UnitBox, UnitMl, UnitG, UnitPair} {
		assert.True(t, u.valid(), u)
	}
	for _, u := range []Unit{"", "kg", "UN"} {
		assert.False(t, u.valid(), u)
	}
}

func TestDataNormalize(t *testing.T) {
	t.Parallel()
	got, err := Data{Name: "  Luvas ", Unit: UnitPair, MinStock: 10.125, Active: true}.normalize()
	require.NoError(t, err)
	assert.Equal(t, "Luvas", got.Name)

	tests := []struct {
		name  string
		d     Data
		field string
	}{
		{"nome em branco", Data{Name: "  ", Unit: UnitUnit}, "name"},
		{"unidade inválida", Data{Name: "A", Unit: "kg"}, "unit"},
		{"mínimo negativo", Data{Name: "A", Unit: UnitUnit, MinStock: -1}, "min_stock"},
		{"mínimo com quatro casas", Data{Name: "A", Unit: UnitUnit, MinStock: 0.0001}, "min_stock"},
		{"mínimo acima do máximo", Data{Name: "A", Unit: UnitUnit, MinStock: maxQuantity + 1}, "min_stock"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			_, err := tt.d.normalize()
			var e *httpx.Error
			require.ErrorAs(t, err, &e)
			assert.Contains(t, e.Fields, tt.field)
		})
	}
}

func TestAdjustmentDelta(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name             string
		counted, balance float64
		want             float64
	}{
		{"sobra", 10, 7, 3},
		{"falta", 3, 10, -7},
		{"iguais", 5, 5, 0},
		{"de negativo para zero", 0, -2, 2},
		{"fração sem ruído de ponto flutuante", 0.3, 0.1, 0.2},
		{"três casas", 1.005, 0.001, 1.004},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.want, adjustmentDelta(tt.counted, tt.balance))
		})
	}
}

func TestCleanReason(t *testing.T) {
	t.Parallel()
	got, err := cleanReason("  Contagem  ")
	require.NoError(t, err)
	assert.Equal(t, "Contagem", got)
	for _, in := range []string{"", "   "} {
		_, err := cleanReason(in)
		var e *httpx.Error
		require.ErrorAs(t, err, &e)
		assert.Contains(t, e.Fields, "reason")
	}
}

func TestMergeUsages(t *testing.T) {
	t.Parallel()
	a, b := uuid.New(), uuid.New()

	got, err := mergeUsages("items", []Usage{{MaterialID: a, Quantity: 1.5}, {MaterialID: b, Quantity: 2}, {MaterialID: a, Quantity: 0.125}})
	require.NoError(t, err)
	assert.Equal(t, []Usage{{MaterialID: a, Quantity: 1.625}, {MaterialID: b, Quantity: 2}}, got)

	got, err = mergeUsages("items", nil)
	require.NoError(t, err)
	assert.Empty(t, got)

	_, err = mergeUsages("materials", []Usage{{MaterialID: a, Quantity: 1}, {MaterialID: b, Quantity: 0}, {MaterialID: a, Quantity: 1.2345}})
	var e *httpx.Error
	require.ErrorAs(t, err, &e)
	assert.Equal(t, map[string]string{
		"materials[1].quantity": "Deve ser maior que zero",
		"materials[2].quantity": "No máximo três casas decimais",
	}, e.Fields)
}

func TestMovementFor(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		quantity float64
		reverse  bool
		kind     Kind
		want     float64
	}{
		{"baixa", 2, false, KindConsumption, -2},
		{"estorno", 2, true, KindConsumptionReversal, 2},
		{"fração", 0.5, false, KindConsumption, -0.5},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			kind, qty := movementFor(tt.quantity, tt.reverse)
			assert.Equal(t, tt.kind, kind)
			assert.Equal(t, tt.want, qty)
		})
	}
}
