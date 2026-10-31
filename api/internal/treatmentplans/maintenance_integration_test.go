//go:build integration

package treatmentplans_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const nextPath = "/api/v1/treatment-plans/next-maintenance"

type suggestion struct {
	PlanID       string `json:"plan_id"`
	PlanNumber   int    `json:"plan_number"`
	IntervalDays int    `json:"interval_days"`
	Existing     *slot  `json:"existing"`
	Suggested    *slot  `json:"suggested"`
}

type slot struct {
	ID          string `json:"id"`
	StartsAt    string `json:"starts_at"`
	EndsAt      string `json:"ends_at"`
	Status      string `json:"status"`
	DentistID   string `json:"dentist_id"`
	DentistName string `json:"dentist_name"`
	RoomID      string `json:"room_id"`
}

type appt struct {
	ID              string  `json:"id"`
	Status          string  `json:"status"`
	StartsAt        string  `json:"starts_at"`
	TreatmentPlanID *string `json:"treatment_plan_id"`
	Maintenance     bool    `json:"maintenance"`
}

// visit leva uma consulta de manutenção até em atendimento e registra a
// sessão no plano.
func (c clinic) visit(p plan, hours int) string {
	c.api.t.Helper()
	id := c.appointment(c.patient, hours, "in_treatment")
	c.api.mustRegister(p.ID, p.Items[3].ID, id)
	return id
}

func (c clinic) complete(id, body string) {
	c.api.t.Helper()
	w := c.completeRaw(id, body)
	require.Equal(c.api.t, http.StatusOK, w.Code, w.Body.String())
}

func (c clinic) completeRaw(id, extra string) *httptest.ResponseRecorder {
	if extra != "" {
		extra = "," + extra
	}
	return c.api.do("POST", "/api/v1/appointments/"+id+"/status", `{"status":"completed"`+extra+`}`)
}

func nextBody(planID string, starts time.Time) string {
	return fmt.Sprintf(`"next_maintenance":{"plan_id":%q,"starts_at":%q,"ends_at":%q}`,
		planID, starts.Format(time.RFC3339), starts.Add(30*time.Minute).Format(time.RFC3339))
}

func (c clinic) suggestion(appointment string) *suggestion {
	c.api.t.Helper()
	w := c.api.do("GET", nextPath+"?appointment_id="+appointment, "")
	require.Equal(c.api.t, http.StatusOK, w.Code, w.Body.String())
	return decode[*suggestion](c.api.t, w)
}

func (c clinic) appt(id string) appt {
	c.api.t.Helper()
	w := c.api.do("GET", "/api/v1/appointments/"+id, "")
	require.Equal(c.api.t, http.StatusOK, w.Code, w.Body.String())
	return decode[appt](c.api.t, w)
}

func nextOf(c clinic, planID string) *slot {
	c.api.t.Helper()
	w := c.api.do("GET", "/api/v1/treatment-plans/"+planID, "")
	require.Equal(c.api.t, http.StatusOK, w.Code, w.Body.String())
	return decode[struct {
		NextMaintenance *slot `json:"next_maintenance"`
	}](c.api.t, w).NextMaintenance
}

func TestSuggestionFollowsIntervalWeekdayAndTime(t *testing.T) {
	t.Parallel()
	c := newFixture(t).A
	p := c.activePlan()
	id := c.visit(p, 0)

	s := c.suggestion(id)
	require.NotNil(t, s)
	assert.Equal(t, p.ID, s.PlanID)
	assert.Equal(t, 30, s.IntervalDays)
	require.NotNil(t, s.Suggested)
	assert.Nil(t, s.Existing)
	// base é segunda 04/03/2030 09:00 em São Paulo; +30 dias vira segunda 01/04.
	assert.Equal(t, "2030-04-01T12:00:00Z", s.Suggested.StartsAt)
	assert.Equal(t, "2030-04-01T12:30:00Z", s.Suggested.EndsAt)
	assert.Equal(t, c.Dentist.ID.String(), s.Suggested.DentistID)
	assert.Equal(t, c.room, s.Suggested.RoomID)
}

