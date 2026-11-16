package receivables

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/jardelkuhnen/odontoluna/api/internal/payments"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/br"
)

func TestReais(t *testing.T) {
	t.Parallel()
	tests := []struct {
		in   br.Cents
		want string
	}{
		{0, "0,00"}, {5, "0,05"}, {100, "1,00"}, {45000, "450,00"}, {1234567, "12345,67"}, {-1050, "-10,50"},
	}
	for _, tt := range tests {
		assert.Equal(t, tt.want, reais(tt.in), tt.in)
	}
}

func TestStatusLabel(t *testing.T) {
	t.Parallel()
	tests := []struct {
		status Status
		days   int
		want   string
	}{
		{StatusOverdue, 3, "Vencida há 3 dias"},
		{StatusOverdue, 1, "Vencida há 1 dia"},
		{StatusDueToday, 0, "Vence hoje"},
		{StatusUpcoming, 3, "Em 3 dias"},
		{StatusUpcoming, 1, "Em 1 dia"},
		{StatusPaid, 0, "Recebida"},
		{Status("x"), 0, ""},
	}
	for _, tt := range tests {
		assert.Equal(t, tt.want, statusLabel(tt.status, tt.days), tt.want)
	}
}

func TestCSVText(t *testing.T) {
	t.Parallel()
	tests := []struct{ in, want string }{
		{"", ""}, {"Maria", "Maria"}, {"=SOMA(A1)", "'=SOMA(A1)"}, {"+55", "'+55"}, {"-1", "'-1"},
		{"@x", "'@x"}, {"\tx", "'\tx"}, {"\rx", "'\rx"}, {"a=b", "a=b"},
	}
	for _, tt := range tests {
		assert.Equal(t, tt.want, csvText(tt.in), tt.in)
	}
}

func TestOriginLabel(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		row  Row
		want string
	}{
		{"parcela", Row{Kind: KindInstallment, Origin: Origin{QuoteNumber: ptr(int32(42)), InstallmentNumber: ptr(int32(2)), InstallmentCount: ptr(int32(6))}},
			"Orçamento #0042 · parcela 2 de 6"},
		{"saldo", Row{Kind: KindQuoteBalance, Origin: Origin{QuoteNumber: ptr(int32(7))}}, "Orçamento #0007 · saldo"},
		{"manutenção de plano", Row{Kind: KindVisitCharge, Origin: Origin{PlanNumber: ptr(int32(12)), ProcedureName: ptr("Manutenção ortodôntica")}},
			"Manutenção ortodôntica · Plano #0012"},
		{"consulta avulsa", Row{Kind: KindVisitCharge, Origin: Origin{ProcedureName: ptr("Limpeza")}}, "Limpeza · consulta avulsa"},
	}
	for _, tt := range tests {
		assert.Equal(t, tt.want, originLabel(tt.row), tt.name)
	}
}

func TestMethodLabel(t *testing.T) {
	t.Parallel()
	card, pix := payments.MethodCreditCard, payments.MethodPix
	tests := []struct {
		name string
		row  Row
		want string
	}{
		{"sem forma", Row{}, "—"},
		{"pix", Row{Method: &pix}, "PIX"},
		{"crédito parcelado", Row{Method: &card, Installments: ptr(int32(3))}, "Cartão de crédito · 3x"},
		{"crédito sem parcelas", Row{Method: &card}, "Cartão de crédito"},
	}
	for _, tt := range tests {
		assert.Equal(t, tt.want, methodLabel(tt.row), tt.name)
	}
	for m, label := range map[payments.Method]string{
		payments.MethodCash: "Dinheiro", payments.MethodDebitCard: "Cartão de débito",
		payments.MethodBoleto: "Boleto", payments.MethodBankTransfer: "Transferência",
	} {
		assert.Equal(t, label, methodLabel(Row{Method: &m}))
	}
}

func TestCSVRecords(t *testing.T) {
	t.Parallel()
	boleto := payments.MethodBoleto
	rows := []Row{
		{Kind: KindInstallment, PatientName: "=Maria", Origin: Origin{QuoteNumber: ptr(int32(42)), InstallmentNumber: ptr(int32(2)), InstallmentCount: ptr(int32(6))},
			DueDate: date(2026, 11, 5), AmountCents: 45000, OpenCents: 25000, Method: &boleto, Status: StatusOverdue, Days: 10},
		{Kind: KindQuoteBalance, PatientName: "João", Origin: Origin{QuoteNumber: ptr(int32(7))},
			DueDate: date(2026, 10, 1), PaidOn: date(2026, 11, 3), AmountCents: 270000, Status: StatusPaid},
	}

	got := csvRecords(rows)

	assert.Equal(t, [][]string{
		{"Paciente", "Origem", "Vencimento", "Valor (R$)", "Forma", "Situação", "Recebimento"},
		{"'=Maria", "Orçamento #0042 · parcela 2 de 6", "05/11/2026", "250,00", "Boleto", "Vencida há 10 dias", ""},
		{"João", "Orçamento #0007 · saldo", "01/10/2026", "2700,00", "—", "Recebida", "03/11/2026"},
	}, got)
	assert.Len(t, csvRecords(nil), 1, "só o cabeçalho")
}
