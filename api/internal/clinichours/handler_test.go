//go:build integration

package clinichours_test

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jardelkuhnen/odontoluna/api/internal/platform/logging"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/mail"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/testutil"
	"github.com/jardelkuhnen/odontoluna/api/internal/server"
)

const path = "/api/v1/clinic/hours"

type hour struct {
	Weekday  int    `json:"weekday"`
	OpensAt  string `json:"opens_at"`
	ClosesAt string `json:"closes_at"`
}

type api struct {
	t     *testing.T
	h     http.Handler
	token string
}

func newAPI(t *testing.T, env testutil.Clinics) api {
	return api{t: t, h: server.New(testutil.Config(), logging.New(io.Discard), env.Pool, &mail.FakeSender{}), token: env.A.Admin.Token}
}

func (a api) as(u testutil.User) api { a.token = u.Token; return a }

func (a api) do(method, body string) *httptest.ResponseRecorder {
	a.t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+a.token)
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

func (a api) get() []hour {
	a.t.Helper()
	w := a.do("GET", "")
	require.Equal(a.t, http.StatusOK, w.Code, w.Body.String())
	return decode[[]hour](a.t, w)
}

func (a api) put(body string) []hour {
	a.t.Helper()
	w := a.do("PUT", body)
	require.Equal(a.t, http.StatusOK, w.Code, w.Body.String())
	return decode[[]hour](a.t, w)
}

func errorBody(t *testing.T, w *httptest.ResponseRecorder) (string, map[string]string) {
	t.Helper()
	var env struct {
		Error struct {
			Code   string
			Fields map[string]string
		}
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &env), w.Body.String())
	return env.Error.Code, env.Error.Fields
}

const week = `{"hours":[
	{"weekday":2,"opens_at":"13:00","closes_at":"18:00"},
	{"weekday":1,"opens_at":"13:00","closes_at":"18:00"},
	{"weekday":1,"opens_at":"08:00","closes_at":"12:00"},
	{"weekday":6,"opens_at":"08:00","closes_at":"12:00"}
]}`

func TestReplaceWeek(t *testing.T) {
	t.Parallel()
	env := testutil.TwoClinics(t)
	a := newAPI(t, env)

	w := a.do("GET", "")
	require.Equal(t, http.StatusOK, w.Code)
	assert.JSONEq(t, `{"data":[]}`, w.Body.String(), "sem horário cadastrado: lista vazia")

	want := []hour{
		{1, "08:00", "12:00"}, {1, "13:00", "18:00"}, {2, "13:00", "18:00"}, {6, "08:00", "12:00"},
	}
	assert.Equal(t, want, a.put(week), "ordem: dia, depois abertura")
	assert.Equal(t, want, a.get())

	got := a.put(`{"hours":[{"weekday":0,"opens_at":"09:00","closes_at":"12:00"},{"weekday":0,"opens_at":"12:00","closes_at":"13:00"}]}`)
	assert.Equal(t, []hour{{0, "09:00", "12:00"}, {0, "12:00", "13:00"}}, got, "substitui a semana inteira; faixas encostadas valem")
	assert.Equal(t, got, a.get())

	assert.Empty(t, a.put(`{"hours":[]}`), "lista vazia apaga tudo")
	assert.Empty(t, a.get())
}

// Faixas do mesmo dia não se sobrepõem; a semana anterior fica como estava.
func TestOverlap(t *testing.T) {
	t.Parallel()
	env := testutil.TwoClinics(t)
	a := newAPI(t, env)
	before := a.put(week)

	w := a.do("PUT", `{"hours":[
		{"weekday":1,"opens_at":"08:00","closes_at":"12:00"},
		{"weekday":2,"opens_at":"08:00","closes_at":"12:00"},
		{"weekday":1,"opens_at":"11:00","closes_at":"14:00"}
	]}`)
	assert.Equal(t, http.StatusUnprocessableEntity, w.Code, w.Body.String())
	code, fields := errorBody(t, w)
	assert.Equal(t, "validation_error", code)
	assert.Equal(t, map[string]string{"hours[2].opens_at": "Sobrepõe outra faixa do mesmo dia"}, fields)
	assert.Equal(t, before, a.get(), "nada mudou")
}

