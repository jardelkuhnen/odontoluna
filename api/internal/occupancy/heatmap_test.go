package occupancy

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jardelkuhnen/odontoluna/api/internal/platform/br"
)

// cellOf procura a célula de um dia da semana e hora.
func cellOf(hm Heatmap, wd time.Weekday, hour int) (HeatCell, bool) {
	for _, c := range hm.Cells {
		if c.Weekday == wd && c.Hour == hour {
			return c, true
		}
	}
	return HeatCell{}, false
}

func TestComputeHeatmapWindow(t *testing.T) {
	t.Parallel()
	// Domingo 22/11: a semana atual (16/11) não entra; as 4 anteriores, inteiras, entram.
	got := computeHeatmap(date(sunday), 4, br.SaoPaulo, clinicWeek(), []Room{roomA}, nil)
	assert.Equal(t, date("2026-10-19"), got.From)
	assert.Equal(t, date("2026-11-15"), got.To)
	assert.Equal(t, 4, got.Weeks)

	// Numa segunda a semana atual ainda não tem nenhum dia fechado.
	mon := computeHeatmap(date("2026-11-16"), 1, br.SaoPaulo, clinicWeek(), []Room{roomA}, nil)
	assert.Equal(t, date("2026-11-09"), mon.From)
	assert.Equal(t, date("2026-11-15"), mon.To)
}

func TestComputeHeatmapCapacity(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		hours []HourRange
		rooms []Room
		weeks int
		check func(t *testing.T, hm Heatmap)
	}{
		{"sem horário de funcionamento", nil, []Room{roomA}, 2, func(t *testing.T, hm Heatmap) { assert.Empty(t, hm.Cells) }},
		{"sem salas", clinicWeek(), nil, 2, func(t *testing.T, hm Heatmap) { assert.Empty(t, hm.Cells) }},
		{"uma hora cheia por semana", []HourRange{{time.Monday, h(8, 0), h(9, 0)}}, []Room{roomA}, 3, func(t *testing.T, hm Heatmap) {
			require.Len(t, hm.Cells, 1)
			assert.Equal(t, HeatCell{Weekday: time.Monday, Hour: 8, CapacityMinutes: 3 * 60}, hm.Cells[0])
		}},
		{"salas multiplicam a capacidade", []HourRange{{time.Monday, h(8, 0), h(9, 0)}}, []Room{roomA, roomB}, 2, func(t *testing.T, hm Heatmap) {
			assert.Equal(t, 2*2*60, hm.Cells[0].CapacityMinutes)
		}},
		{"faixa de 08 a 12 dá quatro horas e o almoço some", clinicWeek(), []Room{roomA}, 1, func(t *testing.T, hm Heatmap) {
			for hour := 8; hour <= 11; hour++ {
				c, ok := cellOf(hm, time.Monday, hour)
				require.True(t, ok, "hora %d", hour)
				assert.Equal(t, 60, c.CapacityMinutes)
			}
			_, lunch := cellOf(hm, time.Monday, 12)
			assert.False(t, lunch, "12h fechado")
			_, after := cellOf(hm, time.Monday, 18)
			assert.False(t, after, "18h fechado")
		}},
		{"hora que abre ou fecha no meio conta pelos minutos", []HourRange{{time.Monday, h(8, 30), h(10, 15)}}, []Room{roomA}, 1, func(t *testing.T, hm Heatmap) {
			assert.Equal(t, []HeatCell{
				{Weekday: time.Monday, Hour: 8, CapacityMinutes: 30},
				{Weekday: time.Monday, Hour: 9, CapacityMinutes: 60},
				{Weekday: time.Monday, Hour: 10, CapacityMinutes: 15},
			}, hm.Cells)
		}},
		{"sábado só de manhã e domingo fechado", clinicWeek(), []Room{roomA}, 1, func(t *testing.T, hm Heatmap) {
			_, satMorning := cellOf(hm, time.Saturday, 9)
			_, satAfternoon := cellOf(hm, time.Saturday, 14)
			_, sunday := cellOf(hm, time.Sunday, 9)
			assert.True(t, satMorning)
			assert.False(t, satAfternoon)
			assert.False(t, sunday)
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			tt.check(t, computeHeatmap(date(sunday), tt.weeks, br.SaoPaulo, tt.hours, tt.rooms, nil))
		})
	}
}

func TestComputeHeatmapCellOrder(t *testing.T) {
	t.Parallel()
	hours := []HourRange{
		{time.Sunday, h(9, 0), h(10, 0)},
		{time.Wednesday, h(15, 0), h(16, 0)},
		{time.Monday, h(14, 0), h(15, 0)},
		{time.Monday, h(8, 0), h(9, 0)},
	}
	got := computeHeatmap(date(sunday), 1, br.SaoPaulo, hours, []Room{roomA}, nil)
	type key struct {
		wd time.Weekday
		h  int
	}
	var order []key
	for _, c := range got.Cells {
		order = append(order, key{c.Weekday, c.Hour})
	}
	// Segunda primeiro, domingo por último; dentro do dia, da manhã para a noite.
	assert.Equal(t, []key{{time.Monday, 8}, {time.Monday, 14}, {time.Wednesday, 15}, {time.Sunday, 9}}, order)
}

