package occupancy

import (
	"time"

	"github.com/google/uuid"
)

// HeatCell é a ocupação de um dia da semana e hora, somando as semanas da
// janela e todas as salas. Só existem células com funcionamento.
type HeatCell struct {
	Weekday         time.Weekday
	Hour            int // 0–23, hora cheia local
	CapacityMinutes int
	BookedMinutes   int
}

// Heatmap é a ocupação por dia da semana e hora nas últimas semanas inteiras.
type Heatmap struct {
	From, To time.Time // primeiro e último dia contados, datas sem hora
	Weeks    int
	Cells    []HeatCell // segunda a domingo; dentro do dia, da manhã para a noite
}

// computeHeatmap calcula a ocupação por dia da semana e hora das `weeks`
// semanas inteiras (segunda a domingo) anteriores à semana de today. A semana
// em andamento fica de fora para que cada dia da semana tenha o mesmo número
// de amostras. Mesmas regras de compute: capacidade é o horário de
// funcionamento × salas ativas e só conta o trecho de cada consulta que cai
// dentro dele (então nunca passa de 100%); a hora que abre ou fecha no meio
// conta pelos minutos abertos.
func computeHeatmap(today time.Time, weeks int, loc *time.Location, hours []HourRange, rooms []Room, appts []Appointment) Heatmap {
	to := windowStart(today, 1).AddDate(0, 0, -1)
	from := windowStart(today, 1).AddDate(0, 0, -7*weeks)
	out := Heatmap{From: from, To: to, Weeks: weeks, Cells: []HeatCell{}}

	byWeekday := map[time.Weekday][]HourRange{}
	for _, r := range hours {
		byWeekday[r.Weekday] = append(byWeekday[r.Weekday], r)
	}
	roomSet := make(map[uuid.UUID]bool, len(rooms))
	for _, r := range rooms {
		roomSet[r.ID] = true
	}

	var capacity, booked [7][24]int
	for day := from; !day.After(to); day = day.AddDate(0, 0, 1) {
		for _, r := range byWeekday[day.Weekday()] {
			forEachHour(r, func(hour int, opens, closes time.Duration) {
				capacity[day.Weekday()][hour] += int((closes-opens)/time.Minute) * len(rooms)
			})
		}
	}
	for _, a := range appts {
		if !roomSet[a.RoomID] {
			continue
		}
		first := localDay(a.StartsAt, loc)
		last := localDay(a.EndsAt.Add(-time.Nanosecond), loc)
		if first.Before(from) {
			first = from
		}
		if last.After(to) {
			last = to
		}
		for day := first; !day.After(last); day = day.AddDate(0, 0, 1) {
			for _, r := range byWeekday[day.Weekday()] {
				forEachHour(r, func(hour int, opens, closes time.Duration) {
					booked[day.Weekday()][hour] += overlapMinutes(at(day, opens, loc), at(day, closes, loc), a.StartsAt, a.EndsAt)
				})
			}
		}
	}

	// Segunda a domingo: time.Sunday é 0, então vai por último.
	for i := range 7 {
		wd := time.Weekday((i + 1) % 7)
		for hour := range 24 {
			if capacity[wd][hour] > 0 {
				out.Cells = append(out.Cells, HeatCell{Weekday: wd, Hour: hour, CapacityMinutes: capacity[wd][hour], BookedMinutes: booked[wd][hour]})
			}
		}
	}
	return out
}

// forEachHour chama fn para cada hora cheia que a faixa toca, com o trecho da
// faixa que cai nela (desde a meia-noite).
func forEachHour(r HourRange, fn func(hour int, opens, closes time.Duration)) {
	for hour := int(r.OpensAt / time.Hour); time.Duration(hour)*time.Hour < r.ClosesAt; hour++ {
		opens := max(r.OpensAt, time.Duration(hour)*time.Hour)
		closes := min(r.ClosesAt, time.Duration(hour+1)*time.Hour)
		fn(hour, opens, closes)
	}
}
