//go:build integration

package appointments_test

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jardelkuhnen/odontoluna/api/internal/platform/auth"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/logging"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/mail"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/testutil"
	"github.com/jardelkuhnen/odontoluna/api/internal/server"
)

type appointment struct {
	ID                 string  `json:"id"`
	PatientID          string  `json:"patient_id"`
	PatientName        string  `json:"patient_name"`
	DentistID          string  `json:"dentist_id"`
	DentistName        string  `json:"dentist_name"`
	RoomID             string  `json:"room_id"`
	RoomName           string  `json:"room_name"`
	StartsAt           string  `json:"starts_at"`
	EndsAt             string  `json:"ends_at"`
	Status             string  `json:"status"`
	StatusChangedAt    string  `json:"status_changed_at"`
	Reason             *string `json:"reason"`
	CancellationReason *string `json:"cancellation_reason"`
	CreatedAt          string  `json:"created_at"`
	UpdatedAt          string  `json:"updated_at"`
}

type apiError struct {
	Code     string
	Message  string
	Fields   map[string]string
	Conflict *appointment
}

type api struct {
	t     *testing.T
	h     http.Handler
	token string
}

func (a api) as(u testutil.User) api { a.token = u.Token; return a }

func (a api) do(method, path, body string) *httptest.ResponseRecorder {
	a.t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if a.token != "" {
		req.Header.Set("Authorization", "Bearer "+a.token)
	}
	w := httptest.NewRecorder()
	a.h.ServeHTTP(w, req)
	return w
}

func decode[T any](t *testing.T, w *httptest.ResponseRecorder) T {
	t.Helper()
	var env struct{ Data T }
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &env), w.Body.String())
	return env.Data
}

func errorBody(t *testing.T, w *httptest.ResponseRecorder) apiError {
	t.Helper()
	var env struct{ Error apiError }
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &env), w.Body.String())
	return env.Error
}

// clinic é uma clínica pronta para agendar: um paciente e duas salas.
type clinic struct {
	testutil.Tenant
	api     api
	patient string
	room1   string
	room2   string
}

// fixture monta as duas clínicas do teste de isolamento, cada uma com
// paciente e salas criados pela API.
type fixture struct {
	env  testutil.Clinics
	A, B clinic
}

func newFixture(t *testing.T) fixture {
	t.Helper()
	env := testutil.TwoClinics(t)
	h := server.New(testutil.Config(), logging.New(io.Discard), env.Pool, &mail.FakeSender{})
	setup := func(tn testutil.Tenant) clinic {
		a := api{t: t, h: h, token: tn.Admin.Token}
		c := clinic{Tenant: tn, api: a}
		c.patient = a.createID("/api/v1/patients", `{"full_name":"Paciente `+tn.Clinic.TradeName+`"}`)
		c.room1 = a.createID("/api/v1/rooms", `{"name":"Sala 1","color":"#3366ff"}`)
		c.room2 = a.createID("/api/v1/rooms", `{"name":"Sala 2","color":"#33aa66"}`)
		return c
	}
	return fixture{env: env, A: setup(env.A), B: setup(env.B)}
}

func (a api) createID(path, body string) string {
	a.t.Helper()
	w := a.do("POST", path, body)
	require.Equal(a.t, http.StatusCreated, w.Code, w.Body.String())
	return decode[struct{ ID string }](a.t, w).ID
}

// slot é o corpo de agendamento; horários em UTC a partir de base.
var base = time.Date(2030, 3, 4, 12, 0, 0, 0, time.UTC)

func at(minutes int) string {
	return base.Add(time.Duration(minutes) * time.Minute).Format(time.RFC3339)
}

func (c clinic) body(dentist, room string, from, to int) string {
	return fmt.Sprintf(`{"patient_id":%q,"dentist_id":%q,"room_id":%q,"starts_at":%q,"ends_at":%q}`,
		c.patient, dentist, room, at(from), at(to))
}

func (c clinic) create(from, to int) appointment {
	return c.createWith(c.Dentist.ID.String(), c.room1, from, to)
}

func (c clinic) createWith(dentist, room string, from, to int) appointment {
	c.api.t.Helper()
	w := c.api.do("POST", "/api/v1/appointments", c.body(dentist, room, from, to))
	require.Equal(c.api.t, http.StatusCreated, w.Code, w.Body.String())
	return decode[appointment](c.api.t, w)
}

