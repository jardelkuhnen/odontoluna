package seed

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jardelkuhnen/odontoluna/api/internal/appointments"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/br"
)

func at(day, hm string) time.Time {
	t, err := time.ParseInLocation("2006-01-02 15:04", day+" "+hm, br.SaoPaulo)
	if err != nil {
		panic(err)
	}
	return t
}

func TestMondayOf(t *testing.T) {
	t.Parallel()
	tests := []struct{ name, now, want string }{
		{"monday", "2026-10-19 00:00", "2026-10-19"},
		{"wednesday", "2026-10-21 15:30", "2026-10-19"},
		{"sunday starts the next week", "2026-10-25 10:00", "2026-10-26"},
		{"saturday night", "2026-10-24 23:59", "2026-10-19"},
		{"utc evening is still the same local day", "2026-10-20 22:00", "2026-10-19"},
	}
	for _, tt := range tests {
		got := mondayOf(at(tt.now[:10], tt.now[11:]))
		assert.True(t, got.Equal(at(tt.want, "00:00")), "%s: %s", tt.name, got)
	}
}

func TestStatus(t *testing.T) {
	t.Parallel()
	start, end := at("2026-10-21", "10:00"), at("2026-10-21", "10:30")
	tests := []struct {
		name string
		a    demoAppointment
		now  time.Time
		want appointments.Status
	}{
		{"past completed", demoAppointment{}, at("2026-10-21", "10:30"), appointments.StatusCompleted},
		{"past no show", demoAppointment{noShow: true}, at("2026-10-22", "08:00"), appointments.StatusNoShow},
		{"past cancelled", demoAppointment{cancelled: "x"}, at("2026-10-22", "08:00"), appointments.StatusCancelled},
		{"future cancelled", demoAppointment{cancelled: "x"}, at("2026-10-20", "08:00"), appointments.StatusCancelled},
		{"running", demoAppointment{}, at("2026-10-21", "10:15"), appointments.StatusInTreatment},
		{"running at start", demoAppointment{}, start, appointments.StatusInTreatment},
		{"arrived early", demoAppointment{}, at("2026-10-21", "09:30"), appointments.StatusCheckedIn},
		{"just outside window", demoAppointment{confirmed: true}, at("2026-10-21", "09:29"), appointments.StatusConfirmed},
		{"future scheduled", demoAppointment{}, at("2026-10-20", "09:00"), appointments.StatusScheduled},
		{"future confirmed", demoAppointment{confirmed: true}, at("2026-10-20", "09:00"), appointments.StatusConfirmed},
		{"no show ignored while future", demoAppointment{noShow: true}, at("2026-10-20", "09:00"), appointments.StatusScheduled},
	}
	for _, tt := range tests {
		assert.Equal(t, tt.want, tt.a.status(start, end, tt.now), tt.name)
	}
}

// Cada caminho tem de ser aceito, passo a passo, pelas transições do model.
func TestStatusPathFollowsTransitions(t *testing.T) {
	t.Parallel()
	for _, to := range []appointments.Status{
		appointments.StatusScheduled, appointments.StatusConfirmed, appointments.StatusCheckedIn,
		appointments.StatusInTreatment, appointments.StatusCompleted, appointments.StatusCancelled,
		appointments.StatusNoShow,
	} {
		cur := appointments.StatusScheduled
		for _, s := range statusPath(to) {
			require.True(t, cur.CanTransitionTo(s), "%s -> %s", cur, s)
			cur = s
		}
		assert.Equal(t, to, cur)
	}
}

func TestDemoAppointmentsAreValid(t *testing.T) {
	t.Parallel()
	monday := mondayOf(at("2026-10-21", "12:00"))
	hours := map[time.Weekday][][2]time.Duration{}
	for _, r := range demoHours() {
		hours[r.Weekday] = append(hours[r.Weekday], [2]time.Duration{r.OpensAt, r.ClosesAt})
	}
	days := map[time.Weekday]bool{}
	var prevEnd time.Time
	var prevDay time.Weekday = -1
	for _, a := range demoAppointments {
		start, end, err := a.schedule(monday)
		require.NoError(t, err, a.reason)
		require.Less(t, a.patient, len(demoPatients), a.reason)
		days[a.weekday] = true

		// dentro de uma faixa de atendimento
		sinceMidnight := func(x time.Time) time.Duration { return x.Sub(at(x.Format(time.DateOnly), "00:00")) }
		inside := false
		for _, h := range hours[a.weekday] {
			inside = inside || (sinceMidnight(start) >= h[0] && sinceMidnight(end) <= h[1])
		}
		assert.True(t, inside, "%s %s fora do horário", a.weekday, a.start)

		// em ordem e sem sobreposição (um só dentista)
		if a.weekday == prevDay {
			assert.False(t, start.Before(prevEnd), "%s %s sobrepõe a anterior", a.weekday, a.start)
		}
		prevDay, prevEnd = a.weekday, end
		assert.False(t, a.cancelled != "" && (a.noShow || a.note != ""), a.reason)
	}
	assert.Len(t, days, 6, "consultas de segunda a sábado")
}

func TestScheduleBadStart(t *testing.T) {
	t.Parallel()
	_, _, err := demoAppointment{start: "8h"}.schedule(at("2026-10-19", "00:00"))
	assert.Error(t, err)
}