func TestNoSuggestionWithoutMaintenanceSessionOrActivePlan(t *testing.T) {
	t.Parallel()
	c := newFixture(t).A
	p := c.activePlan()

	// Consulta sem sessão de manutenção.
	assert.Nil(t, c.suggestion(c.appointment(c.patient, 0, "in_treatment")))

	// Plano concluído.
	id := c.visit(p, 1)
	c.api.mustAct(p.ID, "complete", "")
	assert.Nil(t, c.suggestion(id))
}

func TestCompleteWithNextMaintenanceCreatesLinkedAppointment(t *testing.T) {
	t.Parallel()
	c := newFixture(t).A
	p := c.activePlan()
	id := c.visit(p, 0)
	when := time.Date(2030, 4, 1, 12, 0, 0, 0, time.UTC)

	c.complete(id, nextBody(p.ID, when))

	next := nextOf(c, p.ID)
	require.NotNil(t, next)
	assert.Equal(t, "scheduled", next.Status)
	assert.Equal(t, "2030-04-01T12:00:00Z", next.StartsAt)
	assert.Equal(t, c.Dentist.ID.String(), next.DentistID)
	assert.Equal(t, c.room, next.RoomID)
	a := c.appt(next.ID)
	require.NotNil(t, a.TreatmentPlanID)
	assert.Equal(t, p.ID, *a.TreatmentPlanID)
	assert.True(t, a.Maintenance)
	assert.Equal(t, "completed", c.appt(id).Status)

	// O bloco passa a mostrar a já marcada, sem sugerir outra.
	s := c.suggestion(id)
	require.NotNil(t, s.Existing)
	assert.Equal(t, next.ID, s.Existing.ID)
	assert.Nil(t, s.Suggested)
}

func TestSkipCreatesNothing(t *testing.T) {
	t.Parallel()
	c := newFixture(t).A
	p := c.activePlan()
	c.complete(c.visit(p, 0), "")
	assert.Nil(t, nextOf(c, p.ID))
}

func TestOnlyOneOpenMaintenancePerPlan(t *testing.T) {
	t.Parallel()
	c := newFixture(t).A
	p := c.activePlan()
	c.complete(c.visit(p, 0), nextBody(p.ID, time.Date(2030, 4, 1, 12, 0, 0, 0, time.UTC)))

	// Outra visita antes da marcada: pedir uma segunda futura é 409 e a
	// conclusão inteira volta.
	id := c.visit(p, 24)
	w := c.completeRaw(id, nextBody(p.ID, time.Date(2030, 5, 6, 12, 0, 0, 0, time.UTC)))
	assert.Equal(t, http.StatusConflict, w.Code, w.Body.String())
	assert.Equal(t, "in_treatment", c.appt(id).Status)

	// Cancelada a marcada, a próxima pode ser criada.
	first := nextOf(c, p.ID)
	c.api.mustDo("POST", "/api/v1/appointments/"+first.ID+"/status", `{"status":"cancelled"}`, http.StatusOK)
	c.complete(id, nextBody(p.ID, time.Date(2030, 5, 6, 12, 0, 0, 0, time.UTC)))
	assert.Equal(t, "2030-05-06T12:00:00Z", nextOf(c, p.ID).StartsAt)
}

func TestDentistOrRoomConflictRollsBackCompletion(t *testing.T) {
	t.Parallel()
	c := newFixture(t).A
	p := c.activePlan()
	when := time.Date(2030, 4, 1, 12, 0, 0, 0, time.UTC)
	room2 := c.api.createID("/api/v1/rooms", `{"name":"Sala 2","color":"#3366ff"}`)
	book := func(room string, start time.Time) {
		c.api.mustDo("POST", "/api/v1/appointments", fmt.Sprintf(
			`{"patient_id":%q,"dentist_id":%q,"room_id":%q,"starts_at":%q,"ends_at":%q}`,
			c.patient, c.Dentist.ID, room, start.Format(time.RFC3339), start.Add(30*time.Minute).Format(time.RFC3339)), http.StatusCreated)
	}

	// Mesmo dentista em outra sala: 409 com a mensagem do dentista, a
	// conclusão volta e a consulta pode ser concluída sem agendar a próxima.
	book(room2, when)
	id := c.visit(p, 0)
	w0 := c.completeRaw(id, nextBody(p.ID, when))
	assert.Equal(t, http.StatusConflict, w0.Code, w0.Body.String())
	assert.Contains(t, w0.Body.String(), "O dentista já tem consulta neste horário")
	assert.Equal(t, "in_treatment", c.appt(id).Status)
	assert.Nil(t, nextOf(c, p.ID))
	c.complete(id, "")
	assert.Equal(t, "completed", c.appt(id).Status)
	assert.Nil(t, nextOf(c, p.ID))

	// Sala ocupada: 409 com a consulta conflitante, e a conclusão volta.
	p2 := c.activePlan()
	later := when.Add(24 * time.Hour)
	book(c.room, later)
	id2 := c.visit(p2, 48)
	w := c.completeRaw(id2, nextBody(p2.ID, later))
	assert.Equal(t, http.StatusConflict, w.Code, w.Body.String())
	code, _ := errorCode(t, w)
	assert.Equal(t, "schedule_conflict", code)
	assert.Equal(t, "in_treatment", c.appt(id2).Status)
	assert.Nil(t, nextOf(c, p2.ID))
}

