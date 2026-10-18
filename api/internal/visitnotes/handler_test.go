//go:build integration

package visitnotes_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jardelkuhnen/odontoluna/api/internal/db"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/auth"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/logging"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/mail"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/testutil"
	"github.com/jardelkuhnen/odontoluna/api/internal/server"
)

type note struct {
	ID                  string  `json:"id"`
	AppointmentID       string  `json:"appointment_id"`
	PatientID           string  `json:"patient_id"`
	AppointmentStartsAt string  `json:"appointment_starts_at"`
	AuthorID            string  `json:"author_id"`
	AuthorName          *string `json:"author_name"`
	Body                string  `json:"body"`
	CreatedAt           string  `json:"created_at"`
	UpdatedAt           string  `json:"updated_at"`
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

// clinic é uma clínica com um paciente, uma sala e uma consulta.
type clinic struct {
	testutil.Tenant
	api         api
	patient     string
	room        string
	appointment string
}

type fixture struct {
	env  testutil.Clinics
	A, B clinic
}

// base é o início da primeira consulta de cada clínica.
var base = time.Date(2030, 3, 4, 12, 0, 0, 0, time.UTC)

func newFixture(t *testing.T) fixture {
	t.Helper()
	env := testutil.TwoClinics(t)
	h := server.New(testutil.Config(), logging.New(io.Discard), env.Pool, &mail.FakeSender{})
	setup := func(tn testutil.Tenant) clinic {
		a := api{t: t, h: h, token: tn.Admin.Token}
		c := clinic{Tenant: tn, api: a}
		c.patient = a.createID("/api/v1/patients", `{"full_name":"Paciente `+tn.Clinic.TradeName+`"}`)
		c.room = a.createID("/api/v1/rooms", `{"name":"Sala 1","color":"#3366ff"}`)
		c.appointment = c.createAppointment(c.patient, 0)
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

// createAppointment agenda 30 minutos para o paciente, hours horas depois de base.
func (c clinic) createAppointment(patient string, hours int) string {
	start := base.Add(time.Duration(hours) * time.Hour)
	return c.api.createID("/api/v1/appointments", fmt.Sprintf(
		`{"patient_id":%q,"dentist_id":%q,"room_id":%q,"starts_at":%q,"ends_at":%q}`,
		patient, c.Dentist.ID, c.room, start.Format(time.RFC3339), start.Add(30*time.Minute).Format(time.RFC3339)))
}

func notePath(appointment string) string { return "/api/v1/appointments/" + appointment + "/note" }

func notesPath(patient string) string { return "/api/v1/patients/" + patient + "/notes" }

func (a api) save(appointment, body string) note {
	a.t.Helper()
	w := a.do("PUT", notePath(appointment), `{"body":`+body+`}`)
	require.Equal(a.t, http.StatusOK, w.Code, w.Body.String())
	return decode[note](a.t, w)
}

func (a api) list(patient, query string) ([]note, int) {
	a.t.Helper()
	w := a.do("GET", notesPath(patient)+query, "")
	require.Equal(a.t, http.StatusOK, w.Code, w.Body.String())
	var env struct {
		Data []note
		Meta struct{ Total int }
	}
	require.NoError(a.t, json.Unmarshal(w.Body.Bytes(), &env))
	return env.Data, env.Meta.Total
}

func TestSaveAndGet(t *testing.T) {
	t.Parallel()
	a := newFixture(t).A
	dentist := a.api.as(a.Dentist)

	// Sem nota: 200 com data null.
	w := dentist.do("GET", notePath(a.appointment), "")
	require.Equal(t, http.StatusOK, w.Code)
	assert.JSONEq(t, `{"data":null}`, w.Body.String())

	got := dentist.save(a.appointment, `" Restauração no 36. \n"`)
	assert.Equal(t, a.appointment, got.AppointmentID)
	assert.Equal(t, a.patient, got.PatientID)
	assert.Equal(t, "2030-03-04T12:00:00Z", got.AppointmentStartsAt, "instante em UTC")
	assert.Equal(t, a.Dentist.ID.String(), got.AuthorID)
	assert.Equal(t, a.Dentist.Name, *got.AuthorName)
	assert.Equal(t, "Restauração no 36.", got.Body)

	w = a.api.do("GET", notePath(a.appointment), "")
	require.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, got, decode[note](t, w))

	// Nova gravação substitui o texto e o autor da mesma nota.
	edited := a.api.save(a.appointment, `"Restauração no 36 e 37."`)
	assert.Equal(t, got.ID, edited.ID)
	assert.Equal(t, got.CreatedAt, edited.CreatedAt)
	assert.Equal(t, "Restauração no 36 e 37.", edited.Body)
	assert.Equal(t, a.Admin.ID.String(), edited.AuthorID)
	assert.Equal(t, a.Admin.Name, *edited.AuthorName)
}

// Consulta cancelada (status final) também aceita nota.
func TestSaveOnFinalAppointment(t *testing.T) {
	t.Parallel()
	a := newFixture(t).A
	w := a.api.do("POST", "/api/v1/appointments/"+a.appointment+"/status", `{"status":"cancelled"}`)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())

	assert.Equal(t, "Paciente desmarcou.", a.api.save(a.appointment, `"Paciente desmarcou."`).Body)
}

func TestSaveValidation(t *testing.T) {
	t.Parallel()
	a := newFixture(t).A
	tests := []struct {
		name, body, wantField string
	}{
		{"sem body", `{}`, "Campo obrigatório"},
		{"vazio", `{"body":""}`, "Campo obrigatório"},
		{"só espaços", `{"body":"  \n "}`, "Campo obrigatório"},
		{"longo demais", `{"body":"` + strings.Repeat("a", 10001) + `"}`, "Deve ter no máximo 10000 caracteres"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := a.api.do("PUT", notePath(a.appointment), tt.body)
			require.Equal(t, http.StatusUnprocessableEntity, w.Code, w.Body.String())
			var env struct {
				Error struct{ Fields map[string]string }
			}
			require.NoError(t, json.Unmarshal(w.Body.Bytes(), &env))
			assert.Equal(t, map[string]string{"body": tt.wantField}, env.Error.Fields)
		})
	}

	w := a.api.do("PUT", notePath(a.appointment), `{"body":`)
	assert.Equal(t, http.StatusBadRequest, w.Code)

	w = a.api.do("GET", notePath(a.appointment), "")
	assert.JSONEq(t, `{"data":null}`, w.Body.String(), "nada gravado")

	// O limite vale para o texto sem os espaços das pontas.
	limit := strings.Repeat("a", 10000)
	w = a.api.do("PUT", notePath(a.appointment), `{"body":"  `+limit+` \n"}`)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	assert.Equal(t, limit, decode[note](t, w).Body)
}

