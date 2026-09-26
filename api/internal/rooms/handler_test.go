//go:build integration

package rooms_test

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jardelkuhnen/odontoluna/api/internal/platform/logging"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/mail"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/testutil"
	"github.com/jardelkuhnen/odontoluna/api/internal/server"
)

type room struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Color    string `json:"color"`
	Position int32  `json:"position"`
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

func (a api) do(method, path, body string) *httptest.ResponseRecorder {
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

func (a api) create(body string) room {
	a.t.Helper()
	w := a.do("POST", "/api/v1/rooms", body)
	require.Equal(a.t, http.StatusCreated, w.Code, w.Body.String())
	return decode[room](a.t, w)
}

func (a api) list() []room {
	a.t.Helper()
	w := a.do("GET", "/api/v1/rooms", "")
	require.Equal(a.t, http.StatusOK, w.Code, w.Body.String())
	return decode[[]room](a.t, w)
}

func names(rs []room) []string {
	out := make([]string, len(rs))
	for i, r := range rs {
		out[i] = r.Name
	}
	return out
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

func TestCRUD(t *testing.T) {
	t.Parallel()
	env := testutil.TwoClinics(t)
	a := newAPI(t, env)

	assert.Empty(t, a.list())
	sala1 := a.create(`{"name":" Sala 1 ","color":"#1A2B3C"}`)
	assert.Equal(t, "Sala 1", sala1.Name)
	assert.Equal(t, "#1a2b3c", sala1.Color)
	assert.Equal(t, int32(0), sala1.Position, "primeira sala na posição 0")
	sala2 := a.create(`{"name":"Sala 2","color":"#abc"}`)
	assert.Equal(t, int32(1), sala2.Position, "sem posição, vai para o fim")
	assert.Equal(t, "#aabbcc", sala2.Color)
	raiox := a.create(`{"name":"Raio-X","color":"#ffffff","position":0}`)
	assert.Equal(t, int32(0), raiox.Position)

	assert.Equal(t, []string{"Raio-X", "Sala 1", "Sala 2"}, names(a.list()), "ordem: posição, depois nome")

	w := a.do("PUT", "/api/v1/rooms/"+sala2.ID, `{"name":"Consultório 2","color":"#000000","position":0}`)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	updated := decode[room](t, w)
	assert.Equal(t, room{ID: sala2.ID, Name: "Consultório 2", Color: "#000000", Position: 0}, updated)
	assert.Equal(t, []string{"Consultório 2", "Raio-X", "Sala 1"}, names(a.list()))

	w = a.do("DELETE", "/api/v1/rooms/"+sala1.ID, "")
	assert.Equal(t, http.StatusNoContent, w.Code)
	assert.Empty(t, w.Body.String())
	assert.Equal(t, []string{"Consultório 2", "Raio-X"}, names(a.list()), "arquivada some da lista")

	assert.Equal(t, http.StatusNotFound, a.do("DELETE", "/api/v1/rooms/"+sala1.ID, "").Code, "já arquivada")
	assert.Equal(t, http.StatusNotFound, a.do("PUT", "/api/v1/rooms/"+sala1.ID, `{"name":"x","color":"#000000","position":0}`).Code)
	assert.Equal(t, http.StatusNotFound, a.do("DELETE", "/api/v1/rooms/nao-e-uuid", "").Code)
}

func TestDuplicateName(t *testing.T) {
	t.Parallel()
	env := testutil.TwoClinics(t)
	a := newAPI(t, env)
	sala := a.create(`{"name":"Sala 1","color":"#000000"}`)
	outra := a.create(`{"name":"Sala 2","color":"#000000"}`)

	for _, name := range []string{"Sala 1", "sala 1", " SALA 1 "} {
		w := a.do("POST", "/api/v1/rooms", `{"name":"`+name+`","color":"#000000"}`)
		assert.Equal(t, http.StatusConflict, w.Code, name)
		code, _ := errorBody(t, w)
		assert.Equal(t, "conflict", code)
	}
	w := a.do("PUT", "/api/v1/rooms/"+outra.ID, `{"name":"SALA 1","color":"#000000","position":1}`)
	assert.Equal(t, http.StatusConflict, w.Code, "no update também")

	w = a.do("PUT", "/api/v1/rooms/"+sala.ID, `{"name":"Sala 1","color":"#ffffff","position":0}`)
	assert.Equal(t, http.StatusOK, w.Code, "manter o próprio nome não conflita")

	require.Equal(t, http.StatusNoContent, a.do("DELETE", "/api/v1/rooms/"+sala.ID, "").Code)
	a.create(`{"name":"Sala 1","color":"#000000"}`) // nome livre depois de arquivar

	b := a.as(env.B.Admin).create(`{"name":"Sala 2","color":"#000000"}`)
	assert.Equal(t, "Sala 2", b.Name, "outra clínica pode usar o mesmo nome")
}

func TestValidation(t *testing.T) {
	t.Parallel()
	env := testutil.TwoClinics(t)
	a := newAPI(t, env)
	sala := a.create(`{"name":"Sala","color":"#000000"}`)
	tests := []struct {
		name, method, path, body, field, message string
	}{
		{"sem nome", "POST", "/api/v1/rooms", `{"color":"#000000"}`, "name", "Campo obrigatório"},
		{"nome em branco", "POST", "/api/v1/rooms", `{"name":"  ","color":"#000000"}`, "name", "Campo obrigatório"},
		{"nome longo", "POST", "/api/v1/rooms", `{"name":"` + strings.Repeat("a", 51) + `","color":"#000000"}`, "name", "Deve ter no máximo 50 caracteres"},
		{"sem cor", "POST", "/api/v1/rooms", `{"name":"X"}`, "color", "Campo obrigatório"},
		{"cor inválida", "POST", "/api/v1/rooms", `{"name":"X","color":"azul"}`, "color", "Cor inválida"},
		{"posição negativa", "POST", "/api/v1/rooms", `{"name":"X","color":"#000000","position":-1}`, "position", "Deve ser no mínimo 0"},
		{"update sem posição", "PUT", "/api/v1/rooms/" + sala.ID, `{"name":"X","color":"#000000"}`, "position", "Campo obrigatório"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := a.do(tt.method, tt.path, tt.body)
			assert.Equal(t, http.StatusUnprocessableEntity, w.Code, w.Body.String())
			_, fields := errorBody(t, w)
			assert.Equal(t, tt.message, fields[tt.field], "fields: %v", fields)
		})
	}
}

// Leitura para todos; criar, alterar e arquivar só admin (AGENTS.md §7).
func TestRoles(t *testing.T) {
	t.Parallel()
	env := testutil.TwoClinics(t)
	a := newAPI(t, env)
	sala := a.create(`{"name":"Sala","color":"#000000"}`)

	for _, u := range []testutil.User{env.A.Dentist, env.A.Reception} {
		other := a.as(u)
		assert.Equal(t, []string{"Sala"}, names(other.list()), u.Role)
		for _, tt := range []struct{ method, path, body string }{
			{"POST", "/api/v1/rooms", `{"name":"Nova","color":"#000000"}`},
			{"PUT", "/api/v1/rooms/" + sala.ID, `{"name":"Nova","color":"#000000","position":0}`},
			{"DELETE", "/api/v1/rooms/" + sala.ID, ""},
		} {
			w := other.do(tt.method, tt.path, tt.body)
			assert.Equal(t, http.StatusForbidden, w.Code, "%s %s %s", u.Role, tt.method, tt.path)
		}
	}
	assert.Equal(t, []string{"Sala"}, names(a.list()), "nada mudou")
}

// Isolamento (AGENTS.md §6): a clínica B não lista, altera nem arquiva
// salas da A.
func TestIsolation(t *testing.T) {
	t.Parallel()
	env := testutil.TwoClinics(t)
	a := newAPI(t, env)
	sala := a.create(`{"name":"Sala da A","color":"#000000"}`)
	b := a.as(env.B.Admin)

	assert.Empty(t, b.list())
	assert.Equal(t, http.StatusNotFound, b.do("PUT", "/api/v1/rooms/"+sala.ID, `{"name":"Invasor","color":"#ffffff","position":0}`).Code)
	assert.Equal(t, http.StatusNotFound, b.do("DELETE", "/api/v1/rooms/"+sala.ID, "").Code)

	b.create(`{"name":"Sala da B","color":"#000000"}`)
	assert.Equal(t, []string{"Sala da A"}, names(a.list()), "nada mudou na A")
	assert.Equal(t, int32(0), b.list()[0].Position, "posição automática conta só as salas da própria clínica")
}