func (c clinic) setStatus(id, status string) *httptest.ResponseRecorder {
	return c.api.do("POST", "/api/v1/appointments/"+id+"/status", `{"status":"`+status+`"}`)
}

func (c clinic) list(query string) []appointment {
	c.api.t.Helper()
	w := c.api.do("GET", "/api/v1/appointments"+query, "")
	require.Equal(c.api.t, http.StatusOK, w.Code, w.Body.String())
	return decode[[]appointment](c.api.t, w)
}

func ids(as []appointment) []string {
	out := make([]string, len(as))
	for i, a := range as {
		out[i] = a.ID
	}
	return out
}

func rangeQuery(from, to int) string {
	return "?from=" + at(from) + "&to=" + at(to)
}

func TestCreateAndGet(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	a := f.A
	w := a.api.as(a.Reception).do("POST", "/api/v1/appointments", fmt.Sprintf(
		`{"patient_id":%q,"dentist_id":%q,"room_id":%q,"starts_at":"2030-03-04T09:00:00-03:00","ends_at":"2030-03-04T09:45:00-03:00","reason":" Avaliação "}`,
		a.patient, a.Dentist.ID, a.room1))
	require.Equal(t, http.StatusCreated, w.Code, w.Body.String())
	got := decode[appointment](t, w)

	assert.Equal(t, a.patient, got.PatientID)
	assert.Equal(t, "Paciente "+a.Clinic.TradeName, got.PatientName)
	assert.Equal(t, a.Dentist.ID.String(), got.DentistID)
	assert.Equal(t, a.Dentist.Name, got.DentistName)
	assert.Equal(t, a.room1, got.RoomID)
	assert.Equal(t, "Sala 1", got.RoomName)
	assert.Equal(t, "2030-03-04T12:00:00Z", got.StartsAt, "instante em UTC")
	assert.Equal(t, "2030-03-04T12:45:00Z", got.EndsAt)
	assert.Equal(t, "scheduled", got.Status)
	assert.Equal(t, "Avaliação", *got.Reason)
	assert.Nil(t, got.CancellationReason)

	w = a.api.as(a.Dentist).do("GET", "/api/v1/appointments/"+got.ID, "")
	require.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, got, decode[appointment](t, w))

	w = a.api.do("GET", "/api/v1/appointments/"+uuid.NewString(), "")
	assert.Equal(t, http.StatusNotFound, w.Code)
	w = a.api.do("GET", "/api/v1/appointments/nao-e-uuid", "")
	assert.Equal(t, http.StatusNotFound, w.Code)
}

func TestRequiresAuthentication(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	anon := f.A.api
	anon.token = ""
	for _, r := range []struct{ method, path string }{
		{"GET", "/api/v1/appointments" + rangeQuery(0, 60)},
		{"POST", "/api/v1/appointments"},
		{"GET", "/api/v1/patients/" + f.A.patient + "/appointments"},
	} {
		assert.Equal(t, http.StatusUnauthorized, anon.do(r.method, r.path, "{}").Code, r.path)
	}
}

