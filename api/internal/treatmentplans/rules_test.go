package treatmentplans

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"

	"github.com/jardelkuhnen/odontoluna/api/internal/appointments"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/br"
	"github.com/jardelkuhnen/odontoluna/api/internal/procedures"
	"github.com/jardelkuhnen/odontoluna/api/internal/quotes"
)

func proc(price br.Cents) procedures.Procedure {
	return procedures.Procedure{ID: uuid.New(), Data: procedures.Data{Name: "Coroa", PriceCents: price}}
}

func TestNewItem(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		d    ItemData
		bad  map[string]string
		want func(t *testing.T, it Item)
	}{
		{
			name: "fixed copies catalog price and computes total",
			d:    ItemData{Type: ItemFixed, Sessions: 3, DiscountCents: 500},
			want: func(t *testing.T, it Item) {
				assert.Equal(t, "Coroa", it.Description)
				assert.EqualValues(t, 3, it.Sessions)
				assert.Equal(t, br.Cents(15000), it.UnitPriceCents)
				assert.Equal(t, br.Cents(44500), it.TotalCents)
			},
		},
		{
			name: "description and tooth are trimmed",
			d:    ItemData{Type: ItemFixed, Sessions: 1, Description: ptr("  Coroa 16 "), Tooth: ptr(" 16 ")},
			want: func(t *testing.T, it Item) {
				assert.Equal(t, "Coroa 16", it.Description)
				assert.Equal(t, ptr("16"), it.Tooth)
			},
		},
		{name: "sessions below 1", d: ItemData{Type: ItemFixed, Sessions: 0}, bad: map[string]string{"sessions": "Deve estar entre 1 e 60"}},
		{name: "sessions above 60", d: ItemData{Type: ItemFixed, Sessions: 61}, bad: map[string]string{"sessions": "Deve estar entre 1 e 60"}},
		{
			name: "sessions at 60 is valid",
			d:    ItemData{Type: ItemFixed, Sessions: 60},
			want: func(t *testing.T, it Item) { assert.EqualValues(t, 60, it.Sessions) },
		},
		{name: "fixed with interval", d: ItemData{Type: ItemFixed, Sessions: 1, IntervalDays: 30}, bad: map[string]string{"interval_days": "Só vale para manutenção"}},
		{name: "discount above gross", d: ItemData{Type: ItemFixed, Sessions: 1, DiscountCents: 15001}, bad: map[string]string{"discount_cents": "Não pode ser maior que o valor do item"}},
		{name: "invalid tooth", d: ItemData{Type: ItemFixed, Sessions: 1, Tooth: ptr("99")}, bad: map[string]string{"tooth": "Dente inválido (notação FDI, ex.: 16)"}},
		{
			name: "maintenance keeps catalog price as first price",
			d:    ItemData{Type: ItemMaintenance, IntervalDays: 30},
			want: func(t *testing.T, it Item) {
				assert.EqualValues(t, 30, it.IntervalDays)
				assert.Equal(t, br.Cents(15000), it.CurrentPriceCents)
				assert.Zero(t, it.Sessions)
				assert.Zero(t, it.TotalCents)
			},
		},
		{name: "maintenance interval 0", d: ItemData{Type: ItemMaintenance}, bad: map[string]string{"interval_days": "Deve estar entre 1 e 365 dias"}},
		{name: "maintenance interval 366", d: ItemData{Type: ItemMaintenance, IntervalDays: 366}, bad: map[string]string{"interval_days": "Deve estar entre 1 e 365 dias"}},
		{name: "maintenance with sessions", d: ItemData{Type: ItemMaintenance, IntervalDays: 30, Sessions: 2}, bad: map[string]string{"item_type": "Manutenção não tem sessões previstas nem desconto"}},
		{name: "maintenance with discount", d: ItemData{Type: ItemMaintenance, IntervalDays: 30, DiscountCents: 1}, bad: map[string]string{"item_type": "Manutenção não tem sessões previstas nem desconto"}},
		{name: "unknown type", d: ItemData{Type: "x"}, bad: map[string]string{"item_type": "Tipo inválido"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			it, bad := newItem(proc(15000), tt.d)
			if tt.bad != nil {
				assert.Equal(t, tt.bad, bad)
				return
			}
			assert.Empty(t, bad)
			tt.want(t, it)
		})
	}
}

