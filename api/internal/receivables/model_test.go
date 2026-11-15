package receivables

import (
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jardelkuhnen/odontoluna/api/internal/payments"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/br"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/httpx"
)

func date(y int, m time.Month, d int) time.Time { return time.Date(y, m, d, 0, 0, 0, 0, time.UTC) }

func TestAllocate(t *testing.T) {
	t.Parallel()
	six := []br.Cents{45000, 45000, 45000, 45000, 45000, 45000}
	tests := []struct {
		name    string
		amounts []br.Cents
		netPaid br.Cents
		want    []br.Cents
	}{
		{"nada pago", six, 0, []br.Cents{0, 0, 0, 0, 0, 0}},
		{"quita a parcela 1", six, 45000, []br.Cents{45000, 0, 0, 0, 0, 0}},
		{"transborda para a parcela 2", six, 65000, []br.Cents{45000, 20000, 0, 0, 0, 0}},
		{"estorno devolve a parcela 2", six, 45000, []br.Cents{45000, 0, 0, 0, 0, 0}},
		{"1 centavo a menos não quita", six, 44999, []br.Cents{44999, 0, 0, 0, 0, 0}},
		{"1 centavo a mais vai para a seguinte", six, 45001, []br.Cents{45000, 1, 0, 0, 0, 0}},
		{"tudo pago", six, 270000, []br.Cents{45000, 45000, 45000, 45000, 45000, 45000}},
		{"excesso é ignorado", six, 300000, []br.Cents{45000, 45000, 45000, 45000, 45000, 45000}},
		{"valores diferentes", []br.Cents{1000, 2000, 3000}, 2500, []br.Cents{1000, 1500, 0}},
		{"líquido negativo não paga nada", six[:2], -100, []br.Cents{0, 0}},
		{"uma parcela", []br.Cents{500}, 500, []br.Cents{500}},
		{"sem parcelas", nil, 100, []br.Cents{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.want, allocate(tt.amounts, tt.netPaid))
		})
	}
}

func TestClassify(t *testing.T) {
	t.Parallel()
	today := date(2026, 11, 15)
	tests := []struct {
		name       string
		due        time.Time
		open       br.Cents
		wantStatus Status
		wantDays   int
	}{
		{"ontem", date(2026, 11, 14), 100, StatusOverdue, 1},
		{"há 3 dias", date(2026, 11, 12), 100, StatusOverdue, 3},
		{"há 45 dias, pelo virar do mês", date(2026, 10, 1), 100, StatusOverdue, 45},
		{"hoje", today, 100, StatusDueToday, 0},
		{"amanhã", date(2026, 11, 16), 100, StatusUpcoming, 1},
		{"em 3 dias", date(2026, 11, 18), 100, StatusUpcoming, 3},
		{"em 15 dias, pelo virar do mês", date(2026, 11, 30), 100, StatusUpcoming, 15},
		{"quitada vencida", date(2026, 11, 1), 0, StatusPaid, 0},
		{"quitada futura", date(2026, 12, 1), 0, StatusPaid, 0},
		{"valor em aberto de 1 centavo vencido", date(2026, 11, 14), 1, StatusOverdue, 1},
		{"valor em aberto negativo é quitado", date(2026, 11, 14), -1, StatusPaid, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			status, days := classify(tt.due, today, tt.open)
			assert.Equal(t, tt.wantStatus, status)
			assert.Equal(t, tt.wantDays, days)
		})
	}
}

func TestDateOf(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		in   time.Time
		want time.Time
	}{
		{"meio-dia UTC", time.Date(2026, 11, 15, 12, 0, 0, 0, time.UTC), date(2026, 11, 15)},
		// 02:30 UTC ainda é 23:30 do dia anterior em São Paulo (UTC-3).
		{"madrugada UTC é o dia anterior em São Paulo", time.Date(2026, 11, 15, 2, 30, 0, 0, time.UTC), date(2026, 11, 14)},
		{"03:00 UTC já é o dia em São Paulo", time.Date(2026, 11, 15, 3, 0, 0, 0, time.UTC), date(2026, 11, 15)},
		{"23:59 em São Paulo", time.Date(2026, 11, 15, 23, 59, 0, 0, br.SaoPaulo), date(2026, 11, 15)},
		{"virada do ano", time.Date(2027, 1, 1, 1, 0, 0, 0, time.UTC), date(2026, 12, 31)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.want, dateOf(tt.in))
		})
	}
}

