//go:build integration

package signup_test

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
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
	t    *testing.T
	h    http.Handler
	mail *mail.FakeSender
}

func newAPI(t *testing.T, env testutil.Clinics) api {
	sender := &mail.FakeSender{}
	return api{t: t, h: server.New(testutil.Config(), logging.New(io.Discard), env.Pool, sender), mail: sender}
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

func (a api) post(path, body string) *httptest.ResponseRecorder {
	return a.do("POST", "/api/v1/auth"+path, "", body)
}

var tokenRe = regexp.MustCompile(`\?token=([^\s"]+)`)

func (a api) lastToken() string {
	a.t.Helper()
	sent := a.mail.Sent()
	require.NotEmpty(a.t, sent)
	m := tokenRe.FindStringSubmatch(sent[len(sent)-1].Text)
	require.NotNil(a.t, m)
	token, err := url.QueryUnescape(m[1])
	require.NoError(a.t, err)
	return token
}

type apiError struct {
	Code   string            `json:"code"`
	Fields map[string]string `json:"fields"`
}

func decodeError(t *testing.T, w *httptest.ResponseRecorder) apiError {
	t.Helper()
	var env struct{ Error apiError }
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &env), w.Body.String())
	return env.Error
}

func signupBody(email string) string {
	return `{"clinic":{"trade_name":"Sorriso","document_type":"cnpj","document":"11.222.333/0001-81"},
		"admin":{"name":"Ana","email":"` + email + `","password":"senha-segura"}}`
}

func (a api) login(email, password string) *httptest.ResponseRecorder {
	return a.post("/login", `{"email":"`+email+`","password":"`+password+`"}`)
}

// Fluxo completo: cadastro → login barrado → confirmação → login → a
// clínica nova só enxerga os próprios dados.
func TestSignupFlow(t *testing.T) {
	t.Parallel()
	env := testutil.TwoClinics(t)
	a := newAPI(t, env)

	w := a.post("/signup", signupBody("ana@example.com"))

	require.Equal(t, http.StatusCreated, w.Code, w.Body.String())
	var created struct {
		Data struct {
			Clinic struct {
				ID        string `json:"id"`
				TradeName string `json:"trade_name"`
			} `json:"clinic"`
			Admin struct {
				ID    string `json:"id"`
				Name  string `json:"name"`
				Email string `json:"email"`
			} `json:"admin"`
		}
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &created))
	assert.Equal(t, "Sorriso", created.Data.Clinic.TradeName)
	assert.Equal(t, "ana@example.com", created.Data.Admin.Email)
	assert.NotContains(t, w.Body.String(), "password")

	w = a.login("ana@example.com", "senha-segura")
	assert.Equal(t, http.StatusUnauthorized, w.Code)
	assert.Equal(t, "email_not_verified", decodeError(t, w).Code)

	token := a.lastToken()
	w = a.post("/verify-email", `{"token":"`+token+`"}`)
	assert.Equal(t, http.StatusNoContent, w.Code, w.Body.String())
	assert.Empty(t, w.Body.String())

	w = a.post("/verify-email", `{"token":"`+token+`"}`)
	assert.Equal(t, http.StatusUnprocessableEntity, w.Code)
	assert.Equal(t, "token_used", decodeError(t, w).Code)

	w = a.login("ana@example.com", "senha-segura")
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	var session struct {
		Data struct {
			AccessToken string `json:"access_token"`
		}
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &session))

	// Isolamento (AGENTS.md §6): a clínica nova não vê a equipe da A.
	w = a.do("GET", "/api/v1/users", session.Data.AccessToken, "")
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	var list struct {
		Data []struct {
			ID string `json:"id"`
		}
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &list))
	require.Len(t, list.Data, 1)
	assert.Equal(t, created.Data.Admin.ID, list.Data[0].ID)
	w = a.do("GET", "/api/v1/users/"+env.A.Admin.ID.String(), session.Data.AccessToken, "")
	assert.Equal(t, http.StatusNotFound, w.Code)
}