func TestValidation(t *testing.T) {
	t.Parallel()
	env := testutil.TwoClinics(t)
	a := newAPI(t, env)
	tests := []struct {
		name, body, field, message string
	}{
		{"sem hours", `{}`, "hours", "Campo obrigatório"},
		{"sem dia", `{"hours":[{"opens_at":"08:00","closes_at":"12:00"}]}`, "hours[0].weekday", "Campo obrigatório"},
		{"dia 7", `{"hours":[{"weekday":7,"opens_at":"08:00","closes_at":"12:00"}]}`, "hours[0].weekday", "Deve ser no máximo 6"},
		{"dia negativo", `{"hours":[{"weekday":-1,"opens_at":"08:00","closes_at":"12:00"}]}`, "hours[0].weekday", "Deve ser no mínimo 0"},
		{"sem abertura", `{"hours":[{"weekday":1,"closes_at":"12:00"}]}`, "hours[0].opens_at", "Campo obrigatório"},
		{"horário inválido", `{"hours":[{"weekday":1,"opens_at":"8h","closes_at":"12:00"}]}`, "hours[0].opens_at", "Horário inválido"},
		{"fecha antes de abrir", `{"hours":[{"weekday":1,"opens_at":"12:00","closes_at":"08:00"}]}`, "hours[0].closes_at", "Deve ser depois da abertura"},
		{"faixas demais", `{"hours":[` + strings.Repeat(`{"weekday":1,"opens_at":"08:00","closes_at":"09:00"},`, 70) + `{"weekday":1,"opens_at":"08:00","closes_at":"09:00"}]}`, "hours", "Deve ter no máximo 70 itens"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := a.do("PUT", tt.body)
			assert.Equal(t, http.StatusUnprocessableEntity, w.Code, w.Body.String())
			_, fields := errorBody(t, w)
			assert.Equal(t, tt.message, fields[tt.field], "fields: %v", fields)
		})
	}
	assert.Equal(t, http.StatusBadRequest, a.do("PUT", `[]`).Code, "corpo que não é objeto")
}

// Leitura para todos; trocar a semana só admin (AGENTS.md §7).
func TestRoles(t *testing.T) {
	t.Parallel()
	env := testutil.TwoClinics(t)
	a := newAPI(t, env)
	want := a.put(week)

	for _, u := range []testutil.User{env.A.Dentist, env.A.Reception} {
		other := a.as(u)
		assert.Equal(t, want, other.get(), u.Role)
		w := other.do("PUT", `{"hours":[]}`)
		assert.Equal(t, http.StatusForbidden, w.Code, u.Role)
	}
	assert.Equal(t, want, a.get(), "nada mudou")

	a.token = ""
	assert.Equal(t, http.StatusUnauthorized, a.do("GET", "").Code)
}

// Isolamento (AGENTS.md §6): a clínica B não lê nem altera o horário da A.
func TestIsolation(t *testing.T) {
	t.Parallel()
	env := testutil.TwoClinics(t)
	a := newAPI(t, env)
	want := a.put(week)
	b := a.as(env.B.Admin)

	assert.Empty(t, b.get())
	bWeek := b.put(`{"hours":[{"weekday":3,"opens_at":"10:00","closes_at":"11:00"}]}`)
	assert.Equal(t, []hour{{3, "10:00", "11:00"}}, bWeek)
	assert.Equal(t, want, a.get(), "trocar a semana da B não mexe na A")

	b.put(`{"hours":[]}`)
	assert.Equal(t, want, a.get(), "apagar a semana da B não mexe na A")
}

// Trocas simultâneas da semana não se misturam: no fim fica uma delas
// inteira, sem faixas sobrepostas vindas das duas.
func TestConcurrentReplace(t *testing.T) {
	t.Parallel()
	env := testutil.TwoClinics(t)
	a := newAPI(t, env)

	const n = 8
	var wg sync.WaitGroup
	for i := range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			body := fmt.Sprintf(`{"hours":[{"weekday":1,"opens_at":"08:%02d","closes_at":"12:00"},{"weekday":2,"opens_at":"08:00","closes_at":"12:00"}]}`, i)
			w := a.do("PUT", body)
			assert.Equal(t, http.StatusOK, w.Code, w.Body.String())
		}()
	}
	wg.Wait()

	got := a.get()
	require.Len(t, got, 2, "%v", got)
	assert.Equal(t, 1, got[0].Weekday)
	assert.Equal(t, hour{2, "08:00", "12:00"}, got[1])
}