func installments(amount br.Cents, firstDue time.Time, n int) []Installment {
	out := make([]Installment, n)
	for i := range out {
		out[i] = Installment{Number: int32(i + 1), DueDate: firstDue.AddDate(0, i, 0), AmountCents: amount}
	}
	return out
}

// Critério de aceite da JBK-129: R$ 2.700,00 em 6x de R$ 450,00.
func TestViewAcceptanceScenario(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 11, 20, 15, 0, 0, 0, br.SaoPaulo)
	list := installments(45000, date(2026, 11, 5), 6)

	tests := []struct {
		name     string
		netPaid  br.Cents
		wantPaid []br.Cents
		wantOpen []br.Cents
	}{
		{"nenhum pagamento", 0,
			[]br.Cents{0, 0, 0, 0, 0, 0}, []br.Cents{45000, 45000, 45000, 45000, 45000, 45000}},
		{"R$ 450 quita a parcela 1", 45000,
			[]br.Cents{45000, 0, 0, 0, 0, 0}, []br.Cents{0, 45000, 45000, 45000, 45000, 45000}},
		{"mais R$ 200 deixam R$ 250 na parcela 2", 65000,
			[]br.Cents{45000, 20000, 0, 0, 0, 0}, []br.Cents{0, 25000, 45000, 45000, 45000, 45000}},
		{"estorno dos R$ 200 devolve a parcela 2 a R$ 450", 45000,
			[]br.Cents{45000, 0, 0, 0, 0, 0}, []br.Cents{0, 45000, 45000, 45000, 45000, 45000}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := view(list, tt.netPaid, now)
			require.Len(t, got, 6)
			for i, v := range got {
				assert.Equal(t, tt.wantPaid[i], v.PaidCents, "paga da parcela %d", i+1)
				assert.Equal(t, tt.wantOpen[i], v.OpenCents, "em aberto da parcela %d", i+1)
				assert.Equal(t, list[i].Number, v.Number)
			}
		})
	}
}

func TestViewStatus(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 11, 15, 10, 0, 0, 0, br.SaoPaulo)
	list := []Installment{
		{Number: 1, DueDate: date(2026, 11, 10), AmountCents: 100}, // quitada
		{Number: 2, DueDate: date(2026, 11, 14), AmountCents: 100}, // ontem
		{Number: 3, DueDate: date(2026, 11, 15), AmountCents: 100}, // hoje
		{Number: 4, DueDate: date(2026, 11, 16), AmountCents: 100}, // amanhã
	}

	got := view(list, 100, now)

	wantStatus := []Status{StatusPaid, StatusOverdue, StatusDueToday, StatusUpcoming}
	wantDays := []int{0, 1, 0, 1}
	for i, v := range got {
		assert.Equal(t, wantStatus[i], v.Status, "parcela %d", i+1)
		assert.Equal(t, wantDays[i], v.Days, "parcela %d", i+1)
	}
}

// "Hoje" é a data em São Paulo, não em UTC: às 22h de São Paulo já é o dia
// seguinte em UTC.
func TestViewUsesSaoPauloDate(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 11, 15, 22, 0, 0, 0, br.SaoPaulo) // 2026-11-16 01:00 UTC
	list := []Installment{{Number: 1, DueDate: date(2026, 11, 15), AmountCents: 100}}

	got := view(list, 0, now)

	assert.Equal(t, StatusDueToday, got[0].Status)
}

func TestViewEmpty(t *testing.T) {
	t.Parallel()
	assert.Empty(t, view(nil, 500, time.Now()))
}

func input(n int32, due time.Time, amount br.Cents) InstallmentInput {
	return InstallmentInput{Number: n, DueDate: due, AmountCents: amount}
}