func TestCreateValidation(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	a := f.A
	dentist := a.Dentist.ID.String()

	// Dentista inativo.
	inactive := testutil.NewUser(t, f.env.Pool, a.Clinic.ID, auth.Dentist)
	w := a.api.do("POST", "/api/v1/users/"+inactive.ID.String()+"/deactivate", "")
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())

	// Sala arquivada.
	archived := a.api.createID("/api/v1/rooms", `{"name":"Sala velha","color":"#999999"}`)
	require.Equal(t, http.StatusNoContent, a.api.do("DELETE", "/api/v1/rooms/"+archived, "").Code)

	tests := []struct {
		name, body string
		fields     map[string]string
	}{
		{"vazio", `{}`, map[string]string{
			"patient_id": "Campo obrigatório", "dentist_id": "Campo obrigatório",
			"room_id": "Campo obrigatório", "starts_at": "Campo obrigatório",
			"ends_at": "Campo obrigatório",
		}},
		{"formatos inválidos", `{"patient_id":"x","dentist_id":"1","room_id":"2","starts_at":"2030-03-04","ends_at":"10:00"}`,
			map[string]string{
				"patient_id": "Identificador inválido", "dentist_id": "Identificador inválido",
				"room_id": "Identificador inválido", "starts_at": "Data inválida",
				"ends_at": "Data inválida",
			}},
		{"fim antes do início", a.body(dentist, a.room1, 60, 30), map[string]string{"ends_at": "Deve ser depois do início"}},
		{"fim igual ao início", a.body(dentist, a.room1, 60, 60), map[string]string{"ends_at": "Deve ser depois do início"}},
		{"inexistentes", fmt.Sprintf(`{"patient_id":%q,"dentist_id":%q,"room_id":%q,"starts_at":%q,"ends_at":%q}`,
			uuid.New(), uuid.New(), uuid.New(), at(0), at(30)),
			map[string]string{
				"patient_id": "Paciente não encontrado", "room_id": "Sala não encontrada",
				"dentist_id": "Dentista não encontrado ou inativo",
			}},
		{"paciente, sala e dentista de outra clínica", fmt.Sprintf(`{"patient_id":%q,"dentist_id":%q,"room_id":%q,"starts_at":%q,"ends_at":%q}`,
			f.B.patient, f.B.Dentist.ID, f.B.room1, at(0), at(30)),
			map[string]string{
				"patient_id": "Paciente não encontrado", "room_id": "Sala não encontrada",
				"dentist_id": "Dentista não encontrado ou inativo",
			}},
		{"usuário sem papel de dentista", a.body(a.Admin.ID.String(), a.room1, 0, 30),
			map[string]string{"dentist_id": "Dentista não encontrado ou inativo"}},
		{"dentista inativo", a.body(inactive.ID.String(), a.room1, 0, 30),
			map[string]string{"dentist_id": "Dentista não encontrado ou inativo"}},
		{"sala arquivada", a.body(dentist, archived, 0, 30), map[string]string{"room_id": "Sala não encontrada"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := a.api.do("POST", "/api/v1/appointments", tt.body)
			require.Equal(t, http.StatusUnprocessableEntity, w.Code, w.Body.String())
			e := errorBody(t, w)
			assert.Equal(t, "validation_error", e.Code)
			assert.Equal(t, tt.fields, e.Fields)
		})
	}

	w = a.api.do("POST", "/api/v1/appointments", `{`)
	assert.Equal(t, http.StatusBadRequest, w.Code)
	assert.Empty(t, a.list(rangeQuery(-24*60, 24*60)), "nada foi gravado")
}

func TestConflicts(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	a := f.A
	dentist := a.Dentist.ID.String()
	other := testutil.NewUser(t, f.env.Pool, a.Clinic.ID, auth.Dentist).ID.String()
	first := a.create(0, 60) // dentista, sala 1, 12:00–13:00

	conflict := func(body, message string) {
		t.Helper()
		w := a.api.do("POST", "/api/v1/appointments", body)
		require.Equal(t, http.StatusConflict, w.Code, w.Body.String())
		e := errorBody(t, w)
		assert.Equal(t, "schedule_conflict", e.Code)
		assert.Equal(t, message, e.Message)
		require.NotNil(t, e.Conflict)
		assert.Equal(t, first, *e.Conflict, "devolve a consulta conflitante")
	}
	conflict(a.body(other, a.room1, 30, 90), "A sala já tem consulta neste horário")
	conflict(a.body(dentist, a.room2, -30, 10), "O dentista já tem consulta neste horário")
	conflict(a.body(other, a.room1, 10, 20), "A sala já tem consulta neste horário")
	conflict(a.body(dentist, a.room2, -60, 120), "O dentista já tem consulta neste horário")

	// Encostadas não conflitam; outra sala com outro dentista também não.
	a.createWith(dentist, a.room1, 60, 90)
	a.createWith(dentist, a.room1, -30, 0)
	a.createWith(other, a.room2, 0, 60)

	// Cancelada libera o horário; falta (no_show) não.
	require.Equal(t, http.StatusOK, a.setStatus(first.ID, "cancelled").Code)
	replacement := a.createWith(dentist, a.room1, 0, 60)
	require.Equal(t, http.StatusOK, a.setStatus(replacement.ID, "no_show").Code)
	w := a.api.do("POST", "/api/v1/appointments", a.body(dentist, a.room1, 0, 60))
	assert.Equal(t, http.StatusConflict, w.Code)

	// A clínica B usa o mesmo horário sem conflito.
	f.B.create(0, 60)
}

func TestConcurrentCreateSameSlot(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	a := f.A
	const n = 5
	codes := make([]int, n)
	var wg sync.WaitGroup
	for i := range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			codes[i] = a.api.do("POST", "/api/v1/appointments", a.body(a.Dentist.ID.String(), a.room1, 0, 30)).Code
		}()
	}
	wg.Wait()
	created := 0
	for _, c := range codes {
		if c == http.StatusCreated {
			created++
		} else {
			assert.Equal(t, http.StatusConflict, c)
		}
	}
	assert.Equal(t, 1, created, "codes: %v", codes)
}