func TestQuoteLines(t *testing.T) {
	t.Parallel()
	fixed := Item{ID: uuid.New(), ProcedureID: uuid.New(), Type: ItemFixed, Description: "Instalação", Tooth: ptr("16"),
		Sessions: 1, UnitPriceCents: 150000, DiscountCents: 10000, TotalCents: 140000}
	maint := Item{ID: uuid.New(), ProcedureID: uuid.New(), Type: ItemMaintenance, Description: "Manutenção mensal",
		IntervalDays: 30, CurrentPriceCents: 20000}

	lines := quoteLines([]Item{fixed, maint}, nil)
	assert.Equal(t, []quotes.PlanLine{
		{PlanItemID: fixed.ID, ProcedureID: fixed.ProcedureID, Description: "Instalação", Tooth: ptr("16"),
			Quantity: 1, UnitPriceCents: 150000, DiscountCents: 10000},
		{PlanItemID: maint.ID, ProcedureID: maint.ProcedureID, Description: "Manutenção mensal: R$ 200,00 por visita",
			Quantity: 1, UnitPriceCents: 20000, Informational: true},
	}, lines)

	// Itens que já constam de orçamento aceito ficam de fora.
	only := quoteLines([]Item{fixed, maint}, map[uuid.UUID]bool{fixed.ID: true})
	assert.Len(t, only, 1)
	assert.Equal(t, maint.ID, only[0].PlanItemID)
	assert.Empty(t, quoteLines([]Item{fixed, maint}, map[uuid.UUID]bool{fixed.ID: true, maint.ID: true}))
	assert.Empty(t, quoteLines(nil, nil))
}

func TestFormatMoney(t *testing.T) {
	t.Parallel()
	tests := []struct {
		in   br.Cents
		want string
	}{
		{0, "R$ 0,00"},
		{5, "R$ 0,05"},
		{99, "R$ 0,99"},
		{20000, "R$ 200,00"},
		{100000, "R$ 1.000,00"},
		{123456789, "R$ 1.234.567,89"},
		{-1050, "-R$ 10,50"},
	}
	for _, tt := range tests {
		assert.Equal(t, tt.want, formatMoney(tt.in), tt.in)
	}
}

func TestToday(t *testing.T) {
	t.Parallel()
	// 02:30 UTC de 02/01 ainda é 01/01 em São Paulo (UTC-3).
	got := today(date(2027, 1, 2).Add(2*60*60*1e9 + 30*60*1e9))
	assert.Equal(t, date(2027, 1, 1), got)
	assert.Equal(t, date(2027, 1, 2), today(date(2027, 1, 2).Add(12*60*60*1e9)))
}

func TestSessionAppointmentError(t *testing.T) {
	t.Parallel()
	patient, other := uuid.New(), uuid.New()
	tests := []struct {
		name    string
		patient uuid.UUID
		status  appointments.Status
		want    string
	}{
		{"in treatment", patient, appointments.StatusInTreatment, ""},
		{"completed", patient, appointments.StatusCompleted, ""},
		{"another patient", other, appointments.StatusInTreatment, "A consulta é de outro paciente"},
		{"another patient wins over status", other, appointments.StatusScheduled, "A consulta é de outro paciente"},
		{"scheduled", patient, appointments.StatusScheduled, "A consulta precisa estar em atendimento ou concluída"},
		{"confirmed", patient, appointments.StatusConfirmed, "A consulta precisa estar em atendimento ou concluída"},
		{"checked in", patient, appointments.StatusCheckedIn, "A consulta precisa estar em atendimento ou concluída"},
		{"cancelled", patient, appointments.StatusCancelled, "A consulta precisa estar em atendimento ou concluída"},
		{"no show", patient, appointments.StatusNoShow, "A consulta precisa estar em atendimento ou concluída"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.want, sessionAppointmentError(patient, tt.patient, tt.status))
		})
	}
}

func TestItemCompleted(t *testing.T) {
	t.Parallel()
	assert.False(t, itemCompleted(ItemFixed, 0, 2))
	assert.False(t, itemCompleted(ItemFixed, 1, 2))
	assert.True(t, itemCompleted(ItemFixed, 2, 2))
	assert.True(t, itemCompleted(ItemFixed, 3, 2))
	assert.False(t, itemCompleted(ItemMaintenance, 100, 0), "manutenção nunca fica feita")
}

func TestPriceStartError(t *testing.T) {
	t.Parallel()
	today := date(2026, 10, 31)
	assert.Equal(t, "Não pode ser anterior a hoje", priceStartError(date(2026, 10, 30), today))
	assert.Empty(t, priceStartError(today, today))
	assert.Empty(t, priceStartError(date(2026, 11, 1), today))
}
