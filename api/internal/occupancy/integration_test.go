//go:build integration

package occupancy_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jardelkuhnen/odontoluna/api/internal/clinichours"
	"github.com/jardelkuhnen/odontoluna/api/internal/db"
	"github.com/jardelkuhnen/odontoluna/api/internal/occupancy"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/br"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/logging"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/mail"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/testutil"
	"github.com/jardelkuhnen/odontoluna/api/internal/server"
)

func hm(h int) time.Duration { return time.Duration(h) * time.Hour }

type env struct {
	testutil.Clinics
	h http.Handler
	q *db.Queries
}

func newEnv(t *testing.T) env {
	t.Helper()
	c := testutil.TwoClinics(t)
	return env{
		Clinics: c,
		h:       server.New(testutil.Config(), logging.New(io.Discard), c.Pool, &mail.FakeSender{}),
		q:       db.New(c.Pool),
	}
}

func (e env) do(token, method, path, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	w := httptest.NewRecorder()
	e.h.ServeHTTP(w, req)
	return w
}

func (e env) create(t *testing.T, token, path, body string) uuid.UUID {
	t.Helper()
	w := e.do(token, "POST", path, body)
	require.Equal(t, http.StatusCreated, w.Code, w.Body.String())
	var env struct{ Data struct{ ID uuid.UUID } }
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &env))
	return env.Data.ID
}

// openClinic abre a clínica seg–sex 08–12 e 13–18 e sáb 08–12 (2940 min por sala na semana).
func (e env) openClinic(t *testing.T, tn testutil.Tenant) {
	t.Helper()
	var week []clinichours.Range
	for wd := time.Monday; wd <= time.Friday; wd++ {
		week = append(week,
			clinichours.Range{Weekday: wd, OpensAt: hm(8), ClosesAt: hm(12)},
			clinichours.Range{Weekday: wd, OpensAt: hm(13), ClosesAt: hm(18)})
	}
	week = append(week, clinichours.Range{Weekday: time.Saturday, OpensAt: hm(8), ClosesAt: hm(12)})
	svc := clinichours.NewService(e.Pool, clinichours.NewRepository(e.q))
	_, err := svc.Replace(context.Background(), tn.Clinic.ID, week)
	require.NoError(t, err)
}

func (e env) book(t *testing.T, tn testutil.Tenant, patient, room uuid.UUID, start, end, status string) {
	t.Helper()
	parse := func(s string) time.Time {
		v, err := time.ParseInLocation("2006-01-02 15:04", s, br.SaoPaulo)
		require.NoError(t, err)
		return v
	}
	id, err := e.q.CreateAppointment(context.Background(), db.CreateAppointmentParams{
		ClinicID: tn.Clinic.ID, PatientID: patient, DentistID: tn.Dentist.ID, RoomID: room,
		StartsAt: parse(start), EndsAt: parse(end),
	})
	require.NoError(t, err)
	if status != "" {
		_, err = e.Pool.Exec(context.Background(), `update appointments set status = $1 where id = $2`, status, id)
		require.NoError(t, err)
	}
}

func (e env) service() *occupancy.Service {
	return occupancy.NewService(occupancy.NewRepository(e.q))
}

// Quinta-feira 19/11/2026 às 15:00 em São Paulo.
var now = time.Date(2026, 11, 19, 18, 0, 0, 0, time.UTC)

