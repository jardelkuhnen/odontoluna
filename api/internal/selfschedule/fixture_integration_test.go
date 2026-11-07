//go:build integration

package selfschedule

import (
	"context"
	"fmt"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/jardelkuhnen/odontoluna/api/internal/appointments"
	"github.com/jardelkuhnen/odontoluna/api/internal/clinichours"
	"github.com/jardelkuhnen/odontoluna/api/internal/clinics"
	"github.com/jardelkuhnen/odontoluna/api/internal/db"
	"github.com/jardelkuhnen/odontoluna/api/internal/inventory"
	"github.com/jardelkuhnen/odontoluna/api/internal/patients"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/auth"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/br"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/httpx"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/testutil"
	"github.com/jardelkuhnen/odontoluna/api/internal/procedures"
	"github.com/jardelkuhnen/odontoluna/api/internal/rooms"
	"github.com/jardelkuhnen/odontoluna/api/internal/users"
)

func TestMain(m *testing.M) { os.Exit(testutil.Main(m)) }

const channel = "whatsapp"

// clock é o relógio dos testes: fixo, movido à mão, seguro para goroutines.
type clock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *clock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.t
}

func (c *clock) Set(t time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.t = t
}

// side é uma clínica do cenário: uma sala, um dentista e o destino do canal.
type side struct {
	clinicID    uuid.UUID
	destination string
	dentist     db.User
	room        rooms.Room
}

type fixture struct {
	t     *testing.T
	ctx   context.Context
	env   testutil.Clinics
	svc   *Service
	clock *clock

	patients *patients.Service
	appts    *appointments.Service
	users    *users.Service
	rooms    *rooms.Service
	hours    *clinichours.Service
	repo     *Repository

	a, b side
}

// base é a segunda-feira 2030-03-04, 09:00 em São Paulo.
func sp(day, hour, min int) time.Time {
	return time.Date(2030, 3, day, hour, min, 0, 0, br.SaoPaulo)
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	env := testutil.TwoClinics(t)
	q := db.New(env.Pool)
	f := &fixture{t: t, ctx: context.Background(), env: env, clock: &clock{t: sp(4, 9, 0)}}
	f.patients = patients.NewService(patients.NewRepository(q))
	f.rooms = rooms.NewService(rooms.NewRepository(q))
	f.users = users.NewService(env.Pool, users.NewRepository(q))
	f.hours = clinichours.NewService(env.Pool, clinichours.NewRepository(q))
	proceduresSvc := procedures.NewService(env.Pool, procedures.NewRepository(q))
	f.appts = appointments.NewService(env.Pool, appointments.NewRepository(q), f.patients, f.rooms, f.users, proceduresSvc,
		inventory.NewService(env.Pool, inventory.NewRepository(q), proceduresSvc))
	f.repo = NewRepository(q)
	f.svc = NewService(f.repo, clinics.NewService(clinics.NewRepository(q)), f.patients, f.appts, f.rooms, f.users, f.hours)
	f.svc.now = f.clock.Now
	f.a = f.newSide(env.A)
	f.b = f.newSide(env.B)
	return f
}

func (f *fixture) newSide(tn testutil.Tenant) side {
	f.t.Helper()
	room, err := f.rooms.Create(f.ctx, tn.Clinic.ID, rooms.Data{Name: "Sala 1", Color: "#336699"})
	require.NoError(f.t, err)
	var week []clinichours.Range
	for d := time.Monday; d <= time.Friday; d++ {
		week = append(week,
			clinichours.Range{Weekday: d, OpensAt: 8 * time.Hour, ClosesAt: 12 * time.Hour},
			clinichours.Range{Weekday: d, OpensAt: 13 * time.Hour, ClosesAt: 18 * time.Hour})
	}
	_, err = f.hours.Replace(f.ctx, tn.Clinic.ID, week)
	require.NoError(f.t, err)
	s := side{clinicID: tn.Clinic.ID, destination: "dest-" + uuid.NewString(), dentist: tn.Dentist.User, room: room}
	require.NoError(f.t, f.svc.BindDestination(f.ctx, tn.Clinic.ID, channel, s.destination))
	return s
}

func (f *fixture) addDentist(s side) db.User {
	f.t.Helper()
	return testutil.NewUser(f.t, f.env.Pool, s.clinicID, auth.Dentist)
}

func (f *fixture) addRoom(s side, name string) rooms.Room {
	f.t.Helper()
	r, err := f.rooms.Create(f.ctx, s.clinicID, rooms.Data{Name: name, Color: "#996633"})
	require.NoError(f.t, err)
	return r
}

var phoneSeq = struct {
	sync.Mutex
	n int
}{}

// phone devolve um celular válido e único: (11) 9XXXX-XXXX.
func phone() string {
	phoneSeq.Lock()
	defer phoneSeq.Unlock()
	phoneSeq.n++
	return fmt.Sprintf("119%08d", 80000000+phoneSeq.n)
}

// patient cadastra um paciente da clínica com o telefone (normalizado pelo service).
func (f *fixture) patient(s side, name, phone string) patients.Patient {
	f.t.Helper()
	p, err := f.patients.Create(f.ctx, s.clinicID, patients.Data{FullName: name, Phone: &phone})
	require.NoError(f.t, err)
	return p
}

// identity identifica o paciente pelo telefone, como o canal faria.
func (f *fixture) identity(s side, phone, nameHint string) Identity {
	f.t.Helper()
	res, err := f.svc.Resolve(f.ctx, channel, s.destination, phone, nameHint)
	require.NoError(f.t, err)
	require.Equal(f.t, Identified, res.Outcome, "reason=%s", res.Reason)
	return res.Identity
}

// appt grava uma consulta de 30 min do paciente com o dentista e a sala do lado.
func (f *fixture) appt(s side, p patients.Patient, start time.Time) appointments.Appointment {
	f.t.Helper()
	return f.apptFor(s, p, start, start.Add(30*time.Minute), nil)
}

func (f *fixture) apptFor(s side, p patients.Patient, start, end time.Time, reason *string) appointments.Appointment {
	f.t.Helper()
	a, err := f.appts.Create(f.ctx, s.clinicID, p.ID, appointments.Schedule{
		DentistID: s.dentist.ID, RoomID: s.room.ID, StartsAt: start, EndsAt: end, Reason: reason,
	})
	require.NoError(f.t, err)
	return a
}

func (f *fixture) getAppt(s side, id uuid.UUID) appointments.Appointment {
	f.t.Helper()
	a, err := f.appts.Get(f.ctx, s.clinicID, id)
	require.NoError(f.t, err)
	return a
}

// activeAppts conta as consultas não canceladas da clínica no dia.
func (f *fixture) activeAppts(s side, day int) []appointments.Appointment {
	f.t.Helper()
	as, err := f.appts.List(f.ctx, s.clinicID, appointments.ListFilter{From: sp(day, 0, 0), To: sp(day+1, 0, 0)})
	require.NoError(f.t, err)
	var out []appointments.Appointment
	for _, a := range as {
		if a.Status != appointments.StatusCancelled {
			out = append(out, a)
		}
	}
	return out
}

func (f *fixture) patientCount(s side) int {
	f.t.Helper()
	_, n, err := f.patients.List(f.ctx, s.clinicID, patients.ListFilter{Page: httpx.Pagination{Page: 1, PageSize: 100}})
	require.NoError(f.t, err)
	return int(n)
}
