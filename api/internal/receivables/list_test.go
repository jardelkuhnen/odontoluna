package receivables

import (
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jardelkuhnen/odontoluna/api/internal/payments"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/br"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/httpx"
)

// now15 é 15/11/2026 10:00 em São Paulo (13:00 UTC).
var now15 = time.Date(2026, 11, 15, 13, 0, 0, 0, time.UTC)

func ptr[T any](v T) *T { return &v }

func uid(n byte) uuid.UUID { return uuid.UUID{15: n} }

// row é uma linha pronta: vencimento em offset dias a partir de 15/11 e o
// valor em aberto (0 = quitada), de valor total amount.
func row(n byte, offset int, amount, open br.Cents) Row {
	due := date(2026, 11, 15).AddDate(0, 0, offset)
	status, days := classify(due, date(2026, 11, 15), open)
	r := Row{DueDate: due, AmountCents: amount, OpenCents: open, Status: status, Days: days, id: uid(n), PatientName: "P"}
	if open == 0 {
		r.PaidOn = due // sem outra data, a conta quitada foi paga no vencimento
	}
	return r
}

// paidOn devolve a linha quitada com a data do pagamento que a quitou.
func paidOn(r Row, d time.Time) Row {
	r.PaidOn = d
	return r
}

func TestNewFilter(t *testing.T) {
	t.Parallel()
	dentist := uuid.New()
	tests := []struct {
		name                    string
		status, due, dentist, q string
		want                    Filter
		wantFields              map[string]string
	}{
		{"padrões", "", "", "", "", Filter{Status: FilterOpen, Due: Due30Days}, nil},
		{"tudo informado", "all", "7d", dentist.String(), "  maria  ", Filter{Status: FilterAll, Due: Due7Days, DentistID: &dentist, Q: "maria"}, nil},
		{"vencidas", "overdue", "month", "", "", Filter{Status: FilterOverdue, Due: DueMonth}, nil},
		{"recebidas e tudo", "paid", "all", "", "", Filter{Status: FilterPaid, Due: DueAll}, nil},
		{"situação inválida", "late", "", "", "", Filter{}, map[string]string{"status": "Situação inválida"}},
		{"vencimento inválido", "", "90d", "", "", Filter{}, map[string]string{"due": "Vencimento inválido"}},
		{"dentista inválido", "", "", "x", "", Filter{}, map[string]string{"dentist_id": "Dentista inválido"}},
		{"vários erros", "late", "90d", "x", "", Filter{}, map[string]string{
			"status": "Situação inválida", "due": "Vencimento inválido", "dentist_id": "Dentista inválido"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := newFilter(tt.status, tt.due, tt.dentist, tt.q)
			if tt.wantFields != nil {
				var apiErr *httpx.Error
				require.ErrorAs(t, err, &apiErr)
				assert.Equal(t, tt.wantFields, apiErr.Fields)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestSearch(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name        string
		q           string
		wantPattern string
		wantNumber  *int32
	}{
		{"vazia", "", "", nil},
		{"nome", "maria silva", "%maria%silva%", nil},
		{"número", "42", "%42%", ptr(int32(42))},
		{"número com cerquilha e zeros", "#0042", "%#0042%", ptr(int32(42))},
		{"curinga é escapado", "100%_a", `%100\%\_a%`, nil},
		{"zero não é número de orçamento", "0", "%0%", nil},
		{"número grande demais", "99999999999", "%99999999999%", nil},
		{"misto não é número", "42a", "%42a%", nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			pattern, number := Filter{Q: tt.q}.search()
			assert.Equal(t, tt.wantPattern, pattern)
			assert.Equal(t, tt.wantNumber, number)
		})
	}
}

func TestMonthBounds(t *testing.T) {
	t.Parallel()
	start, end := monthBounds(date(2026, 11, 15))
	assert.Equal(t, date(2026, 11, 1), start)
	assert.Equal(t, date(2026, 12, 1), end)
	start, end = monthBounds(date(2026, 12, 31))
	assert.Equal(t, date(2026, 12, 1), start)
	assert.Equal(t, date(2027, 1, 1), end)
}

func TestInMonth(t *testing.T) {
	t.Parallel()
	start, end := date(2026, 11, 1), date(2026, 12, 1)
	tests := []struct {
		d    time.Time
		want bool
	}{
		{date(2026, 10, 31), false},
		{date(2026, 11, 1), true},
		{date(2026, 11, 30), true},
		{date(2026, 12, 1), false},
	}
	for _, tt := range tests {
		assert.Equal(t, tt.want, inMonth(tt.d, start, end), tt.d)
	}
}

func TestDueLimit(t *testing.T) {
	t.Parallel()
	today := date(2026, 11, 15)
	tests := []struct {
		due  string
		want *time.Time
	}{
		{Due7Days, ptr(date(2026, 11, 22))},
		{Due30Days, ptr(date(2026, 12, 15))},
		{DueMonth, ptr(date(2026, 11, 30))},
		{DueAll, nil},
	}
	for _, tt := range tests {
		assert.Equal(t, tt.want, dueLimit(tt.due, today), tt.due)
	}
}

func TestFilterMatches(t *testing.T) {
	t.Parallel()
	today := date(2026, 11, 15)
	overdue := row(1, -3, 100, 100)
	dueToday := row(2, 0, 100, 100)
	in7 := row(3, 7, 100, 100)
	in8 := row(4, 8, 100, 100)
	in30 := row(5, 30, 100, 100)
	in31 := row(6, 31, 100, 100)
	paidInMonth := row(7, -5, 100, 0)    // 10/11
	paidLastMonth := row(8, -20, 100, 0) // 26/10
	paidNextMonth := row(9, 20, 100, 0)  // 05/12 (quitada adiantada)
	lastOfMonth := row(10, 15, 100, 100) // 30/11
	firstOfNext := row(11, 16, 100, 100) // 01/12

	tests := []struct {
		name   string
		status string
		due    string
		r      Row
		want   bool
	}{
		{"aberto: vencida", FilterOpen, Due7Days, overdue, true},
		{"aberto: hoje", FilterOpen, Due7Days, dueToday, true},
		{"aberto 7d: em 7 dias entra", FilterOpen, Due7Days, in7, true},
		{"aberto 7d: em 8 dias fica fora", FilterOpen, Due7Days, in8, false},
		{"aberto 30d: em 30 dias entra", FilterOpen, Due30Days, in30, true},
		{"aberto 30d: em 31 dias fica fora", FilterOpen, Due30Days, in31, false},
		{"aberto mês: 30/11 entra", FilterOpen, DueMonth, lastOfMonth, true},
		{"aberto mês: 01/12 fica fora", FilterOpen, DueMonth, firstOfNext, false},
		{"aberto tudo: 31 dias entra", FilterOpen, DueAll, in31, true},
		{"aberto não mostra quitada", FilterOpen, DueAll, paidInMonth, false},
		{"vencidas: vencida", FilterOverdue, DueAll, overdue, true},
		{"vencidas não mostra hoje", FilterOverdue, DueAll, dueToday, false},
		{"vencidas não mostra a vencer", FilterOverdue, DueAll, in7, false},
		{"vencidas não mostra quitada", FilterOverdue, DueAll, paidInMonth, false},
		{"quitadas: do mês", FilterPaid, Due7Days, paidInMonth, true},
		{"quitadas: mês passado fica fora", FilterPaid, DueAll, paidLastMonth, false},
		{"quitadas: mês seguinte fica fora", FilterPaid, DueAll, paidNextMonth, false},
		{"quitadas não mostra vencida", FilterPaid, DueAll, overdue, false},
		{"quitadas não mostra hoje", FilterPaid, DueAll, dueToday, false},
		{"quitadas não mostra a vencer", FilterPaid, DueAll, in7, false},
		{"todas: vencida ignora ?due=", FilterAll, Due7Days, row(12, -200, 100, 100), true},
		{"todas: hoje", FilterAll, Due7Days, dueToday, true},
		{"todas: a vencer respeita ?due=", FilterAll, Due7Days, in8, false},
		{"todas: quitada do mês", FilterAll, Due7Days, paidInMonth, true},
		{"todas: quitada de outro mês fica fora", FilterAll, DueAll, paidLastMonth, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.want, Filter{Status: tt.status, Due: tt.due}.matches(tt.r, today))
		})
	}
}

func TestSelectRowsOrdersGroupsAndKeepsInput(t *testing.T) {
	t.Parallel()
	newer := row(1, -2, 100, 100)
	older := row(2, -40, 100, 100)
	today := row(3, 0, 100, 100)
	soon := row(4, 2, 100, 100)
	later := row(5, 9, 100, 100)
	paidOld := row(6, -9, 100, 0)
	paidNew := row(7, -1, 100, 0)
	in := []Row{later, paidOld, soon, newer, paidNew, today, older}

	got := selectRows(in, Filter{Status: FilterAll, Due: DueAll}, now15)

	var ids []uuid.UUID
	for _, r := range got {
		ids = append(ids, r.id)
	}
	// vencidas (a mais antiga primeiro), hoje, a vencer (a mais próxima
	// primeiro), quitadas (a mais recente primeiro)
	assert.Equal(t, []uuid.UUID{uid(2), uid(1), uid(3), uid(4), uid(5), uid(7), uid(6)}, ids)
	assert.Equal(t, uid(5), in[0].id, "a entrada não é reordenada")
	assert.Len(t, in, 7)
}

func TestSelectRowsTieBreak(t *testing.T) {
	t.Parallel()
	b := row(1, -1, 100, 100)
	b.PatientName = "Bruno"
	a := row(2, -1, 100, 100)
	a.PatientName = "Ana"
	c := row(3, -1, 100, 100)
	c.PatientName = "Ana"

	got := selectRows([]Row{b, c, a}, Filter{Status: FilterOpen, Due: DueAll}, now15)

	assert.Equal(t, []uuid.UUID{uid(2), uid(3), uid(1)}, []uuid.UUID{got[0].id, got[1].id, got[2].id})
}

func TestSelectRowsUsesTodayInSaoPaulo(t *testing.T) {
	t.Parallel()
	// 16/11 01:00 UTC ainda é 15/11 22:00 em São Paulo
	late := time.Date(2026, 11, 16, 1, 0, 0, 0, time.UTC)
	got := selectRows([]Row{row(1, 0, 100, 100)}, Filter{Status: FilterOpen, Due: DueAll}, late)
	require.Len(t, got, 1)
}

func TestPageOf(t *testing.T) {
	t.Parallel()
	rows := []Row{{id: uid(1)}, {id: uid(2)}, {id: uid(3)}, {id: uid(4)}, {id: uid(5)}}
	tests := []struct {
		name string
		page httpx.Pagination
		want []byte
	}{
		{"primeira", httpx.Pagination{Page: 1, PageSize: 2}, []byte{1, 2}},
		{"segunda", httpx.Pagination{Page: 2, PageSize: 2}, []byte{3, 4}},
		{"última parcial", httpx.Pagination{Page: 3, PageSize: 2}, []byte{5}},
		{"além do fim", httpx.Pagination{Page: 4, PageSize: 2}, nil},
		{"tudo numa página", httpx.Pagination{Page: 1, PageSize: 100}, []byte{1, 2, 3, 4, 5}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var got []byte
			for _, r := range pageOf(rows, tt.page) {
				got = append(got, r.id[15])
			}
			assert.Equal(t, tt.want, got)
		})
	}
	assert.Empty(t, pageOf(nil, httpx.Pagination{Page: 1, PageSize: 20}))
}