func TestServiceGet(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	e := newEnv(t)
	a := e.A
	e.openClinic(t, a)
	patient := e.create(t, a.Admin.Token, "/api/v1/patients", `{"full_name":"Paciente"}`)
	room1 := e.create(t, a.Admin.Token, "/api/v1/rooms", `{"name":"Sala 1","color":"#3366ff"}`)
	room2 := e.create(t, a.Admin.Token, "/api/v1/rooms", `{"name":"Sala 2","color":"#33aa66"}`)

	e.book(t, a, patient, room1, "2026-11-10 09:00", "2026-11-10 10:00", "")          // semana anterior: 60
	e.book(t, a, patient, room1, "2026-11-16 09:00", "2026-11-16 10:00", "completed") // 60
	e.book(t, a, patient, room1, "2026-11-16 10:00", "2026-11-16 11:00", "cancelled") // cancelada: fora
	e.book(t, a, patient, room1, "2026-11-17 09:00", "2026-11-17 09:30", "no_show")   // falta conta: 30
	e.book(t, a, patient, room2, "2026-11-18 14:00", "2026-11-18 16:00", "confirmed") // 120
	e.book(t, a, patient, room2, "2026-11-20 09:00", "2026-11-20 10:00", "")          // sexta, depois de hoje: fora

	got, err := e.service().Get(ctx, a.Clinic.ID, now, 2)
	require.NoError(t, err)

	require.Len(t, got.Weeks, 2)
	assert.Equal(t, occupancy.WeekOccupancy{Start: time.Date(2026, 11, 9, 0, 0, 0, 0, time.UTC), CapacityMinutes: 2 * 2940, BookedMinutes: 60}, got.Weeks[0])
	assert.Equal(t, occupancy.WeekOccupancy{Start: time.Date(2026, 11, 16, 0, 0, 0, 0, time.UTC), CapacityMinutes: 2 * 4 * 540, BookedMinutes: 60 + 30 + 120, Partial: true}, got.Weeks[1])
	require.Len(t, got.Rooms, 2)
	assert.Equal(t, occupancy.RoomOccupancy{ID: room1, Name: "Sala 1", CapacityMinutes: 2940 + 4*540, BookedMinutes: 60 + 60 + 30}, got.Rooms[0])
	assert.Equal(t, occupancy.RoomOccupancy{ID: room2, Name: "Sala 2", CapacityMinutes: 2940 + 4*540, BookedMinutes: 120}, got.Rooms[1])

	// Sala arquivada sai da capacidade e das consultas.
	w := e.do(a.Admin.Token, "DELETE", "/api/v1/rooms/"+room2.String(), "")
	require.Equal(t, http.StatusNoContent, w.Code, w.Body.String())
	got, err = e.service().Get(ctx, a.Clinic.ID, now, 2)
	require.NoError(t, err)
	assert.Equal(t, 2940, got.Weeks[0].CapacityMinutes)
	assert.Equal(t, 60+30, got.Weeks[1].BookedMinutes)
	require.Len(t, got.Rooms, 1)
}

func TestServiceGetValidatesWeeks(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	for _, weeks := range []int{0, 13, -1} {
		_, err := e.service().Get(context.Background(), e.A.Clinic.ID, now, weeks)
		assert.Error(t, err, "weeks=%d", weeks)
	}
}

// Isolamento (AGENTS.md §6): a clínica B não vê horário, salas nem consultas da A.
func TestServiceGetIsolation(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	e := newEnv(t)
	e.openClinic(t, e.A)
	patient := e.create(t, e.A.Admin.Token, "/api/v1/patients", `{"full_name":"Paciente"}`)
	room := e.create(t, e.A.Admin.Token, "/api/v1/rooms", `{"name":"Sala 1","color":"#3366ff"}`)
	e.book(t, e.A, patient, room, "2026-11-16 09:00", "2026-11-16 10:00", "")

	got, err := e.service().Get(ctx, e.B.Clinic.ID, now, 2)
	require.NoError(t, err)
	assert.Empty(t, got.Rooms)
	for _, w := range got.Weeks {
		assert.Zero(t, w.CapacityMinutes)
		assert.Zero(t, w.BookedMinutes)
	}

	mine, err := e.service().Get(ctx, e.A.Clinic.ID, now, 2)
	require.NoError(t, err)
	assert.Equal(t, 60, mine.Weeks[1].BookedMinutes)
}

type apiOccupancy struct {
	Through string `json:"through"`
	Weeks   []struct {
		Start           string `json:"start"`
		CapacityMinutes int    `json:"capacity_minutes"`
		BookedMinutes   int    `json:"booked_minutes"`
		Partial         bool   `json:"partial"`
	} `json:"weeks"`
	Rooms []struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	} `json:"rooms"`
}

