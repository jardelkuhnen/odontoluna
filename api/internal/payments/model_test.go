package payments

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jardelkuhnen/odontoluna/api/internal/platform/br"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/httpx"
)

func ptr[T any](v T) *T { return &v }

func TestNewBalance(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name                  string
		total, paid, refunded br.Cents
		wantDue               br.Cents
	}{
		{"nada pago", 10000, 0, 0, 10000},
		{"pago parcial", 10000, 4000, 0, 6000},
		{"quitado", 10000, 10000, 0, 0},
		{"estorno devolve ao saldo", 10000, 10000, 3000, 3000},
		{"estorno de pagamento parcial", 10000, 4000, 1000, 7000},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			b := newBalance(tt.total, tt.paid, tt.refunded)
			assert.Equal(t, tt.wantDue, b.DueCents)
			assert.Equal(t, tt.total, b.TotalCents)
			assert.Equal(t, tt.paid, b.PaidCents)
			assert.Equal(t, tt.refunded, b.RefundedCents)
		})
	}
}

func TestCheckInstallments(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		method  Method
		in      *int32
		want    *int32
		wantErr string // campo com erro; vazio = sem erro
	}{
		{"pix sem parcelas", MethodPix, nil, nil, ""},
		{"pix com parcelas", MethodPix, ptr(int32(2)), nil, "installments"},
		{"débito com parcelas", MethodDebitCard, ptr(int32(1)), nil, "installments"},
		{"crédito sem parcelas vale 1", MethodCreditCard, nil, ptr(int32(1)), ""},
		{"crédito em 12x", MethodCreditCard, ptr(int32(12)), ptr(int32(12)), ""},
		{"crédito em 24x", MethodCreditCard, ptr(int32(24)), ptr(int32(24)), ""},
		{"crédito em 25x", MethodCreditCard, ptr(int32(25)), nil, "installments"},
		{"crédito em 0x", MethodCreditCard, ptr(int32(0)), nil, "installments"},
		{"forma inválida", Method("cheque"), nil, nil, "method"},
		{"forma vazia", Method(""), nil, nil, "method"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := checkInstallments(tt.method, tt.in)
			if tt.wantErr != "" {
				var he *httpx.Error
				require.ErrorAs(t, err, &he)
				assert.Contains(t, he.Fields, tt.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestCheckPayment(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name        string
		amount, due br.Cents
		want        error
	}{
		{"menor que o saldo", 999, 1000, nil},
		{"igual ao saldo", 1000, 1000, nil},
		{"acima do saldo", 1001, 1000, ErrExceedsDue},
		{"orçamento quitado", 1, 0, ErrExceedsDue},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.want, checkPayment(tt.amount, tt.due))
		})
	}
}

func TestCheckRefund(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name                   string
		amount, paid, refunded br.Cents
		want                   error
	}{
		{"parcial", 3000, 10000, 0, nil},
		{"total", 10000, 10000, 0, nil},
		{"acima do pago", 10001, 10000, 0, ErrExceedsPaid},
		{"segundo estorno cabe", 7000, 10000, 3000, nil},
		{"segundo estorno passa", 7001, 10000, 3000, ErrExceedsPaid},
		{"já todo estornado", 1, 10000, 10000, ErrExceedsPaid},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.want, checkRefund(tt.amount, tt.paid, tt.refunded))
		})
	}
}

func TestCleanReason(t *testing.T) {
	t.Parallel()
	long := make([]rune, maxReasonLength+1)
	for i := range long {
		long[i] = 'é'
	}
	ok := long[:maxReasonLength]
	tests := []struct {
		name, in, want string
		wantErr        bool
	}{
		{"texto", "cobrança em duplicidade", "cobrança em duplicidade", false},
		{"tira espaços", "  erro  ", "erro", false},
		{"vazio", "", "", true},
		{"só espaços", "  \t ", "", true},
		{"no limite", string(ok), string(ok), false},
		{"acima do limite", string(long), "", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := cleanReason(tt.in)
			if tt.wantErr {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestToday(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		now  time.Time
		want string
	}{
		{"meio-dia UTC", time.Date(2026, 10, 31, 12, 0, 0, 0, time.UTC), "2026-10-31"},
		{"01h UTC ainda é ontem em SP", time.Date(2026, 11, 1, 1, 0, 0, 0, time.UTC), "2026-10-31"},
		{"03h UTC já é hoje em SP", time.Date(2026, 11, 1, 3, 0, 0, 0, time.UTC), "2026-11-01"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := today(tt.now)
			assert.Equal(t, tt.want, got.Format(dateLayout))
			assert.Equal(t, time.UTC, got.Location())
		})
	}
}

func TestMethodValid(t *testing.T) {
	t.Parallel()
	for _, m := range methods {
		assert.True(t, m.valid(), m)
	}
	assert.False(t, Method("").valid())
	assert.False(t, Method("PIX").valid())
}

func TestCheckTarget(t *testing.T) {
	t.Parallel()
	id := uuid.New()
	tests := []struct {
		name          string
		quote, charge *uuid.UUID
		ok            bool
	}{
		{"quote only", &id, nil, true},
		{"charge only", nil, &id, true},
		{"both", &id, &id, false},
		{"neither", nil, nil, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if tt.ok {
				assert.NoError(t, checkTarget(tt.quote, tt.charge))
			} else {
				assert.Error(t, checkTarget(tt.quote, tt.charge))
			}
		})
	}
}
