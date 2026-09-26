//go:build integration

package users_test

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

type api struct {
	t *testing.T
	h http.Handler
}

func newAPI(t *testing.T, env testutil.Clinics) api {
	return api{t: t, h: server.New(testutil.Config(), logging.New(io.Discard), env.Pool, &mail.FakeSender{})}
}

func (a api) do(method, path, token, body string) *httptest.ResponseRecorder {
	a.t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	w := httptest.NewRecorder()
	a.h.ServeHTTP(w, req)
	return w
}

type user struct {
	ID     string  `json:"id"`
	Name   string  `json:"name"`
	Email  string  `json:"email"`
	Role   string  `json:"role"`
	CRO    *string `json:"cro"`
	Active bool    `json:"active"`
}

type meta struct {
	Page     int   `json:"page"`
	PageSize int   `json:"page_size"`
	Total    int64 `json:"total"`
}

func decode[T any](t *testing.T, w *httptest.ResponseRecorder) T {
	t.Helper()
	var env struct{ Data T }
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &env), w.Body.String())
	return env.Data
}

type apiError struct {
	Code   string
	Fields map[string]string
}

func decodeError(t *testing.T, w *httptest.ResponseRecorder) apiError {
	t.Helper()
	var env struct{ Error apiError }
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &env), w.Body.String())
	return env.Error
}

func TestCreateUser(t *testing.T) {
	t.Parallel()
	env := testutil.TwoClinics(t)
	a := newAPI(t, env)
	admin := env.A.Admin.Token

	w := a.do("POST", "/api/v1/users", admin,
		`{"name":"Dra. Ana","email":"Ana@Example.com","role":"dentist","cro":"CRO-SP 1","password":"senha-forte"}`)
	require.Equal(t, http.StatusCreated, w.Code, w.Body.String())
	got := decode[user](t, w)
	assert.NotEmpty(t, got.ID)
	assert.Equal(t, user{ID: got.ID, Name: "Dra. Ana", Email: "ana@example.com", Role: "dentist", CRO: cro("CRO-SP 1"), Active: true}, got)
	assert.NotContains(t, w.Body.String(), "password")

	t.Run("o novo usuário entra", func(t *testing.T) {
		w := a.do("POST", "/api/v1/auth/login", "", `{"email":"ana@example.com","password":"senha-forte"}`)
		assert.Equal(t, http.StatusOK, w.Code, w.Body.String())
	})

	t.Run("e-mail repetido", func(t *testing.T) {
		w := a.do("POST", "/api/v1/users", admin,
			`{"name":"Outra","email":"ana@example.com","role":"reception","password":"senha-forte"}`)
		assert.Equal(t, http.StatusConflict, w.Code, w.Body.String())
	})

	for name, tt := range map[string]struct {
		body   string
		fields []string
	}{
		"dentista sem CRO": {`{"name":"D","email":"d@example.com","role":"dentist","password":"senha-forte"}`, []string{"cro"}},
		"papel inválido":   {`{"name":"D","email":"d@example.com","role":"owner","password":"senha-forte"}`, []string{"role"}},
		"campos faltando":  {`{}`, []string{"name", "email", "role", "password"}},
		"senha curta":      {`{"name":"D","email":"d@example.com","role":"admin","password":"curta"}`, []string{"password"}},
		"e-mail inválido":  {`{"name":"D","email":"d","role":"admin","password":"senha-forte"}`, []string{"email"}},
	} {
		t.Run(name, func(t *testing.T) {
			w := a.do("POST", "/api/v1/users", admin, tt.body)
			require.Equal(t, http.StatusUnprocessableEntity, w.Code, w.Body.String())
			e := decodeError(t, w)
			assert.Equal(t, "validation_error", e.Code)
			for _, f := range tt.fields {
				assert.Contains(t, e.Fields, f)
			}
		})
	}

	t.Run("JSON malformado", func(t *testing.T) {
		w := a.do("POST", "/api/v1/users", admin, `{`)
		assert.Equal(t, http.StatusBadRequest, w.Code)
	})
}