func TestNextMaintenanceValidation(t *testing.T) {
	t.Parallel()
	c := newFixture(t).A
	p := c.activePlan()
	when := time.Date(2030, 4, 1, 12, 0, 0, 0, time.UTC)

	// Só vale na conclusão.
	id := c.appointment(c.patient, 0, "")
	w := c.api.do("POST", "/api/v1/appointments/"+id+"/status", `{"status":"confirmed",`+nextBody(p.ID, when)+`}`)
	assert.Equal(t, http.StatusUnprocessableEntity, w.Code, w.Body.String())

	// O plano precisa ter manutenção registrada na consulta.
	other := c.visit(c.activePlan(), 1)
	w = c.completeRaw(other, nextBody(p.ID, when))
	assert.Equal(t, http.StatusUnprocessableEntity, w.Code, w.Body.String())
	assert.Equal(t, "in_treatment", c.appt(other).Status)

	// Horário no passado.
	id = c.visit(p, 2)
	w = c.completeRaw(id, nextBody(p.ID, time.Date(2020, 1, 1, 12, 0, 0, 0, time.UTC)))
	assert.Equal(t, http.StatusUnprocessableEntity, w.Code, w.Body.String())
	assert.Equal(t, "in_treatment", c.appt(id).Status)

	// Fim antes do início.
	w = c.completeRaw(id, fmt.Sprintf(`"next_maintenance":{"plan_id":%q,"starts_at":%q,"ends_at":%q}`,
		p.ID, when.Format(time.RFC3339), when.Add(-time.Hour).Format(time.RFC3339)))
	assert.Equal(t, http.StatusUnprocessableEntity, w.Code, w.Body.String())
}

func TestCompletingOrClosingPlanCancelsNextMaintenance(t *testing.T) {
	t.Parallel()
	c := newFixture(t).A
	for i, action := range []struct{ name, path, body string }{
		{"complete", "complete", ""},
		{"close", "close", `{"reason":"abandoned"}`},
	} {
		p := c.activePlan()
		c.complete(c.visit(p, i), nextBody(p.ID, time.Date(2030, 4, 1+i, 12, 0, 0, 0, time.UTC)))
		next := nextOf(c, p.ID)
		require.NotNil(t, next, action.name)

		c.api.mustAct(p.ID, action.path, action.body)

		assert.Nil(t, nextOf(c, p.ID), action.name)
		got := c.appt(next.ID)
		assert.Equal(t, "cancelled", got.Status, action.name)
	}
}

func TestClosingPlanKeepsMaintenanceAlreadyInProgress(t *testing.T) {
	t.Parallel()
	c := newFixture(t).A
	p := c.activePlan()
	c.complete(c.visit(p, 0), nextBody(p.ID, time.Date(2030, 4, 1, 12, 0, 0, 0, time.UTC)))
	next := nextOf(c, p.ID)
	for _, st := range []string{"confirmed", "checked_in"} {
		c.api.mustDo("POST", "/api/v1/appointments/"+next.ID+"/status", fmt.Sprintf(`{"status":%q}`, st), http.StatusOK)
	}

	c.api.mustAct(p.ID, "close", `{"reason":"abandoned"}`)

	assert.Equal(t, "checked_in", c.appt(next.ID).Status) // só agendada/confirmada é cancelada
}