func TestRowValue(t *testing.T) {
	t.Parallel()
	assert.Equal(t, br.Cents(25000), row(1, 3, 45000, 25000).Value(), "em aberto: o que falta")
	assert.Equal(t, br.Cents(45000), row(2, -3, 45000, 0).Value(), "quitada: o total")
}

func TestGroupTotals(t *testing.T) {
	t.Parallel()
	rows := []Row{
		row(1, -2, 45000, 45000), row(2, -30, 45000, 20000),
		row(3, 0, 10000, 10000),
		row(4, 3, 45000, 45000), row(5, 4, 30000, 30000), row(6, 5, 1000, 1000),
		row(7, -4, 50000, 0),
	}

	got := groupTotals(rows)

	assert.Equal(t, Groups{
		Overdue:  GroupTotal{Count: 2, TotalCents: 65000},
		DueToday: GroupTotal{Count: 1, TotalCents: 10000},
		Upcoming: GroupTotal{Count: 3, TotalCents: 76000},
		Paid:     GroupTotal{Count: 1, TotalCents: 50000},
	}, got)
	assert.Equal(t, Groups{}, groupTotals(nil))
}

func TestIndicators(t *testing.T) {
	t.Parallel()
	rows := []Row{
		row(1, -2, 10000, 10000),      // 13/11 vencida
		row(2, -20, 20000, 20000),     // 26/10 vencida, fora do mês
		row(3, 0, 40000, 40000),       // hoje
		row(4, 1, 80000, 80000),       // amanhã
		row(5, 7, 160000, 160000),     // 22/11, último dia da semana
		row(6, 8, 320000, 320000),     // 23/11, fora da semana
		row(7, -5, 640000, 0),         // 10/11 quitada
		row(8, 2, 1280000, 780000),    // 17/11 com 500.000 já pagos
		row(9, -25, 2560000, 0),       // 21/10 quitada, fora do mês
		row(10, 16, 5120000, 5120000), // 01/12, fora do mês
	}

	got := indicators(rows, 1140000, now15)

	assert.Equal(t, Indicators{
		OverdueCount:       2,
		OverdueCents:       30000,
		OverduePatients:    1, // as linhas do helper são do mesmo paciente
		DueTodayCount:      1,
		DueTodayCents:      40000,
		DueTodayPatients:   1,
		NextWeekCount:      3,
		NextWeekCents:      80000 + 160000 + 780000,
		NextWeekPatients:   1,
		ReceivedMonthCents: 640000 + 500000,
		PlannedMonthCents:  10000 + 40000 + 80000 + 160000 + 320000 + 640000 + 1280000,
		ReceivedPercent:    int((int64(640000+500000)*100 + 2530000/2) / 2530000),
	}, got)
	assert.Equal(t, Indicators{}, indicators(nil, 0, now15))
}