// Autor que não é mais da clínica: a nota continua visível, sem author_name,
// e a próxima gravação atualiza a mesma nota em vez de criar outra.
func TestAuthorLeftClinic(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	a := f.A
	u := testutil.NewUser(t, f.env.Pool, a.Clinic.ID, auth.Dentist)
	saved := a.api.as(testutil.User{User: u, Token: testutil.Token(t, u)}).save(a.appointment, `"Nota"`)
	_, err := f.env.Pool.Exec(context.Background(),
		"update users set clinic_id = $1 where id = $2", f.B.Clinic.ID, u.ID)
	require.NoError(t, err)

	w := a.api.do("GET", notePath(a.appointment), "")
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	got := decode[note](t, w)
	assert.Equal(t, saved.ID, got.ID)
	assert.Equal(t, u.ID.String(), got.AuthorID)
	assert.Nil(t, got.AuthorName, "nome de usuário de outra clínica não aparece")
	assert.Equal(t, "Nota", got.Body)
	notes, total := a.api.list(a.patient, "")
	assert.Equal(t, 1, total)
	assert.Equal(t, saved.ID, notes[0].ID)

	edited := a.api.save(a.appointment, `"Nota revisada"`)
	assert.Equal(t, saved.ID, edited.ID)
	assert.Equal(t, saved.CreatedAt, edited.CreatedAt)
	assert.Equal(t, a.Admin.Name, *edited.AuthorName)
}

func TestNotFound(t *testing.T) {
	t.Parallel()
	a := newFixture(t).A
	for _, r := range []struct{ method, path, body string }{
		{"GET", notePath(uuid.NewString()), ""},
		{"PUT", notePath(uuid.NewString()), `{"body":"x"}`},
		{"GET", notePath("nao-e-uuid"), ""},
		{"PUT", notePath("nao-e-uuid"), `{"body":"x"}`},
		{"GET", notesPath(uuid.NewString()), ""},
		{"GET", notesPath("nao-e-uuid"), ""},
	} {
		assert.Equal(t, http.StatusNotFound, a.api.do(r.method, r.path, r.body).Code, r.method+" "+r.path)
	}
}