func TestListUsers(t *testing.T) {
	t.Parallel()
	env := testutil.TwoClinics(t)
	a := newAPI(t, env)

	w := a.do("GET", "/api/v1/users?page_size=2", env.A.Admin.Token, "")
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	var body struct {
		Data []user
		Meta meta
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
	assert.Len(t, body.Data, 2)
	assert.Equal(t, meta{Page: 1, PageSize: 2, Total: 3}, body.Meta)

	w = a.do("GET", "/api/v1/users?q="+env.A.Dentist.Email, env.A.Admin.Token, "")
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	found := decode[[]user](t, w)
	require.Len(t, found, 1)
	assert.Equal(t, env.A.Dentist.ID.String(), found[0].ID)

	w = a.do("GET", "/api/v1/users?page=0", env.A.Admin.Token, "")
	assert.Equal(t, http.StatusUnprocessableEntity, w.Code)
}

func TestUpdateUser(t *testing.T) {
	t.Parallel()
	env := testutil.TwoClinics(t)
	a := newAPI(t, env)
	path := "/api/v1/users/" + env.A.Reception.ID.String()

	w := a.do("PUT", path, env.A.Admin.Token, `{"name":"Recepção Nova","email":"rec@example.com","role":"reception"}`)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	assert.Equal(t, user{
		ID: env.A.Reception.ID.String(), Name: "Recepção Nova", Email: "rec@example.com", Role: "reception", Active: true,
	}, decode[user](t, w))

	w = a.do("GET", path, env.A.Admin.Token, "")
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	assert.Equal(t, "Recepção Nova", decode[user](t, w).Name)

	w = a.do("PUT", path, env.A.Admin.Token, `{"name":"X","email":"rec@example.com","role":"dentist"}`)
	assert.Equal(t, http.StatusUnprocessableEntity, w.Code, "dentista sem CRO")

	w = a.do("PUT", "/api/v1/users/"+env.A.Admin.ID.String(), env.A.Admin.Token,
		`{"name":"X","email":"`+env.A.Admin.Email+`","role":"dentist","cro":"1"}`)
	assert.Equal(t, http.StatusConflict, w.Code, "admin não remove o próprio papel")
}

func TestDeactivateActivateUser(t *testing.T) {
	t.Parallel()
	env := testutil.TwoClinics(t)
	a := newAPI(t, env)
	path := "/api/v1/users/" + env.A.Dentist.ID.String()

	w := a.do("POST", path+"/deactivate", env.A.Admin.Token, "")
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	assert.False(t, decode[user](t, w).Active)

	w = a.do("POST", "/api/v1/auth/login", "", `{"email":"`+env.A.Dentist.Email+`","password":"`+testutil.Password+`"}`)
	assert.Equal(t, http.StatusUnauthorized, w.Code, "desativado não entra")

	w = a.do("POST", path+"/activate", env.A.Admin.Token, "")
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	assert.True(t, decode[user](t, w).Active)

	w = a.do("POST", "/api/v1/users/"+env.A.Admin.ID.String()+"/deactivate", env.A.Admin.Token, "")
	assert.Equal(t, http.StatusConflict, w.Code, "admin não desativa a si mesmo")
	assert.Equal(t, "conflict", decodeError(t, w).Code)
}

func TestProfessionals(t *testing.T) {
	t.Parallel()
	env := testutil.TwoClinics(t)
	a := newAPI(t, env)

	for name, token := range map[string]string{
		"admin": env.A.Admin.Token, "dentista": env.A.Dentist.Token, "recepção": env.A.Reception.Token,
	} {
		t.Run(name, func(t *testing.T) {
			w := a.do("GET", "/api/v1/professionals", token, "")
			require.Equal(t, http.StatusOK, w.Code, w.Body.String())
			got := decode[[]map[string]any](t, w)
			assert.Equal(t, []map[string]any{{
				"id": env.A.Dentist.ID.String(), "name": env.A.Dentist.Name, "cro": *env.A.Dentist.Cro,
			}}, got)
		})
	}
}

// Papel (AGENTS.md §7): equipe é só do admin; sem token, 401.
func TestUsersRoles(t *testing.T) {
	t.Parallel()
	env := testutil.TwoClinics(t)
	a := newAPI(t, env)
	id := env.A.Dentist.ID.String()
	routes := []struct{ method, path, body string }{
		{"GET", "/api/v1/users", ""},
		{"POST", "/api/v1/users", `{"name":"X","email":"x@example.com","role":"admin","password":"senha-forte"}`},
		{"GET", "/api/v1/users/" + id, ""},
		{"PUT", "/api/v1/users/" + id, `{"name":"X","email":"x@example.com","role":"dentist","cro":"1"}`},
		{"POST", "/api/v1/users/" + id + "/deactivate", ""},
		{"POST", "/api/v1/users/" + id + "/activate", ""},
	}
	for _, r := range routes {
		t.Run(r.method+" "+r.path, func(t *testing.T) {
			for name, token := range map[string]string{"dentista": env.A.Dentist.Token, "recepção": env.A.Reception.Token} {
				w := a.do(r.method, r.path, token, r.body)
				assert.Equal(t, http.StatusForbidden, w.Code, name)
			}
			w := a.do(r.method, r.path, "", r.body)
			assert.Equal(t, http.StatusUnauthorized, w.Code)
		})
	}

	w := a.do("GET", "/api/v1/professionals", "", "")
	assert.Equal(t, http.StatusUnauthorized, w.Code)
}

// Isolamento (AGENTS.md §6): o admin da clínica B não vê nem altera a equipe da A.
func TestUsersIsolation(t *testing.T) {
	t.Parallel()
	env := testutil.TwoClinics(t)
	a := newAPI(t, env)
	tokenB := env.B.Admin.Token
	id := env.A.Dentist.ID.String()

	for _, r := range []struct{ method, path, body string }{
		{"GET", "/api/v1/users/" + id, ""},
		{"PUT", "/api/v1/users/" + id, `{"name":"Invasor","email":"invasor@example.com","role":"dentist","cro":"1"}`},
		{"POST", "/api/v1/users/" + id + "/deactivate", ""},
		{"POST", "/api/v1/users/" + env.A.Admin.ID.String() + "/deactivate", ""},
		{"POST", "/api/v1/users/" + id + "/activate", ""},
		{"GET", "/api/v1/users/nao-e-uuid", ""},
	} {
		t.Run(r.method+" "+r.path, func(t *testing.T) {
			w := a.do(r.method, r.path, tokenB, r.body)
			assert.Equal(t, http.StatusNotFound, w.Code, w.Body.String())
		})
	}

	w := a.do("GET", "/api/v1/users/"+id, env.A.Admin.Token, "")
	require.Equal(t, http.StatusOK, w.Code)
	got := decode[user](t, w)
	assert.Equal(t, env.A.Dentist.Name, got.Name, "não alterado")
	assert.True(t, got.Active, "não desativado")

	w = a.do("GET", "/api/v1/users?q="+env.A.Dentist.Email, tokenB, "")
	require.Equal(t, http.StatusOK, w.Code)
	assert.Empty(t, decode[[]user](t, w))

	w = a.do("GET", "/api/v1/users", tokenB, "")
	require.Equal(t, http.StatusOK, w.Code)
	for _, u := range decode[[]user](t, w) {
		assert.NotContains(t, []string{env.A.Admin.ID.String(), env.A.Dentist.ID.String(), env.A.Reception.ID.String()}, u.ID)
	}

	w = a.do("GET", "/api/v1/professionals", env.B.Reception.Token, "")
	require.Equal(t, http.StatusOK, w.Code)
	pros := decode[[]user](t, w)
	require.Len(t, pros, 1)
	assert.Equal(t, env.B.Dentist.ID.String(), pros[0].ID)
}