// forPatient devolve a linha do paciente n.
func forPatient(r Row, n byte) Row {
	r.PatientID = uid(100 + n)
	return r
}

func TestIndicatorsCountsAndDistinctPatients(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		rows []Row
		want [6]int64 // vencidas, hoje e próximos 7 dias: contas e pacientes
	}{
		{"sem linhas", nil, [6]int64{}},
		{"uma conta de cada", []Row{
			forPatient(row(1, -1, 100, 100), 1), forPatient(row(2, 0, 100, 100), 2), forPatient(row(3, 1, 100, 100), 3),
		}, [6]int64{1, 1, 1, 1, 1, 1}},
		{"paciente repetido conta uma vez", []Row{
			forPatient(row(1, -1, 100, 100), 1), forPatient(row(2, -30, 100, 100), 1), forPatient(row(3, -2, 100, 100), 2),
			forPatient(row(4, 0, 100, 100), 1), forPatient(row(5, 0, 100, 100), 1),
			forPatient(row(6, 2, 100, 100), 3), forPatient(row(7, 3, 100, 100), 3), forPatient(row(8, 4, 100, 100), 4),
		}, [6]int64{3, 2, 2, 1, 3, 2}},
		{"o mesmo paciente em indicadores diferentes conta em cada um", []Row{
			forPatient(row(1, -1, 100, 100), 1), forPatient(row(2, 0, 100, 100), 1), forPatient(row(3, 5, 100, 100), 1),
		}, [6]int64{1, 1, 1, 1, 1, 1}},
		{"limite dos 7 dias: dia 7 entra, dia 8 não", []Row{
			forPatient(row(1, 7, 100, 100), 1), forPatient(row(2, 8, 100, 100), 2),
		}, [6]int64{0, 0, 0, 0, 1, 1}},
		{"vence hoje não entra nos próximos 7 dias nem nos vencidos", []Row{
			forPatient(row(1, 0, 100, 100), 1),
		}, [6]int64{0, 0, 1, 1, 0, 0}},
		{"vencida ontem", []Row{forPatient(row(1, -1, 100, 100), 1)}, [6]int64{1, 1, 0, 0, 0, 0}},
		{"quitadas e fora de alcance não contam", []Row{
			forPatient(row(1, -3, 100, 0), 1), forPatient(row(2, 0, 100, 0), 2), forPatient(row(3, 3, 100, 0), 3),
			forPatient(row(4, 30, 100, 100), 4),
		}, [6]int64{}},
		{"parcela parcialmente paga conta como uma conta em aberto", []Row{
			forPatient(row(1, 2, 100, 40), 1),
		}, [6]int64{0, 0, 0, 0, 1, 1}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := indicators(tt.rows, 0, now15)
			assert.Equal(t, tt.want, [6]int64{
				got.OverdueCount, got.OverduePatients, got.DueTodayCount, got.DueTodayPatients,
				got.NextWeekCount, got.NextWeekPatients,
			})
		})
	}
}

