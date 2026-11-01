package visitcharges

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jardelkuhnen/odontoluna/api/internal/platform/br"
)

func TestStatusValid(t *testing.T) {
	t.Parallel()
	for _, s := range []Status{StatusOpen, StatusPaid, StatusCourtesy, StatusCancelled} {
		assert.True(t, s.valid(), s)
	}
	for _, s := range []Status{"", "pending", "OPEN"} {
		assert.False(t, s.valid(), s)
	}
}

func TestDueCents(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name                         string
		status                       Status
		amount, discount, paid, refd br.Cents
		want                         br.Cents
	}{
		{"open untouched", StatusOpen, 20000, 0, 0, 0, 20000},
		{"open with discount", StatusOpen, 20000, 5000, 0, 0, 15000},
		{"partial payment", StatusOpen, 20000, 0, 5000, 0, 15000},
		{"refund brings it back", StatusOpen, 20000, 0, 20000, 5000, 5000},
		{"fully paid", StatusPaid, 20000, 0, 20000, 0, 0},
		{"courtesy owes nothing", StatusCourtesy, 20000, 20000, 0, 0, 0},
		{"cancelled owes nothing", StatusCancelled, 20000, 0, 0, 0, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.want, dueCents(tt.status, tt.amount, tt.discount, tt.paid, tt.refd))
		})
	}
}

func TestSettledStatus(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name                         string
		amount, discount, paid, refd br.Cents
		want                         Status
	}{
		{"nothing paid", 20000, 0, 0, 0, StatusOpen},
		{"partial", 20000, 0, 19999, 0, StatusOpen},
		{"exactly paid", 20000, 0, 20000, 0, StatusPaid},
		{"paid with discount", 20000, 5000, 15000, 0, StatusPaid},
		{"refund reopens", 20000, 0, 20000, 1, StatusOpen},
		{"full refund reopens", 20000, 0, 20000, 20000, StatusOpen},
		{"full discount is courtesy", 20000, 20000, 0, 0, StatusCourtesy},
		{"almost full discount stays open", 20000, 19999, 0, 0, StatusOpen},
		{"almost full discount paid", 20000, 19999, 1, 0, StatusPaid},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.want, settledStatus(tt.amount, tt.discount, tt.paid, tt.refd))
		})
	}
}

func TestCheckDiscount(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name                         string
		amount, discount, paid, refd br.Cents
		want                         error
	}{
		{"no discount", 20000, 0, 0, 0, nil},
		{"full discount", 20000, 20000, 0, 0, nil},
		{"above amount", 20000, 20001, 0, 0, ErrDiscountAbove},
		{"leaves exactly what was paid", 20000, 5000, 15000, 0, nil},
		{"below what was paid", 20000, 5001, 15000, 0, ErrDiscountPaid},
		{"refund makes room", 20000, 20000, 15000, 15000, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.want, checkDiscount(tt.amount, tt.discount, tt.paid, tt.refd))
		})
	}
}

func TestCleanReason(t *testing.T) {
	t.Parallel()
	got, err := cleanReason("  Cortesia da dentista \n")
	require.NoError(t, err)
	assert.Equal(t, "Cortesia da dentista", got)

	for name, in := range map[string]string{"empty": "", "blank": " \t\n", "too long": strings.Repeat("a", maxReasonLength+1)} {
		_, err := cleanReason(in)
		assert.Error(t, err, name)
	}
	_, err = cleanReason(strings.Repeat("ã", maxReasonLength))
	assert.NoError(t, err, "limit counts characters, not bytes")
}

func TestDiscountReason(t *testing.T) {
	t.Parallel()
	assert.Nil(t, discountReason(0, "Lançado por engano"), "sem desconto não há motivo gravado")
	got := discountReason(5000, "Paciente fiel")
	require.NotNil(t, got)
	assert.Equal(t, "Paciente fiel", *got)
}

func TestLineAmount(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		price    int64
		quantity float64
		want     br.Cents
	}{
		{"uma unidade", 15000, 1, 15000},
		{"várias unidades", 10050, 2, 20100},
		{"quantidade fracionada arredonda ao centavo", 10001, 0.5, 5001},
		{"arredonda para baixo", 10001, 0.25, 2500},
		{"sem preço", 0, 3, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.want, lineAmount(tt.price, tt.quantity))
		})
	}
}
