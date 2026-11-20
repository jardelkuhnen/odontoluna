// Package occupancy mede a ocupação da agenda: quanto do horário de
// funcionamento das salas está tomado por consultas não canceladas.
package occupancy

import (
	"time"

	"github.com/google/uuid"

	"github.com/jardelkuhnen/odontoluna/api/internal/platform/httpx"
)

const (
	minWeeks     = 1
	maxWeeks     = 12
	defaultWeeks = 8
	// defaultHeatmapWeeks: o quadro por horário é uma média, e 4 semanas inteiras já dão amostra de cada dia.
	defaultHeatmapWeeks = 4
)

// checkWeeks limita a janela a 1–12 semanas.
func checkWeeks(weeks int) error {
	if weeks < minWeeks || weeks > maxWeeks {
		return httpx.ValidationError(map[string]string{"weeks": "Deve ficar entre 1 e 12"})
	}
	return nil
}

// HourRange é uma faixa de funcionamento num dia da semana, no horário local
// da clínica (a mesma forma de clinichours.Range; este domínio não importa
// aquele, AGENTS.md §5).
type HourRange struct {
	Weekday  time.Weekday
	OpensAt  time.Duration // desde a meia-noite
	ClosesAt time.Duration
}

// Room é uma sala ativa.
type Room struct {
	ID   uuid.UUID
	Name string
}

// Appointment é uma consulta não cancelada.
type Appointment struct {
	RoomID   uuid.UUID
	StartsAt time.Time
	EndsAt   time.Time
}

// WeekOccupancy é a ocupação de uma semana (segunda a domingo).
type WeekOccupancy struct {
	Start           time.Time // segunda-feira, data sem hora
	CapacityMinutes int       // horas de funcionamento × salas
	BookedMinutes   int       // consultas dentro do horário de funcionamento
	Partial         bool      // semana em andamento: só os dias até hoje
}

// RoomOccupancy é a ocupação de uma sala em toda a janela.
type RoomOccupancy struct {
	ID              uuid.UUID
	Name            string
	CapacityMinutes int
	BookedMinutes   int
}

// Occupancy é a ocupação das últimas semanas, da mais antiga à atual.
type Occupancy struct {
	Through time.Time // último dia contado (hoje), data sem hora
	Weeks   []WeekOccupancy
	Rooms   []RoomOccupancy
}

// compute calcula a ocupação de today (data sem hora, em UTC) para trás,
// semana a semana e sala a sala.
//
//   - Capacidade: para cada dia, da segunda da semana mais antiga até hoje,
//     as faixas de funcionamento daquele dia da semana, uma vez por sala.
//     Usa o horário atual da clínica também nas semanas passadas.
//   - Ocupado: o trecho de cada consulta que cai dentro de uma faixa. O que
//     passa do horário (a agenda só avisa) ou cai no almoço não conta, então
//     a ocupação nunca passa de 100%. Consultas de sala arquivada ficam de
//     fora, como a capacidade dela.
//   - Dias inteiros: hoje conta do começo ao fim, inclusive consultas mais
//     tarde, para capacidade e ocupado cobrirem o mesmo período.
func compute(today time.Time, weeks int, loc *time.Location, hours []HourRange, rooms []Room, appts []Appointment) Occupancy {
	start := windowStart(today, weeks)

	out := Occupancy{Through: today, Weeks: make([]WeekOccupancy, weeks), Rooms: make([]RoomOccupancy, len(rooms))}
	for i := range out.Weeks {
		out.Weeks[i].Start = start.AddDate(0, 0, 7*i)
	}
	out.Weeks[weeks-1].Partial = today.Weekday() != time.Sunday
	roomIdx := make(map[uuid.UUID]int, len(rooms))
	for i, r := range rooms {
		out.Rooms[i] = RoomOccupancy{ID: r.ID, Name: r.Name}
		roomIdx[r.ID] = i
	}

	byWeekday := map[time.Weekday][]HourRange{}
	for _, r := range hours {
		byWeekday[r.Weekday] = append(byWeekday[r.Weekday], r)
	}
	weekOf := func(day time.Time) int { return int(day.Sub(start).Hours()/24) / 7 }

	for day := start; !day.After(today); day = day.AddDate(0, 0, 1) {
		var open int
		for _, r := range byWeekday[day.Weekday()] {
			open += int((r.ClosesAt - r.OpensAt) / time.Minute)
		}
		out.Weeks[weekOf(day)].CapacityMinutes += open * len(rooms)
		for i := range out.Rooms {
			out.Rooms[i].CapacityMinutes += open
		}
	}

	for _, a := range appts {
		ri, ok := roomIdx[a.RoomID]
		if !ok {
			continue
		}
		first := localDay(a.StartsAt, loc)
		last := localDay(a.EndsAt.Add(-time.Nanosecond), loc)
		if first.Before(start) {
			first = start
		}
		if last.After(today) {
			last = today
		}
		for day := first; !day.After(last); day = day.AddDate(0, 0, 1) {
			var booked int
			for _, r := range byWeekday[day.Weekday()] {
				booked += overlapMinutes(at(day, r.OpensAt, loc), at(day, r.ClosesAt, loc), a.StartsAt, a.EndsAt)
			}
			out.Weeks[weekOf(day)].BookedMinutes += booked
			out.Rooms[ri].BookedMinutes += booked
		}
	}
	return out
}

// windowStart devolve a segunda-feira da semana mais antiga da janela.
func windowStart(today time.Time, weeks int) time.Time {
	weekStart := today.AddDate(0, 0, -((int(today.Weekday()) + 6) % 7))
	return weekStart.AddDate(0, 0, -7*(weeks-1))
}

// localDay devolve a data (sem hora, em UTC) de t no fuso da clínica.
func localDay(t time.Time, loc *time.Location) time.Time {
	y, m, d := t.In(loc).Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

// at devolve o relógio de parede offset (desde a meia-noite) da data day no
// fuso da clínica.
func at(day time.Time, offset time.Duration, loc *time.Location) time.Time {
	return time.Date(day.Year(), day.Month(), day.Day(), int(offset/time.Hour), int(offset%time.Hour/time.Minute), 0, 0, loc)
}

// overlapMinutes devolve os minutos em comum entre [aStart, aEnd) e [bStart, bEnd).
func overlapMinutes(aStart, aEnd, bStart, bEnd time.Time) int {
	lo, hi := aStart, aEnd
	if bStart.After(lo) {
		lo = bStart
	}
	if bEnd.Before(hi) {
		hi = bEnd
	}
	if !hi.After(lo) {
		return 0
	}
	return int(hi.Sub(lo) / time.Minute)
}