func TestPercentOf(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name        string
		part, whole br.Cents
		want        int
	}{
		{"nada previsto", 0, 0, 0},
		{"previsto negativo", 10, -5, 0},
		{"nada recebido", 0, 100, 0},
		{"metade", 50, 100, 50},
		{"tudo", 100, 100, 100},
		{"arredonda para cima", 2, 3, 67},
		{"arredonda para baixo", 1, 3, 33},
		{"meio ponto sobe", 1, 8, 13},
		{"valores grandes", 1_500_000_00, 3_000_000_00, 50},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.want, percentOf(tt.part, tt.whole))
		})
	}
}

func TestBandOf(t *testing.T) {
	t.Parallel()
	tests := []struct {
		days int
		want Band
	}{
		{1, Band1to30}, {30, Band1to30},
		{31, Band31to60}, {60, Band31to60},
		{61, Band61to90}, {90, Band61to90},
		{91, BandOver90}, {400, BandOver90},
	}
	for _, tt := range tests {
		assert.Equal(t, tt.want, bandOf(tt.days), tt.days)
	}
}

func TestAging(t *testing.T) {
	t.Parallel()
	rows := []Row{
		row(1, -1, 100, 100), row(2, -30, 200, 150),
		row(3, -31, 400, 400), row(4, -60, 800, 800),
		row(5, -61, 1600, 1600), row(6, -90, 3200, 3200),
		row(7, -91, 6400, 6400), row(8, -500, 12800, 12800),
		row(9, 0, 99, 99), row(10, 5, 99, 99), row(11, -50, 99, 0),
	}

	got := aging(rows)

	assert.Equal(t, []AgeBucket{
		{Band1to30, 2, 250},
		{Band31to60, 2, 1200},
		{Band61to90, 2, 4800},
		{BandOver90, 2, 19200},
	}, got)
	assert.Equal(t, []AgeBucket{{Band1to30, 0, 0}, {Band31to60, 0, 0}, {Band61to90, 0, 0}, {BandOver90, 0, 0}}, aging(nil))
}

func TestLastPayment(t *testing.T) {
	t.Parallel()
	assert.Nil(t, lastPayment("", nil))
	assert.Equal(t, &LastPayment{Method: payments.MethodPix}, lastPayment("pix", nil))
	assert.Equal(t, &LastPayment{Method: payments.MethodCreditCard, Installments: ptr(int32(3))}, lastPayment("credit_card", ptr(int32(3))))
}

func TestWithMethod(t *testing.T) {
	t.Parallel()
	boleto := payments.MethodBoleto
	card := &LastPayment{Method: payments.MethodCreditCard, Installments: ptr(int32(3))}
	pix := &LastPayment{Method: payments.MethodPix, Installments: ptr(int32(2))}
	tests := []struct {
		name         string
		status       Status
		planned      *payments.Method
		last         *LastPayment
		wantMethod   *payments.Method
		wantInstalls *int32
	}{
		{"em aberto usa a prevista", StatusOverdue, &boleto, card, &boleto, nil},
		{"em aberto sem prevista", StatusUpcoming, nil, nil, nil, nil},
		{"quitada usa o último pagamento", StatusPaid, &boleto, pix, ptr(payments.MethodPix), nil},
		{"quitada no crédito traz as parcelas", StatusPaid, &boleto, card, ptr(payments.MethodCreditCard), ptr(int32(3))},
		{"quitada sem pagamento cai na prevista", StatusPaid, &boleto, nil, &boleto, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := withMethod(Row{Status: tt.status}, tt.planned, tt.last)
			assert.Equal(t, tt.wantMethod, got.Method)
			assert.Equal(t, tt.wantInstalls, got.Installments)
		})
	}
}

func TestBuildRowsInstallments(t *testing.T) {
	t.Parallel()
	quote := uid(1)
	boleto := payments.MethodBoleto
	var list []Installment
	for i := int32(1); i <= 6; i++ {
		list = append(list, Installment{ID: uid(byte(10 + i)), QuoteID: quote, Number: i, AmountCents: 45000, Method: &boleto,
			DueDate: date(2026, 11, 15).AddDate(0, 0, int(30*(i-2)))})
	}
	list[0].DueDate = date(2026, 11, 12)
	q := QuoteSource{
		QuoteID: quote, PatientID: uid(2), PatientName: "Fernanda", Number: 42, TotalCents: 270000,
		NetPaidCents: 65000, Last: &LastPayment{Method: payments.MethodPix}, Installments: list,
	}

	rows := buildRows([]QuoteSource{q}, nil, now15)

	require.Len(t, rows, 6)
	first := rows[0]
	assert.Equal(t, KindInstallment, first.Kind)
	assert.Equal(t, &quote, first.QuoteID)
	assert.Nil(t, first.VisitChargeID)
	assert.Equal(t, uid(2), first.PatientID)
	assert.Equal(t, "Fernanda", first.PatientName)
	assert.Equal(t, Origin{QuoteNumber: ptr(int32(42)), InstallmentNumber: ptr(int32(1)), InstallmentCount: ptr(int32(6))}, first.Origin)
	assert.Equal(t, StatusPaid, first.Status)
	assert.Equal(t, br.Cents(45000), first.AmountCents)
	assert.Equal(t, br.Cents(0), first.OpenCents)
	assert.Equal(t, ptr(payments.MethodPix), first.Method, "quitada: forma do último pagamento")
	assert.Equal(t, uid(11), first.id)

	second := rows[1]
	assert.Equal(t, int32(2), *second.Origin.InstallmentNumber)
	assert.Equal(t, StatusDueToday, second.Status)
	assert.Equal(t, br.Cents(25000), second.OpenCents, "R$ 650 pagos: a parcela 2 tem R$ 250 em aberto")
	assert.Equal(t, &boleto, second.Method, "em aberto: forma prevista")

	assert.Equal(t, StatusUpcoming, rows[2].Status)
	assert.Equal(t, 30, rows[2].Days)
}