func TestUpdate(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	a := f.A
	other := testutil.NewUser(t, f.env.Pool, a.Clinic.ID, auth.Dentist)
	ap := a.create(0, 60)
	neighbor := a.create(60, 120)

	update := func(id, body string) *httptest.ResponseRecorder {
		return a.api.as(a.Reception).do("PUT", "/api/v1/appointments/"+id, body)
	}
	sched := func(dentist, room string, from, to int) string {
		return fmt.Sprintf(`{"dentist_id":%q,"room_id":%q,"starts_at":%q,"ends_at":%q,"reason":"Retorno"}`,
			dentist, room, at(from), at(to))
	}

	// Redimensionar dentro do próprio horário não conflita consigo mesma.
	w := update(ap.ID, sched(a.Dentist.ID.String(), a.room1, 0, 45))
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	got := decode[appointment](t, w)
	assert.Equal(t, at(45), got.EndsAt)
	assert.Equal(t, "Retorno", *got.Reason)
	assert.Equal(t, a.patient, got.PatientID)

	// Mover para outra sala e dentista.
	w = update(ap.ID, sched(other.ID.String(), a.room2, 30, 90))
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	got = decode[appointment](t, w)
	assert.Equal(t, other.ID.String(), got.DentistID)
	assert.Equal(t, other.Name, got.DentistName)
	assert.Equal(t, a.room2, got.RoomID)
	assert.Equal(t, "Sala 2", got.RoomName)

	// Conflito com a vizinha.
	w = update(ap.ID, sched(other.ID.String(), a.room1, 30, 90))
	require.Equal(t, http.StatusConflict, w.Code, w.Body.String())
	e := errorBody(t, w)
	assert.Equal(t, "schedule_conflict", e.Code)
	assert.Equal(t, neighbor.ID, e.Conflict.ID)

	// Validação e referências de outra clínica.
	w = update(ap.ID, sched(a.Dentist.ID.String(), f.B.room1, 0, 30))
	require.Equal(t, http.StatusUnprocessableEntity, w.Code)
	assert.Equal(t, map[string]string{"room_id": "Sala não encontrada"}, errorBody(t, w).Fields)
	w = update(ap.ID, sched(a.Dentist.ID.String(), a.room1, 30, 0))
	assert.Equal(t, http.StatusUnprocessableEntity, w.Code)

	w = update(uuid.NewString(), sched(a.Dentist.ID.String(), a.room1, 300, 330))
	assert.Equal(t, http.StatusNotFound, w.Code)

	// Status final não muda de horário.
	require.Equal(t, http.StatusOK, a.setStatus(neighbor.ID, "cancelled").Code)
	w = update(neighbor.ID, sched(a.Dentist.ID.String(), a.room1, 300, 330))
	assert.Equal(t, http.StatusConflict, w.Code)
	assert.Equal(t, "conflict", errorBody(t, w).Code)
}

