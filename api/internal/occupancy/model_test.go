package occupancy

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jardelkuhnen/odontoluna/api/internal/platform/br"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/httpx"
)

func date(s string) time.Time {
	t, err := time.Parse("2006-01-02", s)
	if err != nil {
		panic(err)
	}
	return t
}

// local monta um instante no horário de São Paulo.
func local(s string) time.Time {
	t, err := time.ParseInLocation("2006-01-02 15:04", s, br.SaoPaulo)
	if err != nil {
		panic(err)
	}
	return t
}

func h(hh, mm int) time.Duration { return time.Duration(hh)*time.Hour + time.Duration(mm)*time.Minute }

// clinicWeek: seg a sex 08–12 e 13–18 (540 min/dia), sábado 08–12 (240 min).
// Total por sala numa semana completa: 5*540 + 240 = 2940 min.
func clinicWeek() []HourRange {
	var out []HourRange
	for wd := time.Monday; wd <= time.Friday; wd++ {
		out = append(out, HourRange{wd, h(8, 0), h(12, 0)}, HourRange{wd, h(13, 0), h(18, 0)})
	}
	return append(out, HourRange{time.Saturday, h(8, 0), h(12, 0)})
}

var (
	roomA = Room{ID: uuid.MustParse("00000000-0000-0000-0000-00000000000a"), Name: "Sala 1"}
	roomB = Room{ID: uuid.MustParse("00000000-0000-0000-0000-00000000000b"), Name: "Sala 2"}
)

func appt(room Room, start, end string) Appointment {
	return Appointment{RoomID: room.ID, StartsAt: local(start), EndsAt: local(end)}
}

// 2026-11-22 é domingo; 2026-11-19 é quinta.
const (
	sunday   = "2026-11-22"
	thursday = "2026-11-19"
)

func TestComputeCapacity(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		today string
		weeks int
		hours []HourRange
		rooms []Room
		want  []int // capacidade por semana
	}{
		{"sem horário de funcionamento", sunday, 2, nil, []Room{roomA}, []int{0, 0}},
		{"sem salas", sunday, 2, clinicWeek(), nil, []int{0, 0}},
		{"uma sala, semana completa", sunday, 1, clinicWeek(), []Room{roomA}, []int{2940}},
		{"duas salas multiplicam", sunday, 1, clinicWeek(), []Room{roomA, roomB}, []int{5880}},
		{"duas semanas", sunday, 2, clinicWeek(), []Room{roomA}, []int{2940, 2940}},
		{"semana em andamento conta até hoje (quinta)", thursday, 2, clinicWeek(), []Room{roomA}, []int{2940, 4 * 540}},
		{"segunda-feira só tem a segunda", "2026-11-16", 1, clinicWeek(), []Room{roomA}, []int{540}},
		{"sábado inclui o meio período", "2026-11-21", 1, clinicWeek(), []Room{roomA}, []int{2940}},
		{"faixa de 1 minuto", sunday, 1, []HourRange{{time.Monday, h(8, 0), h(8, 1)}}, []Room{roomA}, []int{1}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := compute(date(tt.today), tt.weeks, br.SaoPaulo, tt.hours, tt.rooms, nil)
			require.Len(t, got.Weeks, len(tt.want))
			for i, w := range tt.want {
				assert.Equal(t, w, got.Weeks[i].CapacityMinutes, "semana %d", i)
				assert.Zero(t, got.Weeks[i].BookedMinutes)
			}
		})
	}
}

func TestComputeWeeksAreMondayStartAndOrdered(t *testing.T) {
	t.Parallel()
	got := compute(date(thursday), 3, br.SaoPaulo, clinicWeek(), []Room{roomA}, nil)
	require.Len(t, got.Weeks, 3)
	assert.Equal(t, date("2026-11-02"), got.Weeks[0].Start)
	assert.Equal(t, date("2026-11-09"), got.Weeks[1].Start)
	assert.Equal(t, date("2026-11-16"), got.Weeks[2].Start)
	assert.Equal(t, date(thursday), got.Through)
}