func TestBuildRowsQuoteBalance(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name       string
		netPaid    br.Cents
		acceptedOn time.Time
		wantStatus Status
		wantDays   int
		wantOpen   br.Cents
	}{
		{"aceito ontem, nada pago", 0, date(2026, 11, 14), StatusOverdue, 1, 270000},
		{"aceito hoje", 0, date(2026, 11, 15), StatusDueToday, 0, 270000},
		{"pago em parte", 100000, date(2026, 11, 15), StatusDueToday, 0, 170000},
		{"quitado", 270000, date(2026, 11, 3), StatusPaid, 0, 0},
		{"pago a mais não fica negativo", 280000, date(2026, 11, 3), StatusPaid, 0, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			q := QuoteSource{QuoteID: uid(1), PatientID: uid(2), PatientName: "Ana", Number: 7, TotalCents: 270000,
				NetPaidCents: tt.netPaid, AcceptedOn: tt.acceptedOn, Last: &LastPayment{Method: payments.MethodCash}}

			rows := buildRows([]QuoteSource{q}, nil, now15)

			require.Len(t, rows, 1)
			r := rows[0]
			assert.Equal(t, KindQuoteBalance, r.Kind)
			assert.Equal(t, Origin{QuoteNumber: ptr(int32(7))}, r.Origin)
			assert.Equal(t, tt.acceptedOn, r.DueDate)
			assert.Equal(t, br.Cents(270000), r.AmountCents)
			assert.Equal(t, tt.wantOpen, r.OpenCents)
			assert.Equal(t, tt.wantStatus, r.Status)
			assert.Equal(t, tt.wantDays, r.Days)
			assert.Equal(t, uid(1), r.id)
			if tt.wantStatus == StatusPaid {
				assert.Equal(t, ptr(payments.MethodCash), r.Method)
			} else {
				assert.Nil(t, r.Method, "sem forma prevista")
			}
		})
	}
}

func TestBuildRowsVisitCharge(t *testing.T) {
	t.Parallel()
	card := &LastPayment{Method: payments.MethodCreditCard, Installments: ptr(int32(3))}
	tests := []struct {
		name       string
		date       time.Time
		netPaid    br.Cents
		plan       *int32
		wantStatus Status
		wantOpen   br.Cents
		wantMethod *payments.Method
	}{
		{"em aberto hoje, de plano", date(2026, 11, 15), 5000, ptr(int32(12)), StatusDueToday, 15000, nil},
		{"em aberto, avulsa", date(2026, 11, 10), 0, nil, StatusOverdue, 20000, nil},
		{"paga", date(2026, 11, 10), 20000, ptr(int32(12)), StatusPaid, 0, ptr(payments.MethodCreditCard)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			c := ChargeSource{ID: uid(9), PatientID: uid(2), PatientName: "Ana", PlanNumber: tt.plan,
				ProcedureName: "Manutenção ortodôntica", ChargeDate: tt.date, AmountCents: 20000, NetPaidCents: tt.netPaid, Last: card}

			rows := buildRows(nil, []ChargeSource{c}, now15)

			require.Len(t, rows, 1)
			r := rows[0]
			assert.Equal(t, KindVisitCharge, r.Kind)
			assert.Equal(t, ptr(uid(9)), r.VisitChargeID)
			assert.Nil(t, r.QuoteID)
			assert.Equal(t, Origin{PlanNumber: tt.plan, ProcedureName: ptr("Manutenção ortodôntica")}, r.Origin)
			assert.Equal(t, tt.date, r.DueDate)
			assert.Equal(t, br.Cents(20000), r.AmountCents)
			assert.Equal(t, tt.wantOpen, r.OpenCents)
			assert.Equal(t, tt.wantStatus, r.Status)
			assert.Equal(t, tt.wantMethod, r.Method)
			if tt.wantStatus == StatusPaid {
				assert.Equal(t, ptr(int32(3)), r.Installments)
			}
		})
	}
}

func TestBuildRowsKeepsAllOrigins(t *testing.T) {
	t.Parallel()
	quotes := []QuoteSource{
		{QuoteID: uid(1), TotalCents: 100, AcceptedOn: date(2026, 11, 15)},
		{QuoteID: uid(2), Installments: []Installment{{ID: uid(3), Number: 1, AmountCents: 100, DueDate: date(2026, 11, 15)}}},
	}
	charges := []ChargeSource{{ID: uid(4), AmountCents: 100, ChargeDate: date(2026, 11, 15)}}

	rows := buildRows(quotes, charges, now15)

	require.Len(t, rows, 3)
	assert.Equal(t, []Kind{KindQuoteBalance, KindInstallment, KindVisitCharge}, []Kind{rows[0].Kind, rows[1].Kind, rows[2].Kind})
	assert.Empty(t, buildRows(nil, nil, now15))
}