func TestComputeHeatmapBooked(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		appts []Appointment
		want  map[int]int // hora → minutos ocupados na segunda-feira
	}{
		{"consulta no meio da hora divide entre as duas", []Appointment{appt(roomA, "2026-11-09 09:15", "2026-11-09 10:45")}, map[int]int{9: 45, 10: 45}},
		{"hora inteira", []Appointment{appt(roomA, "2026-11-09 08:00", "2026-11-09 09:00")}, map[int]int{8: 60}},
		{"duas semanas somam na mesma célula", []Appointment{
			appt(roomA, "2026-11-02 09:00", "2026-11-02 09:30"),
			appt(roomA, "2026-11-09 09:00", "2026-11-09 09:20"),
		}, map[int]int{9: 50}},
		{"o almoço não conta", []Appointment{appt(roomA, "2026-11-09 11:30", "2026-11-09 13:30")}, map[int]int{11: 30, 13: 30}},
		{"fora do horário não conta", []Appointment{appt(roomA, "2026-11-09 19:00", "2026-11-09 20:00")}, map[int]int{}},
		{"parte dentro do horário", []Appointment{appt(roomA, "2026-11-09 17:30", "2026-11-09 18:30")}, map[int]int{17: 30}},
		{"semana atual fica de fora", []Appointment{appt(roomA, "2026-11-16 09:00", "2026-11-16 10:00")}, map[int]int{}},
		{"antes da janela fica de fora", []Appointment{appt(roomA, "2026-10-26 09:00", "2026-10-26 10:00")}, map[int]int{}},
		{"sala arquivada é ignorada", []Appointment{{RoomID: uuid.New(), StartsAt: local("2026-11-09 09:00"), EndsAt: local("2026-11-09 10:00")}}, map[int]int{}},
		// 23:00 de domingo em São Paulo é 02:00 UTC de segunda: o fuso da clínica manda.
		{"o fuso da clínica manda", []Appointment{{RoomID: roomA.ID, StartsAt: time.Date(2026, 11, 10, 2, 0, 0, 0, time.UTC), EndsAt: time.Date(2026, 11, 10, 3, 0, 0, 0, time.UTC)}}, map[int]int{}},
		{"08:00 local é 11:00 UTC", []Appointment{{RoomID: roomA.ID, StartsAt: time.Date(2026, 11, 9, 11, 0, 0, 0, time.UTC), EndsAt: time.Date(2026, 11, 9, 12, 0, 0, 0, time.UTC)}}, map[int]int{8: 60}},
		{"consulta que atravessa a meia-noite conta cada dia", []Appointment{appt(roomA, "2026-11-09 17:30", "2026-11-10 08:30")}, map[int]int{17: 30}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := computeHeatmap(date(sunday), 2, br.SaoPaulo, clinicWeek(), []Room{roomA, roomB}, tt.appts)
			for _, c := range got.Cells {
				if c.Weekday == time.Monday {
					assert.Equal(t, tt.want[c.Hour], c.BookedMinutes, "segunda %dh", c.Hour)
				}
			}
		})
	}
}

func TestComputeHeatmapBookedNeverExceedsCapacity(t *testing.T) {
	t.Parallel()
	// Cada sala com a hora inteira ocupada em todas as segundas: 100%.
	var appts []Appointment
	for _, d := range []string{"2026-11-02", "2026-11-09"} {
		appts = append(appts, appt(roomA, d+" 08:00", d+" 09:00"), appt(roomB, d+" 08:00", d+" 09:00"))
	}
	got := computeHeatmap(date(sunday), 2, br.SaoPaulo, clinicWeek(), []Room{roomA, roomB}, appts)
	c, ok := cellOf(got, time.Monday, 8)
	require.True(t, ok)
	assert.Equal(t, c.CapacityMinutes, c.BookedMinutes)
	assert.Equal(t, 240, c.CapacityMinutes)
}

func TestComputeHeatmapMidnightSpanReachesNextDay(t *testing.T) {
	t.Parallel()
	got := computeHeatmap(date(sunday), 2, br.SaoPaulo, clinicWeek(), []Room{roomA}, []Appointment{appt(roomA, "2026-11-09 17:30", "2026-11-10 08:30")})
	mon, _ := cellOf(got, time.Monday, 17)
	tue, _ := cellOf(got, time.Tuesday, 8)
	assert.Equal(t, 30, mon.BookedMinutes)
	assert.Equal(t, 30, tue.BookedMinutes)
}