func TestComputePartialFlag(t *testing.T) {
	t.Parallel()
	mid := compute(date(thursday), 2, br.SaoPaulo, nil, nil, nil)
	assert.False(t, mid.Weeks[0].Partial)
	assert.True(t, mid.Weeks[1].Partial)

	// No domingo a semana está completa.
	end := compute(date(sunday), 2, br.SaoPaulo, nil, nil, nil)
	assert.False(t, end.Weeks[0].Partial)
	assert.False(t, end.Weeks[1].Partial)

	// Na segunda, a semana atual tem só um dia.
	mon := compute(date("2026-11-16"), 1, br.SaoPaulo, nil, nil, nil)
	assert.True(t, mon.Weeks[0].Partial)
}

func TestComputeBooked(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		today string
		appts []Appointment
		want  int // minutos ocupados na semana de 16/11
	}{
		{"consulta de 90 minutos", sunday, []Appointment{appt(roomA, "2026-11-16 14:00", "2026-11-16 15:30")}, 90},
		{"duas consultas somam", sunday, []Appointment{
			appt(roomA, "2026-11-16 09:00", "2026-11-16 10:00"),
			appt(roomA, "2026-11-17 09:00", "2026-11-17 09:30"),
		}, 90},
		{"o almoço não conta", sunday, []Appointment{appt(roomA, "2026-11-16 11:30", "2026-11-16 13:30")}, 60},
		{"fora do horário não conta", sunday, []Appointment{appt(roomA, "2026-11-16 19:00", "2026-11-16 20:00")}, 0},
		{"parte dentro do horário", sunday, []Appointment{appt(roomA, "2026-11-16 17:30", "2026-11-16 18:30")}, 30},
		{"domingo fechado", sunday, []Appointment{appt(roomA, "2026-11-22 09:00", "2026-11-22 10:00")}, 0},
		{"sala desconhecida (arquivada) é ignorada", sunday, []Appointment{{RoomID: uuid.New(), StartsAt: local("2026-11-16 09:00"), EndsAt: local("2026-11-16 10:00")}}, 0},
		{"consulta que atravessa a meia-noite conta cada dia", sunday, []Appointment{appt(roomA, "2026-11-16 17:30", "2026-11-17 08:30")}, 60},
		{"antes da janela é ignorada", sunday, []Appointment{appt(roomA, "2026-11-13 09:00", "2026-11-13 10:00")}, 0},
		{"depois de hoje é ignorada", "2026-11-17", []Appointment{appt(roomA, "2026-11-18 09:00", "2026-11-18 10:00")}, 0},
		{"hoje inteiro conta, mesmo depois de agora", "2026-11-17", []Appointment{appt(roomA, "2026-11-17 16:00", "2026-11-17 17:00")}, 60},
		// 23:00 de segunda em São Paulo é 02:00 UTC de terça: o fuso da clínica manda.
		{"o fuso da clínica manda", sunday, []Appointment{{RoomID: roomA.ID, StartsAt: time.Date(2026, 11, 17, 2, 0, 0, 0, time.UTC), EndsAt: time.Date(2026, 11, 17, 3, 0, 0, 0, time.UTC)}}, 0},
		{"consulta de segunda às 08:00 local (11:00 UTC)", sunday, []Appointment{{RoomID: roomA.ID, StartsAt: time.Date(2026, 11, 16, 11, 0, 0, 0, time.UTC), EndsAt: time.Date(2026, 11, 16, 12, 0, 0, 0, time.UTC)}}, 60},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := compute(date(tt.today), 1, br.SaoPaulo, clinicWeek(), []Room{roomA, roomB}, tt.appts)
			require.Len(t, got.Weeks, 1)
			assert.Equal(t, tt.want, got.Weeks[0].BookedMinutes)
		})
	}
}

func TestComputeBookedWeekBuckets(t *testing.T) {
	t.Parallel()
	got := compute(date(sunday), 2, br.SaoPaulo, clinicWeek(), []Room{roomA}, []Appointment{
		appt(roomA, "2026-11-10 09:00", "2026-11-10 10:00"), // semana de 09/11
		appt(roomA, "2026-11-16 09:00", "2026-11-16 09:30"), // semana de 16/11
		appt(roomA, "2026-11-21 08:00", "2026-11-21 09:00"), // sábado, ainda na semana de 16/11
	})
	assert.Equal(t, 60, got.Weeks[0].BookedMinutes)
	assert.Equal(t, 90, got.Weeks[1].BookedMinutes)
}

