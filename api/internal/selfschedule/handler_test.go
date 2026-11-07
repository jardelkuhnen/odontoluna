//go:build integration

package selfschedule_test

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

const settingsPath = "/api/v1/clinic/self-service"

type settings struct {
	ChangeNoticeMinutes int `json:"change_notice_minutes"`
}

type apiError struct {
	Code    string
	Message string
	Fields  map[string]string
}

func call(t *testing.T, h http.Handler, token, method, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, settingsPath, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	return w
}

func data(t *testing.T, w *httptest.ResponseRecorder) settings {
	t.Helper()
	var env struct{ Data settings }
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &env), w.Body.String())
	return env.Data
}

func errBody(t *testing.T, w *httptest.ResponseRecorder) apiError {
	t.Helper()
	var env struct{ Error apiError }
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &env), w.Body.String())
	return env.Error
}

func TestSettingsEndpoint(t *testing.T) {
	t.Parallel()
	env := testutil.TwoClinics(t)
	h := server.New(testutil.Config(), logging.New(io.Discard), env.Pool, &mail.FakeSender{})

	t.Run("sem token é 401", func(t *testing.T) {
		assert.Equal(t, http.StatusUnauthorized, call(t, h, "", http.MethodGet, "").Code)
		assert.Equal(t, http.StatusUnauthorized, call(t, h, "", http.MethodPut, `{"change_notice_minutes": 60}`).Code)
	})
	t.Run("padrão é 120 minutos para todos os papéis", func(t *testing.T) {
		for _, u := range []testutil.User{env.A.Admin, env.A.Dentist, env.A.Reception} {
			w := call(t, h, u.Token, http.MethodGet, "")
			require.Equal(t, http.StatusOK, w.Code, u.Role)
			assert.Equal(t, 120, data(t, w).ChangeNoticeMinutes, u.Role)
		}
	})
	t.Run("só admin altera", func(t *testing.T) {
		for _, u := range []testutil.User{env.A.Dentist, env.A.Reception} {
			assert.Equal(t, http.StatusForbidden, call(t, h, u.Token, http.MethodPut, `{"change_notice_minutes": 30}`).Code, u.Role)
		}
		assert.Equal(t, 120, data(t, call(t, h, env.A.Admin.Token, http.MethodGet, "")).ChangeNoticeMinutes)
	})
	t.Run("valores inválidos são 422 e não gravam", func(t *testing.T) {
		for _, body := range []string{
			`{}`, `{"change_notice_minutes": null}`, `{"change_notice_minutes": -1}`, `{"change_notice_minutes": 10081}`,
			`{"change_notice_minutes": "60"}`, `{"change_notice_minutes": 1.5}`, `{"change_notice_minutes": 99999999999}`,
		} {
			w := call(t, h, env.A.Admin.Token, http.MethodPut, body)
			assert.Contains(t, []int{http.StatusBadRequest, http.StatusUnprocessableEntity}, w.Code, body)
			assert.Equal(t, 120, data(t, call(t, h, env.A.Admin.Token, http.MethodGet, "")).ChangeNoticeMinutes, body)
		}
		w := call(t, h, env.A.Admin.Token, http.MethodPut, `{"change_notice_minutes": -1}`)
		require.Equal(t, http.StatusUnprocessableEntity, w.Code)
		e := errBody(t, w)
		assert.Equal(t, "validation_error", e.Code)
		assert.Contains(t, e.Fields, "change_notice_minutes")
	})
	t.Run("admin altera, inclusive para zero e para o máximo", func(t *testing.T) {
		for _, n := range []string{"0", "45", "10080"} {
			w := call(t, h, env.A.Admin.Token, http.MethodPut, `{"change_notice_minutes": `+n+`}`)
			require.Equal(t, http.StatusOK, w.Code, n)
			assert.JSONEq(t, `{"data":{"change_notice_minutes":`+n+`}}`, w.Body.String())
			assert.JSONEq(t, `{"data":{"change_notice_minutes":`+n+`}}`, call(t, h, env.A.Reception.Token, http.MethodGet, "").Body.String())
		}
	})
	t.Run("isolamento: a clínica B não vê nem muda a configuração da A", func(t *testing.T) {
		call(t, h, env.A.Admin.Token, http.MethodPut, `{"change_notice_minutes": 300}`)
		assert.Equal(t, 120, data(t, call(t, h, env.B.Admin.Token, http.MethodGet, "")).ChangeNoticeMinutes)
		require.Equal(t, http.StatusOK, call(t, h, env.B.Admin.Token, http.MethodPut, `{"change_notice_minutes": 15}`).Code)
		assert.Equal(t, 300, data(t, call(t, h, env.A.Admin.Token, http.MethodGet, "")).ChangeNoticeMinutes)
		assert.Equal(t, 15, data(t, call(t, h, env.B.Reception.Token, http.MethodGet, "")).ChangeNoticeMinutes)
	})
}