func TestStatusTransitions(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	a := f.A
	ap := a.create(0, 60)

	for _, s := range []string{"confirmed", "checked_in", "in_treatment", "completed"} {
		w := a.setStatus(ap.ID, s)
		require.Equal(t, http.StatusOK, w.Code, "%s: %s", s, w.Body.String())
		got := decode[appointment](t, w)
		assert.Equal(t, s, got.Status)
		assert.Nil(t, got.CancellationReason)
	}
	for _, s := range []string{"completed", "cancelled", "scheduled"} {
		w := a.setStatus(ap.ID, s)
		assert.Equal(t, http.StatusConflict, w.Code, s)
		assert.Equal(t, "conflict", errorBody(t, w).Code)
	}

	// Cancelamento guarda o motivo e a hora da mudança.
	other := a.create(60, 120)
	w := a.api.as(a.Dentist).do("POST", "/api/v1/appointments/"+other.ID+"/status",
		`{"status":"cancelled","reason":" Paciente viajou "}`)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	got := decode[appointment](t, w)
	assert.Equal(t, "cancelled", got.Status)
	assert.Equal(t, "Paciente viajou", *got.CancellationReason)
	assert.GreaterOrEqual(t, got.StatusChangedAt, other.StatusChangedAt)

	// Motivo só no cancelamento: em outra mudança é 422 e nada muda; em
	// branco é o mesmo que ausente.
	withReason := a.create(180, 240)
	w = a.api.do("POST", "/api/v1/appointments/"+withReason.ID+"/status", `{"status":"confirmed","reason":"Confirmou"}`)
	require.Equal(t, http.StatusUnprocessableEntity, w.Code, w.Body.String())
	assert.Equal(t, map[string]string{"reason": "Só é aceito no cancelamento"}, errorBody(t, w).Fields)
	w = a.api.do("GET", "/api/v1/appointments/"+withReason.ID, "")
	assert.Equal(t, "scheduled", decode[appointment](t, w).Status)
	w = a.api.do("POST", "/api/v1/appointments/"+withReason.ID+"/status", `{"status":"confirmed","reason":"  "}`)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	assert.Nil(t, decode[appointment](t, w).CancellationReason)

	// Transições não permitidas a partir de scheduled.
	third := a.create(120, 180)
	for _, s := range []string{"scheduled", "in_treatment", "completed"} {
		assert.Equal(t, http.StatusConflict, a.setStatus(third.ID, s).Code, s)
	}
	assert.Equal(t, http.StatusOK, a.setStatus(third.ID, "checked_in").Code, "scheduled → checked_in")

	w = a.setStatus(third.ID, "desconhecido")
	require.Equal(t, http.StatusUnprocessableEntity, w.Code)
	assert.Equal(t, "Opção inválida", errorBody(t, w).Fields["status"])
	assert.Equal(t, http.StatusNotFound, a.setStatus(uuid.NewString(), "confirmed").Code)
}

func TestList(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	a := f.A
	other := testutil.NewUser(t, f.env.Pool, a.Clinic.ID, auth.Dentist).ID.String()
	p2 := a.api.createID("/api/v1/patients", `{"full_name":"Bia"}`)

	early := a.create(0, 60)
	late := a.createWith(other, a.room2, 120, 180)
	w := a.api.do("POST", "/api/v1/appointments", fmt.Sprintf(
		`{"patient_id":%q,"dentist_id":%q,"room_id":%q,"starts_at":%q,"ends_at":%q}`, p2, other, a.room1, at(60), at(90)))
	require.Equal(t, http.StatusCreated, w.Code, w.Body.String())
	mid := decode[appointment](t, w)
	require.Equal(t, http.StatusOK, a.setStatus(mid.ID, "cancelled").Code)

	assert.Equal(t, []string{early.ID, mid.ID, late.ID}, ids(a.list(rangeQuery(0, 180))), "ordem de início, inclui canceladas")
	assert.Equal(t, []string{early.ID}, ids(a.list(rangeQuery(-60, 30))), "sobreposição parcial entra")
	assert.Equal(t, []string{late.ID}, ids(a.list(rangeQuery(150, 400))))
	assert.Empty(t, a.list(rangeQuery(180, 240)), "intervalo semiaberto: termina às 180")
	assert.Empty(t, a.list(rangeQuery(-60, 0)))

	q := rangeQuery(-60, 400)
	assert.Equal(t, []string{early.ID, mid.ID}, ids(a.list(q+"&room_id="+a.room1)))
	assert.Equal(t, []string{mid.ID, late.ID}, ids(a.list(q+"&dentist_id="+other)))
	assert.Equal(t, []string{mid.ID}, ids(a.list(q+"&patient_id="+p2)))
	assert.Equal(t, []string{mid.ID}, ids(a.list(q+"&patient_id="+p2+"&room_id="+a.room1)))

	w = a.api.do("GET", "/api/v1/appointments", "")
	require.Equal(t, http.StatusUnprocessableEntity, w.Code)
	assert.Equal(t, map[string]string{"from": "Campo obrigatório", "to": "Campo obrigatório"}, errorBody(t, w).Fields)

	w = a.api.do("GET", "/api/v1/appointments"+rangeQuery(0, 31*24*60+1), "")
	require.Equal(t, http.StatusUnprocessableEntity, w.Code)
	assert.Equal(t, "Intervalo máximo de 31 dias", errorBody(t, w).Fields["to"])
	assert.Equal(t, http.StatusOK, a.api.do("GET", "/api/v1/appointments"+rangeQuery(0, 31*24*60), "").Code)

	w = a.api.do("GET", "/api/v1/appointments"+q+"&room_id=x", "")
	assert.Equal(t, http.StatusUnprocessableEntity, w.Code)
}

