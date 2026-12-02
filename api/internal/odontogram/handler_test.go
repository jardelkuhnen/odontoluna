//go:build integration

package odontogram_test

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jardelkuhnen/odontoluna/api/internal/platform/logging"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/mail"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/testutil"
	"github.com/jardelkuhnen/odontoluna/api/internal/server"
)

type mark struct {
	ID      string  `json:"id"`
	Tooth   int     `json:"tooth"`
	Surface *string `json:"surface"`
	Kind    string  `json:"kind"`
	Status  string  `json:"status"`
}

type event struct {
	Tooth         int     `json:"tooth"`
	Surface       *string `json:"surface"`
	Kind          string  `json:"kind"`
	FromStatus    *string `json:"from_status"`
	ToStatus      *string `json:"to_status"`
	AppointmentID *string `json:"appointment_id"`
	CreatedBy     string  `json:"created_by"`
	AuthorName    *string `json:"author_name"`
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

// clinic é uma clínica com um paciente e uma consulta dele.
type clinic struct {
	testutil.Tenant
	api         api
	patient     string
	appointment string
}

type fixture struct {
	env  testutil.Clinics
	A, B clinic
}

var base = time.Date(2030, 3, 4, 12, 0, 0, 0, time.UTC)

func newFixture(t *testing.T) fixture {
	t.Helper()
	env := testutil.TwoClinics(t)
	h := server.New(testutil.Config(), logging.New(io.Discard), env.Pool, &mail.FakeSender{})
	setup := func(tn testutil.Tenant) clinic {
		a := api{t: t, h: h, token: tn.Admin.Token}
		c := clinic{Tenant: tn, api: a}
		c.patient = a.createID("/api/v1/patients", `{"full_name":"Paciente `+tn.Clinic.TradeName+`"}`)
		room := a.createID("/api/v1/rooms", `{"name":"Sala 1","color":"#3366ff"}`)
		c.appointment = c.createAppointment(room, c.patient)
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

func (c clinic) createAppointment(room, patient string) string {
	return c.api.createID("/api/v1/appointments", fmt.Sprintf(
		`{"patient_id":%q,"dentist_id":%q,"room_id":%q,"starts_at":%q,"ends_at":%q}`,
		patient, c.Dentist.ID, room, base.Format(time.RFC3339), base.Add(30*time.Minute).Format(time.RFC3339)))
}

func odontogramPath(patient string) string { return "/api/v1/patients/" + patient + "/odontogram" }

func marksPath(patient string) string { return odontogramPath(patient) + "/marks" }

func historyPath(patient string, tooth int) string {
	return fmt.Sprintf("%s/teeth/%d/history", odontogramPath(patient), tooth)
}

// body monta o corpo de PUT /marks; surface vazia vira null.
func body(tooth int, surface, kind, status string) string {
	s := "null"
	if surface != "" {
		s = fmt.Sprintf("%q", surface)
	}
	return fmt.Sprintf(`{"tooth":%d,"surface":%s,"kind":%q,"status":%q}`, tooth, s, kind, status)
}

func (a api) set(patient string, tooth int, surface, kind, status string) mark {
	a.t.Helper()
	w := a.do("PUT", marksPath(patient), body(tooth, surface, kind, status))
	require.Equal(a.t, http.StatusOK, w.Code, w.Body.String())
	return decode[mark](a.t, w)
}

func (a api) marks(patient string) []mark {
	a.t.Helper()
	w := a.do("GET", odontogramPath(patient), "")
	require.Equal(a.t, http.StatusOK, w.Code, w.Body.String())
	return decode[[]mark](a.t, w)
}

func (a api) history(patient string, tooth int) []event {
	a.t.Helper()
	w := a.do("GET", historyPath(patient, tooth), "")
	require.Equal(a.t, http.StatusOK, w.Code, w.Body.String())
	return decode[[]event](a.t, w)
}

func performPath(patient, markID string) string { return marksPath(patient) + "/" + markID + "/perform" }

func str(s string) *string { return &s }

func errFields(t *testing.T, w *httptest.ResponseRecorder) map[string]string {
	t.Helper()
	var env struct {
		Error struct{ Fields map[string]string }
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &env), w.Body.String())
	return env.Error.Fields
}

func TestSetAndList(t *testing.T) {
	t.Parallel()
	a := newFixture(t).A
	dentist := a.api.as(a.Dentist)

	assert.Empty(t, dentist.marks(a.patient), "paciente novo: todos presentes")

	cavity := dentist.set(a.patient, 16, "occlusal", "cavity", "planned")
	assert.Equal(t, mark{ID: cavity.ID, Tooth: 16, Surface: str("occlusal"), Kind: "cavity", Status: "planned"}, cavity)
	dentist.set(a.patient, 36, "", "crown", "existing")
	dentist.set(a.patient, 11, "", "bracket", "existing")
	dentist.set(a.patient, 55, "mesial", "restoration", "existing")

	got := dentist.marks(a.patient)
	require.Len(t, got, 4)
	assert.Equal(t, []int{11, 16, 36, 55}, []int{got[0].Tooth, got[1].Tooth, got[2].Tooth, got[3].Tooth})
	assert.Nil(t, got[0].Surface, "dente inteiro: surface null")

	// Recepção lê.
	assert.Len(t, a.api.as(a.Reception).marks(a.patient), 4)
}

// Marcar um planejado como feito o converte em existente, na mesma marcação.
func TestPlannedBecomesExisting(t *testing.T) {
	t.Parallel()
	a := newFixture(t).A
	planned := a.api.set(a.patient, 16, "occlusal", "cavity", "planned")
	done := a.api.set(a.patient, 16, "occlusal", "cavity", "existing")
	assert.Equal(t, planned.ID, done.ID)
	assert.Equal(t, "existing", done.Status)

	got := a.api.marks(a.patient)
	require.Len(t, got, 1)
	assert.Equal(t, "existing", got[0].Status)

	h := a.api.history(a.patient, 16)
	require.Len(t, h, 2)
	assert.Equal(t, "planned", *h[0].FromStatus, "mais recente primeiro")
	assert.Equal(t, "existing", *h[0].ToStatus)
	assert.Nil(t, h[1].FromStatus)
	assert.Equal(t, "planned", *h[1].ToStatus)
}

// "Marcar como realizado": a planejada vira existente, mesma face e tipo, com
// o evento planned → existing e a consulta no histórico.
func TestPerform(t *testing.T) {
	t.Parallel()
	a := newFixture(t).A
	dentist := a.api.as(a.Dentist)
	cavity := dentist.set(a.patient, 16, "occlusal", "cavity", "planned")
	crown := dentist.set(a.patient, 16, "", "crown", "planned")

	w := dentist.do("POST", performPath(a.patient, cavity.ID), fmt.Sprintf(`{"appointment_id":%q}`, a.appointment))
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	assert.Equal(t, mark{ID: cavity.ID, Tooth: 16, Surface: str("occlusal"), Kind: "cavity", Status: "existing"}, decode[mark](t, w))

	h := dentist.history(a.patient, 16)
	require.Len(t, h, 3)
	assert.Equal(t, event{
		Tooth: 16, Surface: str("occlusal"), Kind: "cavity", FromStatus: str("planned"), ToStatus: str("existing"),
		AppointmentID: &a.appointment, CreatedBy: a.Dentist.ID.String(), AuthorName: &a.Dentist.Name,
	}, h[0], "mais recente primeiro")

	// Sem corpo (ou corpo sem consulta): o evento fica sem consulta.
	w = a.api.do("POST", performPath(a.patient, crown.ID), "")
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	assert.Equal(t, mark{ID: crown.ID, Tooth: 16, Kind: "crown", Status: "existing"}, decode[mark](t, w))
	h = dentist.history(a.patient, 16)
	require.Len(t, h, 4)
	assert.Nil(t, h[0].AppointmentID)
	assert.Equal(t, "crown", h[0].Kind)

	got := dentist.marks(a.patient)
	require.Len(t, got, 2)
	for _, m := range got {
		assert.Equal(t, "existing", m.Status, m.Kind)
	}

	other := dentist.set(a.patient, 26, "mesial", "restoration", "planned")
	w = dentist.do("POST", performPath(a.patient, other.ID), `{}`)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	assert.Nil(t, dentist.history(a.patient, 26)[0].AppointmentID)
}

// Só a planejada é realizada: a existente é 409, sem evento nem mudança.
func TestPerformRequiresPlanned(t *testing.T) {
	t.Parallel()
	a := newFixture(t).A
	planned := a.api.set(a.patient, 16, "occlusal", "cavity", "planned")
	existing := a.api.set(a.patient, 36, "", "crown", "existing")
	require.Equal(t, http.StatusOK, a.api.do("POST", performPath(a.patient, planned.ID), "").Code)

	for name, id := range map[string]string{"já realizada": planned.ID, "existente": existing.ID} {
		w := a.api.do("POST", performPath(a.patient, id), "")
		require.Equal(t, http.StatusConflict, w.Code, name+": "+w.Body.String())
		assert.Contains(t, w.Body.String(), "Só uma marcação planejada pode ser marcada como realizada", name)
	}
	assert.Len(t, a.api.history(a.patient, 16), 2, "planejada e realizada, nada a mais")
	assert.Len(t, a.api.history(a.patient, 36), 1)
}

func TestPerformInvalid(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	a := f.A
	m := a.api.set(a.patient, 16, "occlusal", "cavity", "planned")
	other := a.api.createID("/api/v1/patients", `{"full_name":"Outro paciente"}`)
	otherMark := a.api.set(other, 16, "occlusal", "cavity", "planned")

	for name, r := range map[string]struct{ patient, mark, appointment string }{
		"de outro paciente": {other, otherMark.ID, a.appointment},
		"de outra clínica":  {a.patient, m.ID, f.B.appointment},
		"inexistente":       {a.patient, m.ID, uuid.NewString()},
	} {
		w := a.api.do("POST", performPath(r.patient, r.mark), fmt.Sprintf(`{"appointment_id":%q}`, r.appointment))
		require.Equal(t, http.StatusUnprocessableEntity, w.Code, name+": "+w.Body.String())
		assert.Contains(t, errFields(t, w), "appointment_id", name)
	}
	assert.Equal(t, "planned", a.api.marks(other)[0].Status)
	assert.Equal(t, http.StatusBadRequest, a.api.do("POST", performPath(a.patient, m.ID), `{"appointment_id":`).Code)
	assert.Equal(t, http.StatusBadRequest, a.api.do("POST", performPath(a.patient, m.ID), `{"appointment_id":"x"}`).Code)

	// Marcação de outro paciente da mesma clínica, inexistente ou id inválido: 404.
	for _, path := range []string{
		performPath(other, m.ID),
		performPath(a.patient, uuid.NewString()),
		performPath(a.patient, "nao-e-uuid"),
		performPath("nao-e-uuid", m.ID),
	} {
		assert.Equal(t, http.StatusNotFound, a.api.do("POST", path, "").Code, path)
	}
	got := a.api.marks(a.patient)
	require.Len(t, got, 1)
	assert.Equal(t, "planned", got[0].Status, "nada alterado")
	assert.Len(t, a.api.history(a.patient, 16), 1, "sem evento")
}

func TestSetSameStatusIsNoop(t *testing.T) {
	t.Parallel()
	a := newFixture(t).A
	first := a.api.set(a.patient, 16, "occlusal", "cavity", "planned")
	again := a.api.set(a.patient, 16, "occlusal", "cavity", "planned")
	assert.Equal(t, first, again)
	assert.Len(t, a.api.history(a.patient, 16), 1, "sem evento repetido")
}

func TestStateReplacesState(t *testing.T) {
	t.Parallel()
	a := newFixture(t).A
	a.api.set(a.patient, 36, "", "crown", "existing")
	a.api.set(a.patient, 36, "", "implant", "existing")

	got := a.api.marks(a.patient)
	require.Len(t, got, 1)
	assert.Equal(t, "implant", got[0].Kind)

	h := a.api.history(a.patient, 36)
	require.Len(t, h, 3, "coroa criada, coroa removida, implante criado")
	kinds := []string{}
	for _, e := range h {
		kinds = append(kinds, e.Kind)
	}
	assert.ElementsMatch(t, []string{"implant", "crown", "crown"}, kinds)

	// Bráquete e banda também são exclusivos; estado e aparelho convivem.
	a.api.set(a.patient, 11, "", "bracket", "existing")
	a.api.set(a.patient, 11, "", "band", "existing")
	a.api.set(a.patient, 11, "", "crown", "existing")
	var kindsOf11 []string
	for _, m := range a.api.marks(a.patient) {
		if m.Tooth == 11 {
			kindsOf11 = append(kindsOf11, m.Kind)
		}
	}
	assert.ElementsMatch(t, []string{"band", "crown"}, kindsOf11)
}

func TestAbsentToothRules(t *testing.T) {
	t.Parallel()
	a := newFixture(t).A
	a.api.set(a.patient, 18, "", "absent", "existing")

	for _, b := range []string{
		body(18, "mesial", "cavity", "planned"),
		body(18, "", "bracket", "existing"),
	} {
		w := a.api.do("PUT", marksPath(a.patient), b)
		assert.Equal(t, http.StatusConflict, w.Code, b)
	}

	a.api.set(a.patient, 17, "distal", "restoration", "existing")
	w := a.api.do("PUT", marksPath(a.patient), body(17, "", "absent", "existing"))
	assert.Equal(t, http.StatusConflict, w.Code, "dente com face não vira ausente")
	assert.Len(t, a.api.marks(a.patient), 2, "nada alterado")
}

func TestSetValidation(t *testing.T) {
	t.Parallel()
	a := newFixture(t).A
	tests := []struct {
		name string
		body string
		want map[string]string
	}{
		{"dente inexistente", body(19, "", "crown", "existing"), map[string]string{"tooth": "Dente inválido"}},
		{"decíduo fora da faixa", body(56, "", "crown", "existing"), map[string]string{"tooth": "Dente inválido"}},
		{"sem dente", `{"kind":"crown","status":"existing"}`, map[string]string{"tooth": "Dente inválido"}},
		{"tipo inválido", body(11, "", "filling", "existing"), map[string]string{"kind": "Tipo de marcação inválido"}},
		{"situação inválida", body(11, "", "crown", "done"), map[string]string{"status": "Situação inválida"}},
		{"cárie sem face", body(11, "", "cavity", "planned"), map[string]string{"surface": "Informe a face do dente"}},
		{"coroa com face", body(11, "mesial", "crown", "existing"), map[string]string{"surface": "Este tipo de marcação vale para o dente inteiro"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := a.api.do("PUT", marksPath(a.patient), tt.body)
			require.Equal(t, http.StatusUnprocessableEntity, w.Code, w.Body.String())
			assert.Equal(t, tt.want, errFields(t, w))
		})
	}
	assert.Equal(t, http.StatusBadRequest, a.api.do("PUT", marksPath(a.patient), `{"tooth":`).Code)
	assert.Empty(t, a.api.marks(a.patient), "nada gravado")
}

func TestRemove(t *testing.T) {
	t.Parallel()
	a := newFixture(t).A
	m := a.api.set(a.patient, 16, "occlusal", "cavity", "planned")

	w := a.api.do("DELETE", marksPath(a.patient)+"/"+m.ID, "")
	require.Equal(t, http.StatusNoContent, w.Code, w.Body.String())
	assert.Empty(t, a.api.marks(a.patient))

	h := a.api.history(a.patient, 16)
	require.Len(t, h, 2)
	assert.Equal(t, "planned", *h[0].FromStatus)
	assert.Nil(t, h[0].ToStatus, "removida")

	assert.Equal(t, http.StatusNotFound, a.api.do("DELETE", marksPath(a.patient)+"/"+m.ID, "").Code, "já removida")
	assert.Equal(t, http.StatusNotFound, a.api.do("DELETE", marksPath(a.patient)+"/nao-e-uuid", "").Code)
}

func TestHistoryAuthorAndAppointment(t *testing.T) {
	t.Parallel()
	a := newFixture(t).A
	dentist := a.api.as(a.Dentist)
	req := fmt.Sprintf(`{"tooth":16,"surface":"mesial","kind":"restoration","status":"existing","appointment_id":%q}`, a.appointment)
	require.Equal(t, http.StatusOK, dentist.do("PUT", marksPath(a.patient), req).Code)
	a.api.set(a.patient, 16, "distal", "cavity", "planned")

	h := dentist.history(a.patient, 16)
	require.Len(t, h, 2)
	assert.Equal(t, a.Admin.Name, *h[0].AuthorName, "mais recente primeiro")
	assert.Nil(t, h[0].AppointmentID)
	assert.Equal(t, a.Dentist.ID.String(), h[1].CreatedBy)
	assert.Equal(t, a.Dentist.Name, *h[1].AuthorName)
	assert.Equal(t, a.appointment, *h[1].AppointmentID)

	assert.Empty(t, dentist.history(a.patient, 17), "outro dente: sem histórico")

	// A consulta apagada com ?appointment_id também é registrada.
	m := dentist.marks(a.patient)[0]
	w := dentist.do("DELETE", marksPath(a.patient)+"/"+m.ID+"?appointment_id="+a.appointment, "")
	require.Equal(t, http.StatusNoContent, w.Code, w.Body.String())
	assert.Equal(t, a.appointment, *dentist.history(a.patient, 16)[0].AppointmentID)

	w = dentist.do("GET", historyPath(a.patient, 16)+"?page=2&page_size=2", "")
	require.Equal(t, http.StatusOK, w.Code)
	assert.Len(t, decode[[]event](t, w), 1, "3 eventos, página 2 de 2")

	assert.Equal(t, http.StatusUnprocessableEntity, dentist.do("GET", historyPath(a.patient, 19), "").Code)
	assert.Equal(t, http.StatusUnprocessableEntity, dentist.do("GET", odontogramPath(a.patient)+"/teeth/abc/history", "").Code)
}

func TestAppointmentMustBelongToPatient(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	a := f.A
	other := a.api.createID("/api/v1/patients", `{"full_name":"Outro paciente"}`)

	for name, id := range map[string]string{
		"de outro paciente": a.appointment,
		"de outra clínica":  f.B.appointment,
		"inexistente":       uuid.NewString(),
	} {
		patient := a.patient
		if name == "de outro paciente" {
			patient = other
		}
		req := fmt.Sprintf(`{"tooth":16,"kind":"crown","status":"existing","appointment_id":%q}`, id)
		w := a.api.do("PUT", marksPath(patient), req)
		require.Equal(t, http.StatusUnprocessableEntity, w.Code, name+": "+w.Body.String())
		assert.Contains(t, errFields(t, w), "appointment_id", name)
	}
	assert.Empty(t, a.api.marks(a.patient))
	assert.Empty(t, a.api.marks(other))
}

func TestNotFound(t *testing.T) {
	t.Parallel()
	a := newFixture(t).A
	for _, r := range []struct{ method, path, body string }{
		{"GET", odontogramPath(uuid.NewString()), ""},
		{"GET", odontogramPath("nao-e-uuid"), ""},
		{"PUT", marksPath(uuid.NewString()), body(11, "", "crown", "existing")},
		{"PUT", marksPath("nao-e-uuid"), body(11, "", "crown", "existing")},
		{"DELETE", marksPath(uuid.NewString()) + "/" + uuid.NewString(), ""},
		{"GET", historyPath(uuid.NewString(), 11), ""},
	} {
		assert.Equal(t, http.StatusNotFound, a.api.do(r.method, r.path, r.body).Code, r.method+" "+r.path)
	}
}

// Recepção só visualiza (AGENTS.md §7).
func TestReceptionReadOnly(t *testing.T) {
	t.Parallel()
	a := newFixture(t).A
	m := a.api.set(a.patient, 16, "occlusal", "cavity", "planned")
	reception := a.api.as(a.Reception)

	assert.Equal(t, http.StatusOK, reception.do("GET", odontogramPath(a.patient), "").Code)
	assert.Equal(t, http.StatusOK, reception.do("GET", historyPath(a.patient, 16), "").Code)
	for _, r := range []struct{ method, path, body string }{
		{"PUT", marksPath(a.patient), body(16, "occlusal", "cavity", "existing")},
		{"DELETE", marksPath(a.patient) + "/" + m.ID, ""},
		{"POST", performPath(a.patient, m.ID), ""},
	} {
		assert.Equal(t, http.StatusForbidden, reception.do(r.method, r.path, r.body).Code, r.method+" "+r.path)
	}
	got := a.api.marks(a.patient)
	require.Len(t, got, 1)
	assert.Equal(t, "planned", got[0].Status, "nada alterado")
	assert.Len(t, a.api.history(a.patient, 16), 1, "sem evento")
}

func TestRequiresAuthentication(t *testing.T) {
	t.Parallel()
	a := newFixture(t).A
	anon := a.api
	anon.token = ""
	for _, r := range []struct{ method, path string }{
		{"GET", odontogramPath(a.patient)},
		{"GET", historyPath(a.patient, 16)},
		{"PUT", marksPath(a.patient)},
		{"DELETE", marksPath(a.patient) + "/" + uuid.NewString()},
		{"POST", performPath(a.patient, uuid.NewString())},
	} {
		assert.Equal(t, http.StatusUnauthorized, anon.do(r.method, r.path, "{}").Code, r.method+" "+r.path)
	}
}

// A clínica B não lê, altera nem remove o odontograma da A (AGENTS.md §6).
func TestIsolation(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	m := f.A.api.set(f.A.patient, 16, "occlusal", "cavity", "planned")
	f.B.api.set(f.B.patient, 26, "", "crown", "existing")

	for _, b := range []api{f.B.api, f.B.api.as(f.B.Dentist)} {
		assert.Equal(t, http.StatusNotFound, b.do("GET", odontogramPath(f.A.patient), "").Code)
		assert.Equal(t, http.StatusNotFound, b.do("GET", historyPath(f.A.patient, 16), "").Code)
		assert.Equal(t, http.StatusNotFound, b.do("PUT", marksPath(f.A.patient), body(16, "occlusal", "cavity", "existing")).Code)
		assert.Equal(t, http.StatusNotFound, b.do("DELETE", marksPath(f.A.patient)+"/"+m.ID, "").Code)
		// Marcação da A com o paciente da B na URL.
		assert.Equal(t, http.StatusNotFound, b.do("DELETE", marksPath(f.B.patient)+"/"+m.ID, "").Code)
		assert.Equal(t, http.StatusNotFound, b.do("POST", performPath(f.A.patient, m.ID), "").Code)
		assert.Equal(t, http.StatusNotFound, b.do("POST", performPath(f.B.patient, m.ID), "").Code)
	}
	got := f.B.api.marks(f.B.patient)
	require.Len(t, got, 1)
	assert.Equal(t, 26, got[0].Tooth)
	assert.Empty(t, f.B.api.history(f.B.patient, 16))

	// A marcação da A não mudou.
	got = f.A.api.marks(f.A.patient)
	require.Len(t, got, 1)
	assert.Equal(t, m, got[0])
	assert.Len(t, f.A.api.history(f.A.patient, 16), 1)
}