// tied é uma linha de orçamento (quote > 0) ou de cobrança de visita
// (quote == 0) para os testes de desempate. installment > 0 vira parcela
// "installment de 6"; sem ele, é o saldo do orçamento.
func tied(n byte, offset int, open br.Cents, name string, quote, installment int32) Row {
	r := row(n, offset, 100, open)
	r.PatientName = name
	switch {
	case quote == 0:
		r.Kind = KindVisitCharge
	case installment == 0:
		r.Kind = KindQuoteBalance
		r.Origin = Origin{QuoteNumber: ptr(quote)}
	default:
		r.Kind = KindInstallment
		r.Origin = Origin{QuoteNumber: ptr(quote), InstallmentNumber: ptr(installment), InstallmentCount: ptr(int32(6))}
	}
	return r
}

func TestSelectRowsTieBreakOrder(t *testing.T) {
	t.Parallel()
	// Ids invertidos de propósito: o id só pode decidir quando todo o resto
	// empata, então um id que contraria a ordem esperada denuncia o desempate
	// que faltar.
	tests := []struct {
		name string
		rows []Row // na ordem esperada
	}{
		{"parcelas do mesmo orçamento e dia saem na ordem do número", []Row{
			tied(9, -1, 100, "Ana", 5, 1), tied(8, -1, 100, "Ana", 5, 2), tied(7, -1, 100, "Ana", 5, 3), tied(6, -1, 100, "Ana", 5, 10),
		}},
		{"orçamento de número menor antes, mesmo paciente e dia", []Row{
			tied(9, 3, 100, "Ana", 4, 6), tied(8, 3, 100, "Ana", 7, 1),
		}},
		{"paciente em ordem alfabética antes do orçamento", []Row{
			tied(9, 0, 100, "Ana", 9, 1), tied(8, 0, 100, "Bruno", 1, 1),
		}},
		{"vencimento manda antes do paciente", []Row{
			tied(9, -5, 100, "Zeca", 9, 1), tied(8, -2, 100, "Ana", 1, 1),
		}},
		{"saldo do orçamento e cobrança de visita no mesmo dia: orçamento primeiro", []Row{
			tied(9, 2, 100, "Ana", 5, 0), tied(8, 2, 100, "Ana", 0, 0),
		}},
		{"tudo igual: o id decide", []Row{
			tied(1, 2, 100, "Ana", 0, 0), tied(2, 2, 100, "Ana", 0, 0), tied(3, 2, 100, "Ana", 0, 0),
		}},
		{"quitadas: vencimento mais recente primeiro, empate segue a regra comum", []Row{
			tied(9, -1, 0, "Ana", 5, 1), tied(8, -1, 0, "Ana", 5, 2), tied(7, -1, 0, "Bruno", 1, 1), tied(6, -3, 0, "Ana", 5, 3),
		}},
		{"os grupos mantêm a ordem acima do desempate", []Row{
			tied(9, -2, 100, "Zeca", 9, 9), tied(8, 0, 100, "Ana", 1, 1), tied(7, 4, 100, "Ana", 1, 2), tied(6, -1, 0, "Ana", 1, 3),
		}},
	}
	f := Filter{Status: FilterAll, Due: DueAll}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			want := ids(tt.rows)
			// todas as ordens de entrada dão a mesma saída
			permute(tt.rows, func(in []Row) {
				assert.Equal(t, want, ids(selectRows(in, f, now15)), "entrada %v", ids(in))
			})
		})
	}
}

func TestCompareRows(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		a, b Row
		want int
	}{
		{"grupo antes da data", tied(1, 3, 100, "Zeca", 9, 9), tied(2, -9, 0, "Ana", 1, 1), -1},
		{"data menor primeiro", tied(1, 1, 100, "Zeca", 9, 9), tied(2, 2, 100, "Ana", 1, 1), -1},
		{"quitada: data maior primeiro", tied(1, -1, 0, "Zeca", 9, 9), tied(2, -2, 0, "Ana", 1, 1), -1},
		{"nome", tied(1, 1, 100, "Ana", 9, 9), tied(2, 1, 100, "Bia", 1, 1), -1},
		{"orçamento", tied(2, 1, 100, "Ana", 1, 9), tied(1, 1, 100, "Ana", 2, 1), -1},
		{"orçamento sem número vai depois", tied(1, 1, 100, "Ana", 0, 0), tied(2, 1, 100, "Ana", 3, 1), 1},
		{"orçamento com número vai antes", tied(2, 1, 100, "Ana", 3, 1), tied(1, 1, 100, "Ana", 0, 0), -1},
		{"parcela", tied(2, 1, 100, "Ana", 1, 2), tied(1, 1, 100, "Ana", 1, 3), -1},
		{"sem parcela vem antes", tied(2, 1, 100, "Ana", 1, 0), tied(1, 1, 100, "Ana", 1, 1), -1},
		{"com parcela vem depois", tied(1, 1, 100, "Ana", 1, 1), tied(2, 1, 100, "Ana", 1, 0), 1},
		{"id", tied(1, 1, 100, "Ana", 1, 1), tied(2, 1, 100, "Ana", 1, 1), -1},
		{"igual", tied(1, 1, 100, "Ana", 1, 1), tied(1, 1, 100, "Ana", 1, 1), 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.want, compareRows(tt.a, tt.b))
			assert.Equal(t, -tt.want, compareRows(tt.b, tt.a), "simétrica")
		})
	}
}

func ids(rows []Row) []uuid.UUID {
	out := make([]uuid.UUID, len(rows))
	for i, r := range rows {
		out[i] = r.id
	}
	return out
}