func TestPatientNotes(t *testing.T) {
	t.Parallel()
	a := newFixture(t).A
	other := a.api.createID("/api/v1/patients", `{"full_name":"Outro paciente"}`)
	older := a.createAppointment(a.patient, -48)
	newer := a.createAppointment(a.patient, 24)
	a.createAppointment(a.patient, 48) // sem nota
	a.api.save(a.createAppointment(other, 2), `"De outro paciente"`)

	dentist := a.api.as(a.Dentist)
	dentist.save(a.appointment, `"Meio"`)
	dentist.save(older, `"Antiga"`)
	dentist.save(newer, `"Recente"`)

	got, total := dentist.list(a.patient, "")
	assert.Equal(t, 3, total)
	bodies := make([]string, len(got))
	for i, n := range got {
		bodies[i] = n.Body
		assert.Equal(t, a.patient, n.PatientID)
	}
	assert.Equal(t, []string{"Recente", "Meio", "Antiga"}, bodies, "consulta mais recente primeiro")

	got, total = dentist.list(a.patient, "?page=2&page_size=2")
	assert.Equal(t, 3, total)
	require.Len(t, got, 1)
	assert.Equal(t, "Antiga", got[0].Body)

	empty := a.api.createID("/api/v1/patients", `{"full_name":"Sem notas"}`)
	w := a.api.do("GET", notesPath(empty), "")
	require.Equal(t, http.StatusOK, w.Code)
	assert.JSONEq(t, `{"data":[],"meta":{"page":1,"page_size":20,"total":0}}`, w.Body.String())

	w = a.api.do("GET", notesPath(a.patient)+"?page_size=101", "")
	assert.Equal(t, http.StatusUnprocessableEntity, w.Code)
}

// Recepção não lê nem grava notas (AGENTS.md §7).
func TestReceptionForbidden(t *testing.T) {
	t.Parallel()
	a := newFixture(t).A
	a.api.save(a.appointment, `"Nota"`)
	reception := a.api.as(a.Reception)
	for _, r := range []struct{ method, path, body string }{
		{"GET", notePath(a.appointment), ""},
		{"PUT", notePath(a.appointment), `{"body":"Alterada"}`},
		{"GET", notesPath(a.patient), ""},
	} {
		assert.Equal(t, http.StatusForbidden, reception.do(r.method, r.path, r.body).Code, r.method+" "+r.path)
	}

	w := a.api.do("GET", notePath(a.appointment), "")
	assert.Equal(t, "Nota", decode[note](t, w).Body, "nada alterado")
}

func TestRequiresAuthentication(t *testing.T) {
	t.Parallel()
	a := newFixture(t).A
	anon := a.api
	anon.token = ""
	for _, r := range []struct{ method, path string }{
		{"GET", notePath(a.appointment)},
		{"PUT", notePath(a.appointment)},
		{"GET", notesPath(a.patient)},
	} {
		assert.Equal(t, http.StatusUnauthorized, anon.do(r.method, r.path, `{"body":"x"}`).Code, r.method+" "+r.path)
	}
}

func TestIsolation(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	saved := f.A.api.save(f.A.appointment, `"Nota da A"`)
	f.B.api.save(f.B.appointment, `"Nota da B"`)

	for _, b := range []api{f.B.api, f.B.api.as(f.B.Dentist)} {
		assert.Equal(t, http.StatusNotFound, b.do("GET", notePath(f.A.appointment), "").Code)
		assert.Equal(t, http.StatusNotFound, b.do("PUT", notePath(f.A.appointment), `{"body":"Da B"}`).Code)
		assert.Equal(t, http.StatusNotFound, b.do("GET", notesPath(f.A.patient), "").Code)
	}
	got, total := f.B.api.list(f.B.patient, "")
	assert.Equal(t, 1, total)
	assert.Equal(t, "Nota da B", got[0].Body)

	// A nota da A não mudou.
	w := f.A.api.do("GET", notePath(f.A.appointment), "")
	require.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, saved, decode[note](t, w))
}

// A FK composta impede no banco nota de uma clínica em consulta de outra,
// mesmo que um bug no service deixe passar.
func TestNoteMustMatchAppointmentClinic(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	err := db.New(f.env.Pool).UpsertVisitNote(context.Background(), db.UpsertVisitNoteParams{
		ClinicID: f.B.Clinic.ID, AppointmentID: uuid.MustParse(f.A.appointment),
		AuthorID: f.B.Dentist.ID, Body: "Da B",
	})
	var pgErr *pgconn.PgError
	require.ErrorAs(t, err, &pgErr)
	assert.Equal(t, "23503", pgErr.Code, "foreign_key_violation")
	assert.Equal(t, "visit_notes_clinic_id_appointment_id_fkey", pgErr.ConstraintName)
}