func TestSignupErrors(t *testing.T) {
	t.Parallel()
	env := testutil.TwoClinics(t)
	a := newAPI(t, env)

	tests := []struct {
		name       string
		body       string
		wantStatus int
		wantCode   string
		wantFields map[string]string
	}{
		{"e-mail duplicado", signupBody(env.B.Reception.Email), 409, "conflict", nil},
		{"corpo vazio", `{}`, 422, "validation_error", map[string]string{
			"clinic.trade_name":    "Campo obrigatório",
			"clinic.document_type": "Campo obrigatório",
			"clinic.document":      "Campo obrigatório",
			"admin.name":           "Campo obrigatório",
			"admin.email":          "Campo obrigatório",
			"admin.password":       "Campo obrigatório",
		}},
		{"senha curta e CPF inválido", `{"clinic":{"trade_name":"X","document_type":"cpf","document":"123"},
			"admin":{"name":"Ana","email":"ana@example.com","password":"1234567"}}`, 422, "validation_error",
			map[string]string{"admin.password": "Deve ter no mínimo 8 caracteres"}},
		{"CPF inválido", `{"clinic":{"trade_name":"X","document_type":"cpf","document":"123"},
			"admin":{"name":"Ana","email":"ana@example.com","password":"12345678"}}`, 422, "validation_error",
			map[string]string{"clinic.document": "CPF inválido"}},
		{"tipo de documento inválido", `{"clinic":{"trade_name":"X","document_type":"rg","document":"123"},
			"admin":{"name":"Ana","email":"ana@example.com","password":"12345678"}}`, 422, "validation_error",
			map[string]string{"clinic.document_type": "Opção inválida"}},
		{"JSON malformado", `{"clinic":`, 400, "bad_request", nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := a.post("/signup", tt.body)
			assert.Equal(t, tt.wantStatus, w.Code, w.Body.String())
			got := decodeError(t, w)
			assert.Equal(t, tt.wantCode, got.Code)
			assert.Equal(t, tt.wantFields, got.Fields)
		})
	}
	assert.Empty(t, a.mail.Sent())
}

func TestVerifyEmailErrors(t *testing.T) {
	t.Parallel()
	a := newAPI(t, testutil.TwoClinics(t))

	w := a.post("/verify-email", `{"token":"nao-existe"}`)
	assert.Equal(t, http.StatusUnprocessableEntity, w.Code)
	assert.Equal(t, "invalid_token", decodeError(t, w).Code)

	w = a.post("/verify-email", `{}`)
	assert.Equal(t, http.StatusUnprocessableEntity, w.Code)
	assert.Equal(t, map[string]string{"token": "Campo obrigatório"}, decodeError(t, w).Fields)
}

// resend-verification e forgot-password respondem 204 exista ou não a conta.
func TestEmailEndpointsDoNotRevealAccounts(t *testing.T) {
	t.Parallel()
	env := testutil.TwoClinics(t)
	a := newAPI(t, env)

	for _, path := range []string{"/resend-verification", "/forgot-password"} {
		for _, email := range []string{"ninguem@example.com", env.A.Admin.Email} {
			w := a.post(path, `{"email":"`+email+`"}`)
			assert.Equal(t, http.StatusNoContent, w.Code, path+" "+email)
			assert.Empty(t, w.Body.String())
		}
		w := a.post(path, `{"email":"nao-e-email"}`)
		assert.Equal(t, http.StatusUnprocessableEntity, w.Code)
		assert.Equal(t, map[string]string{"email": "E-mail inválido"}, decodeError(t, w).Fields)
	}
	sent := a.mail.Sent()
	require.Len(t, sent, 1, "só o reset do usuário existente (o admin já tem e-mail confirmado)")
	assert.Equal(t, env.A.Admin.Email, sent[0].To)
}

func TestResetPasswordFlow(t *testing.T) {
	t.Parallel()
	env := testutil.TwoClinics(t)
	a := newAPI(t, env)
	email := env.A.Dentist.Email
	var old struct {
		Data struct {
			RefreshToken string `json:"refresh_token"`
		}
	}
	w := a.login(email, testutil.Password)
	require.Equal(t, http.StatusOK, w.Code)
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &old))

	require.Equal(t, http.StatusNoContent, a.post("/forgot-password", `{"email":"`+email+`"}`).Code)
	token := a.lastToken()

	w = a.post("/reset-password", `{"token":"`+token+`","password":"curta"}`)
	assert.Equal(t, http.StatusUnprocessableEntity, w.Code)
	assert.Equal(t, map[string]string{"password": "Deve ter no mínimo 8 caracteres"}, decodeError(t, w).Fields)

	w = a.post("/reset-password", `{"token":"`+token+`","password":"senha-nova-123"}`)
	assert.Equal(t, http.StatusNoContent, w.Code, w.Body.String())

	w = a.post("/refresh", `{"refresh_token":"`+old.Data.RefreshToken+`"}`)
	assert.Equal(t, http.StatusUnauthorized, w.Code, "a sessão anterior ao reset foi encerrada")
	assert.Equal(t, http.StatusUnauthorized, a.login(email, testutil.Password).Code)
	assert.Equal(t, http.StatusOK, a.login(email, "senha-nova-123").Code)

	w = a.post("/reset-password", `{"token":"`+token+`","password":"outra-senha-456"}`)
	assert.Equal(t, http.StatusUnprocessableEntity, w.Code)
	assert.Equal(t, "token_used", decodeError(t, w).Code)
}