func TestReopenKeepsNextMaintenance(t *testing.T) {
	t.Parallel()
	c := newFixture(t).A
	p := c.activePlan()
	id := c.visit(p, 0)
	c.complete(id, nextBody(p.ID, time.Date(2030, 4, 1, 12, 0, 0, 0, time.UTC)))
	next := nextOf(c, p.ID)

	c.api.mustDo("POST", "/api/v1/appointments/"+id+"/reopen", "", http.StatusOK)

	assert.Equal(t, "in_treatment", c.appt(id).Status)
	require.NotNil(t, nextOf(c, p.ID))
	assert.Equal(t, next.ID, nextOf(c, p.ID).ID)

	// Concluir de novo, com a próxima já marcada, não cria outra.
	c.complete(id, "")
	assert.Equal(t, next.ID, nextOf(c, p.ID).ID)
}

func TestScheduleFromPlanScreen(t *testing.T) {
	t.Parallel()
	c := newFixture(t).A
	p := c.activePlan()
	path := "/api/v1/treatment-plans/" + p.ID + "/next-maintenance"
	when := time.Date(2030, 6, 3, 12, 0, 0, 0, time.UTC)
	body := func(start time.Time) string {
		return fmt.Sprintf(`{"dentist_id":%q,"room_id":%q,"starts_at":%q,"ends_at":%q}`,
			c.Dentist.ID, c.room, start.Format(time.RFC3339), start.Add(30*time.Minute).Format(time.RFC3339))
	}

	// A recepção também agenda.
	w := c.api.as(c.Reception).do("POST", path, body(when))
	require.Equal(t, http.StatusCreated, w.Code, w.Body.String())
	require.NotNil(t, nextOf(c, p.ID))

	// Só uma em aberto.
	assert.Equal(t, http.StatusConflict, c.api.do("POST", path, body(when.Add(24*time.Hour))).Code)
	// Passado.
	pPast := c.activePlan()
	w = c.api.do("POST", "/api/v1/treatment-plans/"+pPast.ID+"/next-maintenance", body(time.Date(2020, 1, 1, 12, 0, 0, 0, time.UTC)))
	assert.Equal(t, http.StatusUnprocessableEntity, w.Code, w.Body.String())
	// Plano em rascunho não tem manutenção a agendar.
	draft := c.api.plan("POST", "/api/v1/treatment-plans", c.body("orthodontics", c.maintenance(30)), 201)
	w = c.api.do("POST", "/api/v1/treatment-plans/"+draft.ID+"/next-maintenance", body(when))
	assert.Equal(t, http.StatusConflict, w.Code, w.Body.String())
}

func TestPendingMaintenanceList(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	c := f.A
	type row struct {
		PlanID      string  `json:"plan_id"`
		PatientName string  `json:"patient_name"`
		LastVisitAt *string `json:"last_visit_at"`
	}
	list := func(cl clinic) []row {
		w := cl.api.do("GET", "/api/v1/treatment-plans/pending-maintenance", "")
		require.Equal(t, http.StatusOK, w.Code, w.Body.String())
		return decode[[]row](t, w)
	}

	withVisit := c.activePlan()
	c.complete(c.visit(withVisit, 0), "")
	never := c.activePlan()
	scheduled := c.activePlan()
	c.complete(c.visit(scheduled, 3), nextBody(scheduled.ID, time.Date(2030, 4, 1, 12, 0, 0, 0, time.UTC)))
	// Plano geral e plano em rascunho nunca entram.
	general := c.api.plan("POST", "/api/v1/treatment-plans", c.body("general", c.fixed(c.doc, 1)), 201)
	c.activate(general)
	c.api.plan("POST", "/api/v1/treatment-plans", c.body("orthodontics", c.maintenance(30)), 201)

	got := list(c)
	require.Len(t, got, 2)
	assert.Equal(t, never.ID, got[0].PlanID) // sem visita primeiro
	assert.Nil(t, got[0].LastVisitAt)
	assert.Equal(t, withVisit.ID, got[1].PlanID)
	require.NotNil(t, got[1].LastVisitAt)
	assert.Equal(t, "2030-03-04T12:00:00Z", *got[1].LastVisitAt)

	// A manutenção cancelada ou com falta devolve o plano à lista.
	next := nextOf(c, scheduled.ID)
	c.api.mustDo("POST", "/api/v1/appointments/"+next.ID+"/status", `{"status":"no_show"}`, http.StatusOK)
	assert.Len(t, list(c), 3)

	// Plano concluído sai da lista.
	c.api.mustAct(never.ID, "complete", "")
	assert.Len(t, list(c), 2)

	// Isolamento: a clínica B não vê nada da A.
	assert.Empty(t, list(f.B))
	for _, u := range []string{c.Admin.Token, c.Dentist.Token, c.Reception.Token} {
		a := c.api
		a.token = u
		assert.Equal(t, http.StatusOK, a.do("GET", "/api/v1/treatment-plans/pending-maintenance", "").Code)
	}
}

