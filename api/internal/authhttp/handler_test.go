//go:build integration

package authhttp_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jardelkuhnen/odontoluna/api/internal/platform/auth"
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

type session struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	ExpiresIn    int    `json:"expires_in"`
	User         struct {
		ID    string  `json:"id"`
		Name  string  `json:"name"`
		Email string  `json:"email"`
		Role  string  `json:"role"`
		CRO   *string `json:"cro"`
	} `json:"user"`
}

func decode[T any](t *testing.T, w *httptest.ResponseRecorder) T {
	t.Helper()
	var env struct{ Data T }
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &env), w.Body.String())
	return env.Data
}

func errorCode(t *testing.T, w *httptest.ResponseRecorder) string {
	t.Helper()
	var env struct {
		Error struct{ Code string }
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &env), w.Body.String())
	return env.Error.Code
}

func (a api) login(email, password string) *httptest.ResponseRecorder {
	return a.do("POST", "/api/v1/auth/login", "", `{"email":"`+email+`","password":"`+password+`"}`)
}

func TestLogin(t *testing.T) {
	t.Parallel()
	env := testutil.TwoClinics(t)
	a := newAPI(t, env)
	dentist := env.A.Dentist

	w := a.login(strings.ToUpper(dentist.Email), testutil.Password)

	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	s := decode[session](t, w)
	assert.NotEmpty(t, s.AccessToken)
	assert.NotEmpty(t, s.RefreshToken)
	assert.Equal(t, 900, s.ExpiresIn)
	assert.Equal(t, dentist.ID.String(), s.User.ID)
	assert.Equal(t, dentist.Name, s.User.Name)
	assert.Equal(t, dentist.Email, s.User.Email)
	assert.Equal(t, "dentist", s.User.Role)
	assert.Equal(t, dentist.Cro, s.User.CRO)
	assert.NotContains(t, w.Body.String(), "password", "hash da senha nunca sai na resposta")

	me := a.do("GET", "/api/v1/me", s.AccessToken, "")
	assert.Equal(t, http.StatusOK, me.Code, "o access token do login abre rotas autenticadas")
}

func TestLoginRejected(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	env := testutil.TwoClinics(t)
	a := newAPI(t, env)
	_, err := env.Pool.Exec(ctx, "update users set active = false where id = $1", env.A.Reception.ID)
	require.NoError(t, err)
	_, err = env.Pool.Exec(ctx, "update users set email_verified_at = null where id = $1", env.A.Dentist.ID)
	require.NoError(t, err)

	tests := []struct {
		name, email, password string
		wantStatus            int
		wantCode              string
	}{
		{"senha errada", env.A.Admin.Email, "errada", 401, "invalid_credentials"},
		{"e-mail inexistente", "ninguem@example.com", testutil.Password, 401, "invalid_credentials"},
		{"usuário inativo", env.A.Reception.Email, testutil.Password, 401, "user_inactive"},
		{"inativo com senha errada não revela o estado", env.A.Reception.Email, "errada", 401, "invalid_credentials"},
		{"e-mail não verificado", env.A.Dentist.Email, testutil.Password, 401, "email_not_verified"},
		{"e-mail inválido", "nao-e-email", testutil.Password, 422, "validation_error"},
		{"sem senha", env.A.Admin.Email, "", 422, "validation_error"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := a.login(tt.email, tt.password)
			assert.Equal(t, tt.wantStatus, w.Code, w.Body.String())
			assert.Equal(t, tt.wantCode, errorCode(t, w))
		})
	}

	w := a.do("POST", "/api/v1/auth/login", "", `{"email":`)
	assert.Equal(t, http.StatusBadRequest, w.Code)
}

func TestRefreshRotates(t *testing.T) {
	t.Parallel()
	env := testutil.TwoClinics(t)
	a := newAPI(t, env)
	first := decode[session](t, a.login(env.A.Admin.Email, testutil.Password))

	w := a.do("POST", "/api/v1/auth/refresh", "", `{"refresh_token":"`+first.RefreshToken+`"}`)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	second := decode[session](t, w)
	assert.NotEqual(t, first.RefreshToken, second.RefreshToken)
	assert.Equal(t, env.A.Admin.ID.String(), second.User.ID)
	assert.Equal(t, 900, second.ExpiresIn)
	assert.Equal(t, http.StatusOK, a.do("GET", "/api/v1/me", second.AccessToken, "").Code)

	old := a.do("POST", "/api/v1/auth/refresh", "", `{"refresh_token":"`+first.RefreshToken+`"}`)
	assert.Equal(t, http.StatusUnauthorized, old.Code, "o token antigo deixa de valer")
	assert.Equal(t, "invalid_refresh_token", errorCode(t, old))

	unknown := a.do("POST", "/api/v1/auth/refresh", "", `{"refresh_token":"nao-existe"}`)
	assert.Equal(t, http.StatusUnauthorized, unknown.Code)
	assert.Equal(t, "invalid_refresh_token", errorCode(t, unknown))

	empty := a.do("POST", "/api/v1/auth/refresh", "", `{"refresh_token":""}`)
	assert.Equal(t, http.StatusUnprocessableEntity, empty.Code)
	assert.Equal(t, "validation_error", errorCode(t, empty))
}