func TestCheckInstallments(t *testing.T) {
	t.Parallel()
	d1, d2, d3 := date(2026, 12, 5), date(2027, 1, 5), date(2027, 2, 5)
	tests := []struct {
		name       string
		in         []InstallmentInput
		total      br.Cents
		wantFields map[string]string // nil = válido
	}{
		{"válido", []InstallmentInput{input(1, d1, 1000), input(2, d2, 1000), input(3, d3, 1000)}, 3000, nil},
		{"uma parcela", []InstallmentInput{input(1, d1, 3000)}, 3000, nil},
		{"mesmo vencimento é aceito", []InstallmentInput{input(1, d1, 1500), input(2, d1, 1500)}, 3000, nil},
		{"vazio", nil, 3000, map[string]string{"installments": "Informe ao menos uma parcela"}},
		{"soma menor que o total", []InstallmentInput{input(1, d1, 1000), input(2, d2, 1000)}, 3000,
			map[string]string{"installments": "A soma das parcelas deve ser igual ao total do orçamento"}},
		{"soma maior que o total", []InstallmentInput{input(1, d1, 2000), input(2, d2, 2000)}, 3000,
			map[string]string{"installments": "A soma das parcelas deve ser igual ao total do orçamento"}},
		{"um centavo de diferença", []InstallmentInput{input(1, d1, 1500), input(2, d2, 1501)}, 3000,
			map[string]string{"installments": "A soma das parcelas deve ser igual ao total do orçamento"}},
		{"numeração não começa em 1", []InstallmentInput{input(2, d1, 1500), input(3, d2, 1500)}, 3000,
			map[string]string{"installments[0].number": "Deve ser 1", "installments[1].number": "Deve ser 2"}},
		{"numeração com salto", []InstallmentInput{input(1, d1, 1000), input(3, d2, 2000)}, 3000,
			map[string]string{"installments[1].number": "Deve ser 2"}},
		{"número repetido", []InstallmentInput{input(1, d1, 1500), input(1, d2, 1500)}, 3000,
			map[string]string{"installments[1].number": "Deve ser 2"}},
		{"vencimento vazio", []InstallmentInput{input(1, time.Time{}, 3000)}, 3000,
			map[string]string{"installments[0].due_date": "Campo obrigatório"}},
		{"vencimento vazio na segunda parcela", []InstallmentInput{input(1, d1, 1500), input(2, time.Time{}, 1500)}, 3000,
			map[string]string{"installments[1].due_date": "Campo obrigatório"}},
		{"vencimento fora de ordem", []InstallmentInput{input(1, d2, 1500), input(2, d1, 1500)}, 3000,
			map[string]string{"installments[1].due_date": "Não pode ser anterior ao vencimento da parcela anterior"}},
		{"valor zero", []InstallmentInput{input(1, d1, 3000), input(2, d2, 0)}, 3000,
			map[string]string{"installments[1].amount_cents": "Deve ser maior que zero"}},
		{"valor negativo", []InstallmentInput{input(1, d1, 4000), input(2, d2, -1000)}, 3000,
			map[string]string{"installments[1].amount_cents": "Deve ser maior que zero"}},
		{"vários erros juntos", []InstallmentInput{input(2, time.Time{}, 0)}, 3000, map[string]string{
			"installments[0].number":       "Deve ser 1",
			"installments[0].due_date":     "Campo obrigatório",
			"installments[0].amount_cents": "Deve ser maior que zero",
			"installments":                 "A soma das parcelas deve ser igual ao total do orçamento",
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			err := checkInstallments(tt.in, tt.total)
			if tt.wantFields == nil {
				assert.NoError(t, err)
				return
			}
			var he *httpx.Error
			require.True(t, errors.As(err, &he), "esperava *httpx.Error, veio %v", err)
			assert.Equal(t, 422, he.Status)
			assert.Equal(t, tt.wantFields, he.Fields)
		})
	}
}

func TestToInputs(t *testing.T) {
	t.Parallel()
	pix := "pix"
	req := replaceRequest{Installments: []installmentRequest{
		{Number: 1, DueDate: "2026-12-05", AmountCents: 1000, Method: &pix},
		{Number: 2, DueDate: "2027-01-05", AmountCents: 2000},
	}}

	got := req.toInputs()

	want := payments.MethodPix
	assert.Equal(t, []InstallmentInput{
		{Number: 1, DueDate: date(2026, 12, 5), AmountCents: 1000, Method: &want},
		{Number: 2, DueDate: date(2027, 1, 5), AmountCents: 2000},
	}, got)
}

func TestToResponses(t *testing.T) {
	t.Parallel()
	method := payments.MethodBoleto
	in := InstallmentView{
		Installment: Installment{Number: 2, DueDate: date(2026, 11, 5), AmountCents: 45000, Method: &method},
		PaidCents:   20000, OpenCents: 25000, Status: StatusOverdue, Days: 10,
	}

	got := toResponses([]InstallmentView{in})

	require.Len(t, got, 1)
	assert.Equal(t, installmentResponse{
		Number: 2, DueDate: "2026-11-05", AmountCents: 45000, Method: &method,
		PaidCents: 20000, OpenCents: 25000, Status: StatusOverdue, Days: 10,
	}, got[0])
	assert.NotNil(t, toResponses(nil), "lista vazia sai como [], nunca null")
}
