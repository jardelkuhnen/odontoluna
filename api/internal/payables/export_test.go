package payables

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"

	"github.com/jardelkuhnen/odontoluna/api/internal/platform/br"
)

func brCents(n int64) br.Cents { return br.Cents(n) }

func newUUID(n byte) uuid.UUID { return uuid.UUID{15: n} }

func TestReais(t *testing.T) {
	t.Parallel()
	tests := []struct {
		in   br.Cents
		want string
	}{
		{0, "0,00"}, {5, "0,05"}, {99, "0,99"}, {100, "1,00"}, {45000, "450,00"},
		{123456, "1234,56"}, {1234567, "12345,67"}, {-250, "-2,50"},
	}
	for _, tt := range tests {
		assert.Equal(t, tt.want, reais(tt.in), "%d", tt.in)
	}
}

func TestStatusLabel(t *testing.T) {
	t.Parallel()
	tests := []struct {
		status string
		days   int
		want   string
	}{
		{StatusOverdue, 1, "Vencida há 1 dia"},
		{StatusOverdue, 3, "Vencida há 3 dias"},
		{StatusDueToday, 0, "Vence hoje"},
		{StatusUpcoming, 1, "Em 1 dia"},
		{StatusUpcoming, 12, "Em 12 dias"},
		{StatusPaid, 0, "Paga"},
		{"", 0, ""},
	}
	for _, tt := range tests {
		assert.Equal(t, tt.want, statusLabel(tt.status, tt.days))
	}
}

func TestCSVText(t *testing.T) {
	t.Parallel()
	tests := []struct{ in, want string }{
		{"", ""}, {"Aluguel", "Aluguel"}, {"=SOMA(A1)", "'=SOMA(A1)"}, {"+55", "'+55"},
		{"-1", "'-1"}, {"@cmd", "'@cmd"}, {"\tx", "'\tx"}, {"\rx", "'\rx"}, {"a=b", "a=b"},
	}
	for _, tt := range tests {
		assert.Equal(t, tt.want, csvText(tt.in), tt.in)
	}
}

func TestCSVRecords(t *testing.T) {
	t.Parallel()
	paid := date(2026, 11, 10)
	ps := []Payable{
		{
			Description: "Aluguel", Supplier: "Imobiliária", Category: CategoryRent, AmountCents: 350000,
			DueDate: date(2026, 11, 5), Method: MethodBoleto, Status: StatusOverdue, Days: 10, Notes: "=1+1",
		},
		{
			Description: "Luz", Category: CategoryUtilities, AmountCents: 18990,
			DueDate: date(2026, 11, 20), Status: StatusPaid, PaidAt: &paid,
		},
	}
	got := csvRecords(ps)
	assert.Equal(t, [][]string{
		csvHeader,
		{"Aluguel", "Imobiliária", "Aluguel", "05/11/2026", "3500,00", "Boleto", "Vencida há 10 dias", "", "'=1+1"},
		{"Luz", "", "Contas de consumo", "20/11/2026", "189,90", "", "Paga", "10/11/2026", ""},
	}, got)
	assert.Equal(t, [][]string{csvHeader}, csvRecords(nil))
}

func TestToResponse(t *testing.T) {
	t.Parallel()
	paid := date(2026, 11, 10)
	r := toResponse(Payable{
		Description: "Aluguel", AmountCents: 100, DueDate: date(2026, 11, 5), PaidAt: &paid,
		Attachment: &Attachment{Name: "a.pdf", ContentType: TypePDF, SizeBytes: 9, Confirmed: true},
	})
	assert.Nil(t, r.Supplier)
	assert.Nil(t, r.Method)
	assert.Nil(t, r.Notes)
	assert.Equal(t, "2026-11-05", r.DueDate)
	assert.Equal(t, "2026-11-10", *r.PaidAt)
	assert.Equal(t, &attachmentResponse{Name: "a.pdf", ContentType: TypePDF, SizeBytes: 9}, r.Attachment)

	pending := toResponse(Payable{Attachment: &Attachment{Name: "a.pdf", Confirmed: false}})
	assert.Nil(t, pending.Attachment, "anexo pendente não aparece")
	assert.Nil(t, pending.PaidAt)

	s := "x"
	assert.Equal(t, &s, toResponse(Payable{Supplier: "x"}).Supplier)
}

func TestRequestsToDomain(t *testing.T) {
	t.Parallel()
	f := createRequest{
		Description: "Luz", Category: "utilities", AmountCents: 1500, DueDate: "2026-11-20", Recurrence: "monthly",
	}.toFields()
	assert.Equal(t, Fields{
		Description: "Luz", Category: "utilities", AmountCents: 1500, DueDate: date(2026, 11, 20), Recurrence: "monthly",
	}, f)

	assert.Equal(t, Patch{}, updateRequest{}.toPatch())
	amount, due := int64(700), "2026-12-01"
	p := updateRequest{AmountCents: &amount, DueDate: &due}.toPatch()
	assert.Equal(t, brCents(700), *p.AmountCents)
	assert.Equal(t, date(2026, 12, 1), *p.DueDate)
}

func TestToSummary(t *testing.T) {
	t.Parallel()
	r := toSummary(Summary{
		Indicators: Indicators{
			OverdueCount: 2, OverdueCents: 10, DueTodayCents: 20, NextWeekCents: 30, PaidMonthCents: 40, PlannedMonthCents: 50,
		},
		Groups: Groups{
			Overdue: GroupTotal{1, 11}, DueToday: GroupTotal{2, 22}, Upcoming: GroupTotal{3, 33}, Paid: GroupTotal{4, 44},
		},
		ByCategory: []CategoryTotal{{CategoryRent, 30}, {CategoryLab, 20}},
	})
	assert.Equal(t, summaryResponse{
		OverdueCount: 2, OverdueCents: 10, DueTodayCents: 20, Next7DaysCents: 30, PaidMonthCents: 40, PlannedMonthCents: 50,
		Groups: groupsResponse{
			Overdue: groupResponse{1, 11}, DueToday: groupResponse{2, 22}, Upcoming: groupResponse{3, 33}, Paid: groupResponse{4, 44},
		},
		ByCategory: []categoryResponse{{"rent", 30}, {"lab", 20}},
	}, r)
	assert.Equal(t, int64(10), (Groups{Overdue: GroupTotal{Count: 1}, DueToday: GroupTotal{Count: 2}, Upcoming: GroupTotal{Count: 3}, Paid: GroupTotal{Count: 4}}).count())
	assert.Empty(t, toSummary(Summary{}).ByCategory)
	assert.NotNil(t, toSummary(Summary{}).ByCategory)
}