func TestLogout(t *testing.T) {
	t.Parallel()
	env := testutil.TwoClinics(t)
	a := newAPI(t, env)
	s := decode[session](t, a.login(env.A.Admin.Email, testutil.Password))
	body := `{"refresh_token":"` + s.RefreshToken + `"}`

	w := a.do("POST", "/api/v1/auth/logout", "", body)
	assert.Equal(t, http.StatusNoContent, w.Code)
	assert.Empty(t, w.Body.String())

	w = a.do("POST", "/api/v1/auth/refresh", "", body)
	assert.Equal(t, http.StatusUnauthorized, w.Code, "depois do logout o refresh não vale")

	assert.Equal(t, http.StatusNoContent, a.do("POST", "/api/v1/auth/logout", "", body).Code, "logout repetido")
	assert.Equal(t, http.StatusNoContent, a.do("POST", "/api/v1/auth/logout", "", `{"refresh_token":"nao-existe"}`).Code)
	assert.Equal(t, http.StatusUnprocessableEntity, a.do("POST", "/api/v1/auth/logout", "", `{}`).Code)
}

type me struct {
	User struct {
		ID    string  `json:"id"`
		Name  string  `json:"name"`
		Email string  `json:"email"`
		Role  string  `json:"role"`
		CRO   *string `json:"cro"`
	} `json:"user"`
	Clinic struct {
		ID        string `json:"id"`
		TradeName string `json:"trade_name"`
	} `json:"clinic"`
}

// Isolamento (AGENTS.md §6): cada token só enxerga a própria clínica.
func TestMe(t *testing.T) {
	t.Parallel()
	env := testutil.TwoClinics(t)
	a := newAPI(t, env)

	for name, tt := range map[string]struct {
		user   testutil.User
		tenant testutil.Tenant
	}{
		"clínica A": {env.A.Dentist, env.A},
		"clínica B": {env.B.Reception, env.B},
	} {
		t.Run(name, func(t *testing.T) {
			w := a.do("GET", "/api/v1/me", tt.user.Token, "")

			require.Equal(t, http.StatusOK, w.Code, w.Body.String())
			got := decode[me](t, w)
			assert.Equal(t, tt.user.ID.String(), got.User.ID)
			assert.Equal(t, tt.user.Name, got.User.Name)
			assert.Equal(t, tt.user.Email, got.User.Email)
			assert.Equal(t, tt.user.Role, got.User.Role)
			assert.Equal(t, tt.user.Cro, got.User.CRO)
			assert.Equal(t, tt.tenant.Clinic.ID.String(), got.Clinic.ID)
			assert.Equal(t, tt.tenant.Clinic.TradeName, got.Clinic.TradeName)
		})
	}
}

// Um token com o usuário de uma clínica e o clinic_id de outra (assinado
// com o segredo certo) não acessa nada: o usuário não existe na outra.
func TestMeWithMismatchedClinic(t *testing.T) {
	t.Parallel()
	env := testutil.TwoClinics(t)
	a := newAPI(t, env)
	token, err := auth.NewJWT([]byte(testutil.JWTSecret)).Issue(auth.Claims{
		UserID: env.A.Admin.ID, ClinicID: env.B.Clinic.ID, Role: auth.Admin,
	}, time.Now())
	require.NoError(t, err)

	w := a.do("GET", "/api/v1/me", token, "")

	assert.Equal(t, http.StatusNotFound, w.Code, w.Body.String())
}

func TestMeUnauthenticated(t *testing.T) {
	t.Parallel()
	env := testutil.TwoClinics(t)
	a := newAPI(t, env)
	forged, err := auth.NewJWT([]byte("outro-segredo-com-mais-de-32-bytes!!")).Issue(auth.Claims{
		UserID: env.A.Admin.ID, ClinicID: env.A.Clinic.ID, Role: auth.Admin,
	}, time.Now())
	require.NoError(t, err)

	for name, token := range map[string]string{"sem token": "", "segredo errado": forged, "lixo": "abc"} {
		t.Run(name, func(t *testing.T) {
			w := a.do("GET", "/api/v1/me", token, "")
			assert.Equal(t, http.StatusUnauthorized, w.Code)
			assert.Equal(t, "unauthorized", errorCode(t, w))
		})
	}
}