func TestPatientAppointments(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	a := f.A
	now := time.Now().UTC().Truncate(time.Minute)
	create := func(offset time.Duration) appointment {
		w := a.api.do("POST", "/api/v1/appointments", fmt.Sprintf(
			`{"patient_id":%q,"dentist_id":%q,"room_id":%q,"starts_at":%q,"ends_at":%q}`,
			a.patient, a.Dentist.ID, a.room1,
			now.Add(offset).Format(time.RFC3339), now.Add(offset+30*time.Minute).Format(time.RFC3339)))
		require.Equal(t, http.StatusCreated, w.Code, w.Body.String())
		return decode[appointment](t, w)
	}
	past2 := create(-48 * time.Hour)
	past1 := create(-24 * time.Hour)
	next1 := create(24 * time.Hour)
	next2 := create(48 * time.Hour)
	// Outro paciente não aparece.
	p2 := a.api.createID("/api/v1/patients", `{"full_name":"Bia"}`)
	w := a.api.do("POST", "/api/v1/appointments", fmt.Sprintf(
		`{"patient_id":%q,"dentist_id":%q,"room_id":%q,"starts_at":%q,"ends_at":%q}`,
		p2, a.Dentist.ID, a.room2, now.Add(72*time.Hour).Format(time.RFC3339), now.Add(73*time.Hour).Format(time.RFC3339)))
	require.Equal(t, http.StatusCreated, w.Code)

	type page struct {
		Data []appointment
		Meta struct{ Total int64 }
	}
	get := func(api api, query string) (*httptest.ResponseRecorder, page) {
		w := api.do("GET", "/api/v1/patients/"+a.patient+"/appointments"+query, "")
		var p page
		if w.Code == http.StatusOK {
			require.NoError(t, json.Unmarshal(w.Body.Bytes(), &p))
		}
		return w, p
	}

	w, p := get(a.api.as(a.Reception), "")
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	assert.Equal(t, []string{next1.ID, next2.ID}, ids(p.Data), "padrão upcoming, mais próximas primeiro")
	assert.EqualValues(t, 2, p.Meta.Total)

	_, p = get(a.api, "?scope=upcoming")
	assert.Equal(t, []string{next1.ID, next2.ID}, ids(p.Data))

	_, p = get(a.api, "?scope=past")
	assert.Equal(t, []string{past1.ID, past2.ID}, ids(p.Data), "mais recentes primeiro")

	_, p = get(a.api, "?scope=past&page=2&page_size=1")
	assert.Equal(t, []string{past2.ID}, ids(p.Data))
	assert.EqualValues(t, 2, p.Meta.Total)

	w, _ = get(a.api, "?scope=all")
	require.Equal(t, http.StatusUnprocessableEntity, w.Code)
	assert.Equal(t, "Deve ser upcoming ou past", errorBody(t, w).Fields["scope"])

	assert.Equal(t, http.StatusNotFound, a.api.do("GET", "/api/v1/patients/"+uuid.NewString()+"/appointments", "").Code)
	assert.Equal(t, http.StatusNotFound, a.api.do("GET", "/api/v1/patients/x/appointments", "").Code)

	// As rotas de /patients continuam atendidas pelo domínio de pacientes.
	assert.Equal(t, http.StatusOK, a.api.do("GET", "/api/v1/patients/"+a.patient, "").Code)
}

func TestIsolation(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ap := f.A.create(0, 60)
	b := f.B.api

	assert.Equal(t, http.StatusNotFound, b.do("GET", "/api/v1/appointments/"+ap.ID, "").Code)
	assert.Equal(t, http.StatusNotFound, b.do("PUT", "/api/v1/appointments/"+ap.ID, fmt.Sprintf(
		`{"dentist_id":%q,"room_id":%q,"starts_at":%q,"ends_at":%q}`, f.B.Dentist.ID, f.B.room1, at(0), at(30))).Code)
	assert.Equal(t, http.StatusNotFound, f.B.setStatus(ap.ID, "cancelled").Code)
	assert.Empty(t, f.B.list(rangeQuery(-60, 120)))
	assert.Empty(t, f.B.list(rangeQuery(-60, 120)+"&patient_id="+f.A.patient))
	assert.Equal(t, http.StatusNotFound, b.do("GET", "/api/v1/patients/"+f.A.patient+"/appointments", "").Code)

	// A consulta da A não mudou.
	w := f.A.api.do("GET", "/api/v1/appointments/"+ap.ID, "")
	require.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, ap, decode[appointment](t, w))
}