func TestHandlerRolesAndShape(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.create(t, e.A.Admin.Token, "/api/v1/rooms", `{"name":"Sala 1","color":"#3366ff"}`)

	// A ocupação é de todos os papéis; só quem não entrou fica de fora.
	for _, token := range []string{e.A.Admin.Token, e.A.Dentist.Token, e.A.Reception.Token} {
		w := e.do(token, "GET", "/api/v1/occupancy", "")
		require.Equal(t, http.StatusOK, w.Code, w.Body.String())
		var env struct{ Data apiOccupancy }
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &env))
		assert.Len(t, env.Data.Weeks, 8, "padrão de 8 semanas")
		assert.Len(t, env.Data.Rooms, 1)
		assert.Equal(t, time.Now().In(br.SaoPaulo).Format("2006-01-02"), env.Data.Through)
		assert.Equal(t, "Sala 1", env.Data.Rooms[0].Name)
	}
	assert.Equal(t, http.StatusUnauthorized, e.do("", "GET", "/api/v1/occupancy", "").Code)

	w := e.do(e.A.Admin.Token, "GET", "/api/v1/occupancy?weeks=3", "")
	var env struct{ Data apiOccupancy }
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &env))
	assert.Len(t, env.Data.Weeks, 3)
}

func TestHandlerValidation(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	for _, q := range []string{"?weeks=0", "?weeks=13", "?weeks=abc", "?weeks=-2"} {
		w := e.do(e.A.Admin.Token, "GET", "/api/v1/occupancy"+q, "")
		assert.Equal(t, http.StatusUnprocessableEntity, w.Code, q+" "+w.Body.String())
	}
}

func TestHandlerIsolation(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.create(t, e.A.Admin.Token, "/api/v1/rooms", `{"name":"Sala da A","color":"#3366ff"}`)

	w := e.do(e.B.Admin.Token, "GET", "/api/v1/occupancy", "")
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	var env struct{ Data apiOccupancy }
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &env))
	assert.Empty(t, env.Data.Rooms)
	assert.Contains(t, w.Body.String(), `"rooms":[]`)
}

func findCell(hm occupancy.Heatmap, wd time.Weekday, hour int) (occupancy.HeatCell, bool) {
	for _, c := range hm.Cells {
		if c.Weekday == wd && c.Hour == hour {
			return c, true
		}
	}
	return occupancy.HeatCell{}, false
}

func TestServiceHeatmap(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	e := newEnv(t)
	a := e.A
	e.openClinic(t, a)
	patient := e.create(t, a.Admin.Token, "/api/v1/patients", `{"full_name":"Paciente"}`)
	room1 := e.create(t, a.Admin.Token, "/api/v1/rooms", `{"name":"Sala 1","color":"#3366ff"}`)
	room2 := e.create(t, a.Admin.Token, "/api/v1/rooms", `{"name":"Sala 2","color":"#33aa66"}`)

	// now é quinta 19/11: com 2 semanas a janela vai de 02/11 a 15/11 (a semana de 16/11 fica de fora).
	e.book(t, a, patient, room1, "2026-11-09 09:15", "2026-11-09 10:15", "completed")
	e.book(t, a, patient, room1, "2026-11-02 09:00", "2026-11-02 09:30", "no_show")   // falta conta
	e.book(t, a, patient, room2, "2026-11-09 11:00", "2026-11-09 12:00", "cancelled") // cancelada: fora
	e.book(t, a, patient, room1, "2026-11-16 09:00", "2026-11-16 10:00", "")          // semana atual: fora
	e.book(t, a, patient, room1, "2026-10-26 09:00", "2026-10-26 10:00", "")          // antes da janela: fora

	got, err := e.service().Heatmap(ctx, a.Clinic.ID, now, 2)
	require.NoError(t, err)

	assert.Equal(t, time.Date(2026, 11, 2, 0, 0, 0, 0, time.UTC), got.From)
	assert.Equal(t, time.Date(2026, 11, 15, 0, 0, 0, 0, time.UTC), got.To)
	nine, ok := findCell(got, time.Monday, 9)
	require.True(t, ok)
	assert.Equal(t, occupancy.HeatCell{Weekday: time.Monday, Hour: 9, CapacityMinutes: 2 * 2 * 60, BookedMinutes: 45 + 30}, nine)
	ten, _ := findCell(got, time.Monday, 10)
	assert.Equal(t, 15, ten.BookedMinutes)
	eleven, _ := findCell(got, time.Monday, 11)
	assert.Zero(t, eleven.BookedMinutes, "a consulta cancelada não conta")
	_, lunch := findCell(got, time.Monday, 12)
	assert.False(t, lunch)
	_, sunday := findCell(got, time.Sunday, 10)
	assert.False(t, sunday)

	// Sala arquivada sai da capacidade.
	w := e.do(a.Admin.Token, "DELETE", "/api/v1/rooms/"+room2.String(), "")
	require.Equal(t, http.StatusNoContent, w.Code, w.Body.String())
	got, err = e.service().Heatmap(ctx, a.Clinic.ID, now, 2)
	require.NoError(t, err)
	nine, _ = findCell(got, time.Monday, 9)
	assert.Equal(t, 2*60, nine.CapacityMinutes)
}