// permute chama fn com cada permutação de rows (Heap); rows não é alterado.
func permute(rows []Row, fn func([]Row)) {
	a := slices.Clone(rows)
	var gen func(k int)
	gen = func(k int) {
		if k <= 1 {
			fn(slices.Clone(a))
			return
		}
		for i := 0; i < k; i++ {
			gen(k - 1)
			if k%2 == 0 {
				a[i], a[k-1] = a[k-1], a[i]
			} else {
				a[0], a[k-1] = a[k-1], a[0]
			}
		}
	}
	gen(len(a))
}

// d é a data sem hora (UTC 00:00) de dia/mês de 2026.
func d(day int, month time.Month) time.Time { return date(2026, month, day) }

func TestSettledOn(t *testing.T) {
	t.Parallel()
	pay := func(day int, month time.Month, cents br.Cents) Entry {
		return Entry{PaidAt: d(day, month), Cents: cents}
	}
	tests := []struct {
		name      string
		ledger    []Entry
		threshold br.Cents
		want      time.Time
		wantOK    bool
	}{
		{"sem lançamentos", nil, 100, time.Time{}, false},
		{"pagamento parcial não quita", []Entry{pay(5, 11, 99)}, 100, time.Time{}, false},
		{"um pagamento que quita", []Entry{pay(5, 11, 100)}, 100, d(5, 11), true},
		{"pagamento maior que a conta", []Entry{pay(5, 11, 250)}, 100, d(5, 11), true},
		{"quitada pelo segundo pagamento", []Entry{pay(20, 10, 60), pay(5, 11, 40)}, 100, d(5, 11), true},
		{"o primeiro já cobre: o segundo não muda a data", []Entry{pay(20, 10, 100), pay(5, 11, 50)}, 100, d(20, 10), true},
		{"estorno reabre", []Entry{pay(20, 10, 100), pay(5, 11, -30)}, 100, time.Time{}, false},
		{"estorno que não reabre mantém a data", []Entry{pay(20, 10, 150), pay(5, 11, -50)}, 100, d(20, 10), true},
		{"estorno e novo pagamento: vale o que quitou de novo", []Entry{pay(20, 10, 100), pay(25, 10, -30), pay(5, 11, 30)}, 100, d(5, 11), true},
		{"quitada na virada do mês", []Entry{pay(31, 10, 70), pay(1, 11, 30)}, 100, d(1, 11), true},
		{"limite exato: o líquido igual ao valor quita", []Entry{pay(1, 11, 40), pay(2, 11, 60)}, 100, d(2, 11), true},
		{"limite exato: um centavo a menos não quita", []Entry{pay(1, 11, 40), pay(2, 11, 59)}, 100, time.Time{}, false},
		{"valor zero não tem pagamento que quite", nil, 0, time.Time{}, false},
		{"valor zero com lançamento também não: vale o vencimento", []Entry{pay(5, 11, 10)}, 0, time.Time{}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, ok := settledOn(tt.ledger, tt.threshold)
			assert.Equal(t, tt.wantOK, ok)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestBuildRowsInstallmentsPaidOn(t *testing.T) {
	t.Parallel()
	quote := uid(1)
	var list []Installment
	for i := int32(1); i <= 3; i++ {
		list = append(list, Installment{ID: uid(byte(10 + i)), QuoteID: quote, Number: i, AmountCents: 100,
			DueDate: d(int(5*i), 9)}) // 05/09, 10/09, 15/09: todas vencidas há meses
	}
	// 100 em 20/10 quita a parcela 1; 150 em 05/11 quita a 2; a 3 fica em aberto (250 líquidos).
	q := QuoteSource{QuoteID: quote, PatientID: uid(2), PatientName: "A", Number: 7, TotalCents: 300, NetPaidCents: 250,
		Installments: list, Ledger: []Entry{{PaidAt: d(20, 10), Cents: 100}, {PaidAt: d(5, 11), Cents: 150}}}

	rows := buildRows([]QuoteSource{q}, nil, now15)

	require.Len(t, rows, 3)
	assert.Equal(t, StatusPaid, rows[0].Status)
	assert.Equal(t, d(20, 10), rows[0].PaidOn, "parcela 1: quitada em outubro")
	assert.Equal(t, StatusPaid, rows[1].Status)
	assert.Equal(t, d(5, 11), rows[1].PaidOn, "parcela 2: de setembro, quitada em novembro")
	assert.Equal(t, StatusOverdue, rows[2].Status)
	assert.True(t, rows[2].PaidOn.IsZero(), "em aberto não tem data de pagamento")
}

func TestBuildRowsInstallmentReopenedByRefundHasNoPaidOn(t *testing.T) {
	t.Parallel()
	quote := uid(1)
	list := []Installment{{ID: uid(11), QuoteID: quote, Number: 1, AmountCents: 100, DueDate: d(5, 10)}}
	q := QuoteSource{QuoteID: quote, TotalCents: 100, NetPaidCents: 70, Installments: list,
		Ledger: []Entry{{PaidAt: d(6, 11), Cents: 100}, {PaidAt: d(9, 11), Cents: -30}}}

	rows := buildRows([]QuoteSource{q}, nil, now15)

	require.Len(t, rows, 1)
	assert.Equal(t, StatusOverdue, rows[0].Status)
	assert.True(t, rows[0].PaidOn.IsZero())
}

func TestBuildRowsBalanceAndChargePaidOn(t *testing.T) {
	t.Parallel()
	q := QuoteSource{QuoteID: uid(1), PatientID: uid(2), Number: 3, TotalCents: 200, NetPaidCents: 200, AcceptedOn: d(2, 10),
		Ledger: []Entry{{PaidAt: d(3, 10), Cents: 120}, {PaidAt: d(14, 11), Cents: 80}}}
	c := ChargeSource{ID: uid(5), PatientID: uid(6), ChargeDate: d(8, 10), AmountCents: 50, NetPaidCents: 50,
		Ledger: []Entry{{PaidAt: d(9, 11), Cents: 50}}}
	free := ChargeSource{ID: uid(7), PatientID: uid(6), ChargeDate: d(12, 11), AmountCents: 0}

	rows := buildRows([]QuoteSource{q}, []ChargeSource{c, free}, now15)

	require.Len(t, rows, 3)
	assert.Equal(t, d(14, 11), rows[0].PaidOn, "saldo de outubro quitado em novembro")
	assert.Equal(t, d(9, 11), rows[1].PaidOn, "cobrança de outubro paga em novembro")
	assert.Equal(t, StatusPaid, rows[2].Status)
	assert.Equal(t, d(12, 11), rows[2].PaidOn, "sem lançamento (cobrança zerada), vale o vencimento")
}

func TestFilterMatchesPaidUsesPaymentMonth(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		today time.Time
		due   time.Time
		paid  time.Time
		want  bool
	}{
		{"vencida em outubro, quitada em novembro", d(15, 11), d(20, 10), d(15, 11), true},
		{"vencida e quitada em novembro", d(15, 11), d(3, 11), d(10, 11), true},
		{"vence em novembro, paga em outubro (adiantada)", d(15, 11), d(20, 11), d(28, 10), false},
		{"vencida e quitada em outubro", d(15, 11), d(2, 10), d(9, 10), false},
		{"paga em dezembro (data futura)", d(15, 11), d(10, 11), d(1, 12), false},
		{"pago no último dia do mês", d(15, 11), d(1, 10), d(30, 11), true},
		{"pago no primeiro dia do mês", d(15, 11), d(1, 10), d(1, 11), true},
		{"pago na véspera do mês", d(15, 11), d(1, 11), d(31, 10), false},
		{"virada de ano: dezembro", d(15, 12), d(1, 11), d(2, 12), true},
		{"virada de ano: janeiro de 2027", date(2027, 1, 5), d(1, 12), date(2027, 1, 4), true},
		{"virada de ano: dezembro não entra em janeiro", date(2027, 1, 5), d(1, 12), d(31, 12), false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			r := Row{Status: StatusPaid, DueDate: tt.due, PaidOn: tt.paid}
			assert.Equal(t, tt.want, Filter{Status: FilterPaid, Due: DueAll}.matches(r, tt.today))
			assert.Equal(t, tt.want, Filter{Status: FilterAll, Due: DueAll}.matches(r, tt.today))
			assert.False(t, Filter{Status: FilterOpen, Due: DueAll}.matches(r, tt.today))
		})
	}
}

// 01/12 01:00 UTC ainda é 30/11 22:00 em São Paulo: o mês corrente é novembro.
func TestSelectRowsPaidMonthFollowsSaoPaulo(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 1, 1, 0, 0, 0, time.UTC)
	nov30 := paidOn(row(1, -20, 100, 0), d(30, 11))
	dec1 := paidOn(row(2, -20, 100, 0), d(1, 12))

	got := selectRows([]Row{nov30, dec1}, Filter{Status: FilterPaid, Due: DueAll}, now)

	require.Len(t, got, 1)
	assert.Equal(t, uid(1), got[0].id)
}

