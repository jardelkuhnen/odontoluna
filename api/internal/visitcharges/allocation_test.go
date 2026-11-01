package visitcharges

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestHundredths(t *testing.T) {
	t.Parallel()
	tests := []struct {
		q    float64
		want int64
	}{{1, 100}, {2.5, 250}, {0.1, 10}, {0.29, 29}, {1.005, 100}, {0, 0}}
	for _, tt := range tests {
		assert.Equal(t, tt.want, hundredths(tt.q), tt.q)
	}
	assert.Equal(t, 1.25, fromHundredths(125))
}

func TestAllocate(t *testing.T) {
	t.Parallel()
	proc, other := uuid.New(), uuid.New()
	item := func(number int32, p uuid.UUID, h int64) balance {
		return balance{QuoteItemID: uuid.New(), QuoteID: uuid.New(), ProcedureID: p, QuoteNumber: number, Hundredths: h}
	}
	covered := func(p piece) bool { return p.QuoteItemID != nil }

	t.Run("saldo cobre a linha inteira", func(t *testing.T) {
		t.Parallel()
		got := allocate([]line{{ProcedureID: proc, Hundredths: 100}}, []balance{item(1, proc, 300)})
		require.Len(t, got[0], 1)
		assert.True(t, covered(got[0][0]))
		assert.EqualValues(t, 100, got[0][0].Hundredths)
	})
	t.Run("excedente sobra a cobrar", func(t *testing.T) {
		t.Parallel()
		got := allocate([]line{{ProcedureID: proc, Hundredths: 300}}, []balance{item(1, proc, 100)})
		require.Len(t, got[0], 2)
		assert.True(t, covered(got[0][0]))
		assert.EqualValues(t, 100, got[0][0].Hundredths)
		assert.False(t, covered(got[0][1]))
		assert.EqualValues(t, 200, got[0][1].Hundredths)
	})
	t.Run("consome do orçamento mais antigo ao mais novo", func(t *testing.T) {
		t.Parallel()
		old, recent := item(3, proc, 100), item(7, proc, 100)
		got := allocate([]line{{ProcedureID: proc, Hundredths: 150}}, []balance{old, recent})
		require.Len(t, got[0], 2)
		assert.Equal(t, int32(3), got[0][0].QuoteNumber)
		assert.EqualValues(t, 100, got[0][0].Hundredths)
		assert.Equal(t, int32(7), got[0][1].QuoteNumber)
		assert.EqualValues(t, 50, got[0][1].Hundredths)
	})
	t.Run("o saldo é compartilhado entre as linhas", func(t *testing.T) {
		t.Parallel()
		got := allocate([]line{{ProcedureID: proc, Hundredths: 100}, {ProcedureID: proc, Hundredths: 100}}, []balance{item(1, proc, 100)})
		assert.True(t, covered(got[0][0]))
		require.Len(t, got[1], 1)
		assert.False(t, covered(got[1][0]), "a segunda linha já não tem saldo")
	})
	t.Run("só o mesmo procedimento cobre", func(t *testing.T) {
		t.Parallel()
		got := allocate([]line{{ProcedureID: proc, Hundredths: 100}}, []balance{item(1, other, 500)})
		require.Len(t, got[0], 1)
		assert.False(t, covered(got[0][0]))
	})
	t.Run("saldo esgotado ou vazio não cobre", func(t *testing.T) {
		t.Parallel()
		got := allocate([]line{{ProcedureID: proc, Hundredths: 100}}, []balance{item(1, proc, 0)})
		assert.False(t, covered(got[0][0]))
		assert.Empty(t, allocate(nil, nil))
	})
	t.Run("não altera os saldos recebidos", func(t *testing.T) {
		t.Parallel()
		b := []balance{item(1, proc, 100)}
		allocate([]line{{ProcedureID: proc, Hundredths: 100}}, b)
		assert.EqualValues(t, 100, b[0].Hundredths)
	})
}