func TestComputeRooms(t *testing.T) {
	t.Parallel()
	got := compute(date(sunday), 2, br.SaoPaulo, clinicWeek(), []Room{roomB, roomA}, []Appointment{
		appt(roomA, "2026-11-10 09:00", "2026-11-10 10:00"),
		appt(roomB, "2026-11-16 09:00", "2026-11-16 09:30"),
		appt(roomB, "2026-11-17 09:00", "2026-11-17 10:00"),
	})
	// A ordem das salas é a recebida (a do cadastro).
	assert.Equal(t, []RoomOccupancy{
		{ID: roomB.ID, Name: "Sala 2", CapacityMinutes: 2 * 2940, BookedMinutes: 90},
		{ID: roomA.ID, Name: "Sala 1", CapacityMinutes: 2 * 2940, BookedMinutes: 60},
	}, got.Rooms)
}

func TestComputeRoomsEmptyIsNotNil(t *testing.T) {
	t.Parallel()
	got := compute(date(sunday), 1, br.SaoPaulo, nil, nil, nil)
	assert.NotNil(t, got.Rooms)
	assert.Empty(t, got.Rooms)
}

func TestCheckWeeks(t *testing.T) {
	t.Parallel()
	bad := httpx.ValidationError(map[string]string{"weeks": "Deve ficar entre 1 e 12"})
	tests := []struct {
		weeks int
		want  error
	}{{0, bad}, {-1, bad}, {1, nil}, {8, nil}, {12, nil}, {13, bad}}
	for _, tt := range tests {
		assert.Equal(t, tt.want, checkWeeks(tt.weeks), "weeks=%d", tt.weeks)
	}
}

func TestOverlapMinutes(t *testing.T) {
	t.Parallel()
	base := local("2026-11-16 08:00")
	at := func(min int) time.Time { return base.Add(time.Duration(min) * time.Minute) }
	tests := []struct {
		name           string
		a0, a1, b0, b1 int
		want           int
	}{
		{"mesmo intervalo", 0, 60, 0, 60, 60},
		{"contido", 0, 120, 30, 90, 60},
		{"parcial no começo", 0, 60, 30, 120, 30},
		{"parcial no fim", 30, 120, 0, 60, 30},
		{"encostados", 0, 60, 60, 120, 0},
		{"separados", 0, 30, 60, 90, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.want, overlapMinutes(at(tt.a0), at(tt.a1), at(tt.b0), at(tt.b1)))
		})
	}
}

func TestWindowStart(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		today string
		weeks int
		want  string
	}{
		{"quinta, 1 semana", thursday, 1, "2026-11-16"},
		{"domingo pertence à semana que começou na segunda", sunday, 1, "2026-11-16"},
		{"segunda", "2026-11-16", 1, "2026-11-16"},
		{"8 semanas", thursday, 8, "2026-09-28"},
		{"vira o ano", "2026-01-05", 2, "2025-12-29"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, date(tt.want), windowStart(date(tt.today), tt.weeks))
		})
	}
}

func TestComputeMinutesOfOpeningHours(t *testing.T) {
	t.Parallel()
	// Abre às 08:30 e fecha às 12:15: 225 minutos por dia.
	hours := []HourRange{{time.Monday, h(8, 30), h(12, 15)}}
	got := compute(date(sunday), 1, br.SaoPaulo, hours, []Room{roomA}, []Appointment{
		appt(roomA, "2026-11-16 08:00", "2026-11-16 09:00"), // só 08:30–09:00 conta
		appt(roomA, "2026-11-16 12:00", "2026-11-16 13:00"), // só 12:00–12:15 conta
	})
	assert.Equal(t, 225, got.Weeks[0].CapacityMinutes)
	assert.Equal(t, 30+15, got.Weeks[0].BookedMinutes)
}