func TestNextMaintenanceTenantIsolation(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	a, b := f.A, f.B
	p := a.activePlan()
	id := a.visit(p, 0)
	when := time.Date(2030, 4, 1, 12, 0, 0, 0, time.UTC)

	// A clínica B não vê a sugestão da consulta da A nem agenda no plano da A.
	assert.Equal(t, http.StatusNotFound, b.api.do("GET", nextPath+"?appointment_id="+id, "").Code)
	w := b.api.do("POST", "/api/v1/treatment-plans/"+p.ID+"/next-maintenance", fmt.Sprintf(
		`{"dentist_id":%q,"room_id":%q,"starts_at":%q,"ends_at":%q}`,
		b.Dentist.ID, b.room, when.Format(time.RFC3339), when.Add(time.Hour).Format(time.RFC3339)))
	assert.Equal(t, http.StatusNotFound, w.Code, w.Body.String())
	// Nem conclui a consulta da A pedindo a próxima.
	w = b.completeRaw(id, nextBody(p.ID, when))
	assert.Equal(t, http.StatusNotFound, w.Code, w.Body.String())

	assert.Equal(t, "in_treatment", a.appt(id).Status)
	assert.Nil(t, nextOf(a, p.ID))
}

func TestNextMaintenanceRoles(t *testing.T) {
	t.Parallel()
	c := newFixture(t).A
	p := c.activePlan()
	id := c.visit(p, 0)
	assert.Equal(t, http.StatusUnauthorized, api{t: t, h: c.api.h}.do("GET", nextPath+"?appointment_id="+id, "").Code)
	assert.Equal(t, http.StatusUnprocessableEntity, c.api.do("GET", nextPath+"?appointment_id=x", "").Code)
	for _, u := range []string{c.Admin.Token, c.Dentist.Token, c.Reception.Token} {
		a := c.api
		a.token = u
		assert.Equal(t, http.StatusOK, a.do("GET", nextPath+"?appointment_id="+id, "").Code)
	}
}

func TestMaintenanceIntervalDefaultAndValidation(t *testing.T) {
	t.Parallel()
	c := newFixture(t).A
	var created struct {
		ID   string `json:"id"`
		Days int    `json:"maintenance_interval_days"`
	}
	w := c.api.do("POST", "/api/v1/treatment-plans", c.body("orthodontics", c.maintenance(30)))
	require.Equal(t, http.StatusCreated, w.Code, w.Body.String())
	created = decode[struct {
		ID   string `json:"id"`
		Days int    `json:"maintenance_interval_days"`
	}](t, w)
	assert.Equal(t, 30, created.Days)

	custom := fmt.Sprintf(`{"patient_id":%q,"dentist_id":%q,"title":"Plano","kind":"orthodontics","maintenance_interval_days":45}`, c.patient, c.Dentist.ID)
	w = c.api.do("PUT", "/api/v1/treatment-plans/"+created.ID, custom)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	assert.Equal(t, 45, decode[struct {
		Days int `json:"maintenance_interval_days"`
	}](t, w).Days)

	tooLong := fmt.Sprintf(`{"patient_id":%q,"dentist_id":%q,"title":"Plano","maintenance_interval_days":366}`, c.patient, c.Dentist.ID)
	assert.Equal(t, http.StatusUnprocessableEntity, c.api.do("POST", "/api/v1/treatment-plans", tooLong).Code)
}

func (a api) mustDo(method, path, body string, want int) *httptest.ResponseRecorder {
	a.t.Helper()
	w := a.do(method, path, body)
	require.Equal(a.t, want, w.Code, w.Body.String())
	return w
}