func TestServiceHeatmapValidatesWeeks(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	for _, weeks := range []int{0, 13, -1} {
		_, err := e.service().Heatmap(context.Background(), e.A.Clinic.ID, now, weeks)
		assert.Error(t, err, "weeks=%d", weeks)
	}
}

// Isolamento (AGENTS.md §6): a clínica B não vê horário, salas nem consultas da A.
func TestServiceHeatmapIsolation(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	e := newEnv(t)
	e.openClinic(t, e.A)
	patient := e.create(t, e.A.Admin.Token, "/api/v1/patients", `{"full_name":"Paciente"}`)
	room := e.create(t, e.A.Admin.Token, "/api/v1/rooms", `{"name":"Sala 1","color":"#3366ff"}`)
	e.book(t, e.A, patient, room, "2026-11-09 09:00", "2026-11-09 10:00", "")

	got, err := e.service().Heatmap(ctx, e.B.Clinic.ID, now, 2)
	require.NoError(t, err)
	assert.Empty(t, got.Cells)

	mine, err := e.service().Heatmap(ctx, e.A.Clinic.ID, now, 2)
	require.NoError(t, err)
	cell, ok := findCell(mine, time.Monday, 9)
	require.True(t, ok)
	assert.Equal(t, 60, cell.BookedMinutes)
}

type apiHeatmap struct {
	From  string `json:"from"`
	To    string `json:"to"`
	Weeks int    `json:"weeks"`
	Cells []struct {
		Weekday         int `json:"weekday"`
		Hour            int `json:"hour"`
		CapacityMinutes int `json:"capacity_minutes"`
		BookedMinutes   int `json:"booked_minutes"`
	} `json:"cells"`
}

func TestHandlerHeatmapRolesAndShape(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.openClinic(t, e.A)
	e.create(t, e.A.Admin.Token, "/api/v1/rooms", `{"name":"Sala 1","color":"#3366ff"}`)

	// A ocupação é de todos os papéis; só quem não entrou fica de fora.
	for _, token := range []string{e.A.Admin.Token, e.A.Dentist.Token, e.A.Reception.Token} {
		w := e.do(token, "GET", "/api/v1/occupancy/heatmap", "")
		require.Equal(t, http.StatusOK, w.Code, w.Body.String())
		var env struct{ Data apiHeatmap }
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &env))
		assert.Equal(t, 4, env.Data.Weeks, "padrão de 4 semanas")
		assert.NotEmpty(t, env.Data.Cells)
		// Seg 08h: 4 semanas × 60 min × 1 sala.
		assert.Equal(t, 1, env.Data.Cells[0].Weekday)
		assert.Equal(t, 8, env.Data.Cells[0].Hour)
		assert.Equal(t, 4*60, env.Data.Cells[0].CapacityMinutes)
	}
	assert.Equal(t, http.StatusUnauthorized, e.do("", "GET", "/api/v1/occupancy/heatmap", "").Code)

	w := e.do(e.A.Admin.Token, "GET", "/api/v1/occupancy/heatmap?weeks=2", "")
	var env struct{ Data apiHeatmap }
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &env))
	assert.Equal(t, 2, env.Data.Weeks)
	assert.Equal(t, 2*60, env.Data.Cells[0].CapacityMinutes)
}

func TestHandlerHeatmapValidation(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	for _, q := range []string{"?weeks=0", "?weeks=13", "?weeks=abc", "?weeks=-2"} {
		w := e.do(e.A.Admin.Token, "GET", "/api/v1/occupancy/heatmap"+q, "")
		assert.Equal(t, http.StatusUnprocessableEntity, w.Code, q+" "+w.Body.String())
	}
}

func TestHandlerHeatmapIsolation(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.openClinic(t, e.A)
	e.create(t, e.A.Admin.Token, "/api/v1/rooms", `{"name":"Sala da A","color":"#3366ff"}`)

	w := e.do(e.B.Admin.Token, "GET", "/api/v1/occupancy/heatmap", "")
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	assert.Contains(t, w.Body.String(), `"cells":[]`)
}