func TestSelectRowsOrdersPaidByPaymentDateDesc(t *testing.T) {
	t.Parallel()
	// vencimentos na ordem inversa dos pagamentos: manda a data do pagamento
	latePaidLast := paidOn(row(1, -40, 100, 0), d(12, 11))
	earlyPaidFirst := paidOn(row(2, -2, 100, 0), d(3, 11))
	sameDayNewerDue := paidOn(row(3, -30, 100, 0), d(12, 11))

	got := selectRows([]Row{earlyPaidFirst, latePaidLast, sameDayNewerDue}, Filter{Status: FilterPaid, Due: DueAll}, now15)

	// 12/11 primeiro; no mesmo dia, o vencimento mais recente; 03/11 por último
	assert.Equal(t, []uuid.UUID{uid(3), uid(1), uid(2)}, ids(got))
}

func TestIndicatorsReceivedComesFromLedgerNotFromDueDate(t *testing.T) {
	t.Parallel()
	rows := []Row{
		row(1, -30, 1000, 0),  // vencida em outubro, quitada: não entra no previsto
		row(2, 3, 2000, 2000), // vence em novembro
		row(3, -5, 3000, 0),   // vence em novembro, quitada
	}

	got := indicators(rows, 4500, now15)

	assert.Equal(t, br.Cents(4500), got.ReceivedMonthCents, "vem do livro, não da soma das linhas")
	assert.Equal(t, br.Cents(5000), got.PlannedMonthCents, "previsto: só vencimentos do mês")
	assert.Equal(t, 90, got.ReceivedPercent)
}

func TestIndicatorsReceivedAbovePlannedAndNet(t *testing.T) {
	t.Parallel()
	rows := []Row{row(1, 3, 1000, 1000)}
	tests := []struct {
		name     string
		received br.Cents
		want     int
	}{
		{"recebido passa do previsto: sem teto na API", 2500, 250},
		{"líquido negativo (só estornos): 0%", -300, 0},
		{"nada recebido", 0, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := indicators(rows, tt.received, now15)
			assert.Equal(t, tt.received, got.ReceivedMonthCents)
			assert.Equal(t, tt.want, got.ReceivedPercent)
		})
	}
}
