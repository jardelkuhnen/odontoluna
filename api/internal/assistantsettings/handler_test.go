//go:build integration

package assistantsettings_test

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jardelkuhnen/odontoluna/api/internal/platform/logging"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/mail"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/testutil"
	"github.com/jardelkuhnen/odontoluna/api/internal/server"
)

const (
	assistantPath = "/api/v1/clinic/assistant"
	noticePath    = "/api/v1/clinic/self-service"
	secretKey     = "super-secret-key"
	secretModel   = "should-not-leak"
)

type selection struct {
	Provider string `json:"provider"`
	Model    string `json:"model"`
}

type notice struct {
	ChangeNoticeMinutes int `json:"change_notice_minutes"`
}

func call(t *testing.T, h http.Handler, token, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	return w
}

func data(t *testing.T, w *httptest.ResponseRecorder) selection {
	t.Helper()
	var env struct{ Data selection }
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &env), w.Body.String())
	return env.Data
}

func noticeData(t *testing.T, w *httptest.ResponseRecorder) notice {
	t.Helper()
	var env struct{ Data notice }
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &env), w.Body.String())
	return env.Data
}

func keysOf(t *testing.T, w *httptest.ResponseRecorder) []string {
	t.Helper()
	var env struct {
		Data map[string]any `json:"data"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &env), w.Body.String())
	keys := make([]string, 0, len(env.Data))
	for k := range env.Data {
		keys = append(keys, k)
	}
	return keys
}

func TestAssistantSettingsEndpoint(t *testing.T) {
	// Sem t.Parallel: o teste fixa variáveis de ambiente do processo.
	t.Setenv("AI_PROVIDER", "claude")
	t.Setenv("AI_MODEL", secretModel)
	t.Setenv("AI_API_KEY", secretKey)

	env := testutil.TwoClinics(t)
	h := server.New(testutil.Config(), logging.New(io.Discard), env.Pool, &mail.FakeSender{})

	t.Run("sem token é 401", func(t *testing.T) {
		assert.Equal(t, http.StatusUnauthorized, call(t, h, "", http.MethodGet, assistantPath, "").Code)
		assert.Equal(t, http.StatusUnauthorized, call(t, h, "", http.MethodPut, assistantPath, `{"provider":"simulator","model":""}`).Code)
	})

	t.Run("só admin lê e grava", func(t *testing.T) {
		for _, u := range []testutil.User{env.A.Dentist, env.A.Reception} {
			assert.Equal(t, http.StatusForbidden, call(t, h, u.Token, http.MethodGet, assistantPath, "").Code, u.Role)
			assert.Equal(t, http.StatusForbidden, call(t, h, u.Token, http.MethodPut, assistantPath, `{"provider":"gemini","model":"gemini-2.5-flash"}`).Code, u.Role)
		}
	})

	t.Run("padrão é simulação e não ecoa o ambiente", func(t *testing.T) {
		w := call(t, h, env.A.Admin.Token, http.MethodGet, assistantPath, "")
		require.Equal(t, http.StatusOK, w.Code)
		assert.Equal(t, selection{Provider: "simulator"}, data(t, w))
		assert.ElementsMatch(t, []string{"provider", "model", "integration"}, keysOf(t, w))
		assert.NotContains(t, w.Body.String(), secretKey)
		assert.NotContains(t, w.Body.String(), secretModel)
		assert.NotContains(t, w.Body.String(), "api_key")
		assert.Equal(t, "claude", os.Getenv("AI_PROVIDER"))
		assert.Equal(t, secretModel, os.Getenv("AI_MODEL"))
		assert.Equal(t, secretKey, os.Getenv("AI_API_KEY"))
	})

	t.Run("valores inválidos são 422 e não gravam", func(t *testing.T) {
		for _, body := range []string{
			`{}`,
			`{"provider":"","model":""}`,
			`{"provider":"openai","model":"gpt"}`,
			`{"provider":"Claude","model":"m"}`,
			`{"provider":"simulator","model":"echo"}`,
			`{"provider":"claude","model":""}`,
			`{"provider":"gemini","model":"sk-ant-secret"}`,
			`{"provider":"claude","model":"AIzaSySecret"}`,
			`{"provider":null,"model":"m"}`,
			`{"provider":"claude","model":123}`,
		} {
			w := call(t, h, env.A.Admin.Token, http.MethodPut, assistantPath, body)
			assert.Contains(t, []int{http.StatusBadRequest, http.StatusUnprocessableEntity}, w.Code, body)
			assert.Equal(t, selection{Provider: "simulator"}, data(t, call(t, h, env.A.Admin.Token, http.MethodGet, assistantPath, "")), body)
		}
		w := call(t, h, env.A.Admin.Token, http.MethodPut, assistantPath, `{"provider":"claude","model":"sk-ant-secret","api_key":"`+secretKey+`"}`)
		require.Equal(t, http.StatusUnprocessableEntity, w.Code)
		assert.NotContains(t, w.Body.String(), secretKey)
		assert.NotContains(t, call(t, h, env.A.Admin.Token, http.MethodGet, assistantPath, "").Body.String(), secretKey)
	})

	t.Run("admin grava e a resposta não tem chave", func(t *testing.T) {
		w := call(t, h, env.A.Admin.Token, http.MethodPut, assistantPath, `{"provider":" claude ","model":" claude-sonnet-4-5 ","api_key":"`+secretKey+`"}`)
		require.Equal(t, http.StatusOK, w.Code, w.Body.String())
		assert.Equal(t, selection{Provider: "claude", Model: "claude-sonnet-4-5"}, data(t, w))
		assert.ElementsMatch(t, []string{"provider", "model", "integration"}, keysOf(t, w))
		assert.NotContains(t, w.Body.String(), secretKey)
		assert.NotContains(t, w.Body.String(), "api_key")
		assert.Equal(t, secretKey, os.Getenv("AI_API_KEY"))
		assert.Equal(t, "claude", os.Getenv("AI_PROVIDER"))
	})

	t.Run("isolamento e o prazo da outra rota não se misturam", func(t *testing.T) {
		require.Equal(t, http.StatusOK, call(t, h, env.A.Admin.Token, http.MethodPut, assistantPath, `{"provider":"claude","model":"claude-sonnet-4-5"}`).Code)
		require.Equal(t, http.StatusOK, call(t, h, env.A.Admin.Token, http.MethodPut, noticePath, `{"change_notice_minutes":300}`).Code)
		assert.Equal(t, selection{Provider: "simulator"}, data(t, call(t, h, env.B.Admin.Token, http.MethodGet, assistantPath, "")))
		require.Equal(t, http.StatusOK, call(t, h, env.B.Admin.Token, http.MethodPut, assistantPath, `{"provider":"gemini","model":"gemini-2.5-flash"}`).Code)
		assert.Equal(t, selection{Provider: "claude", Model: "claude-sonnet-4-5"}, data(t, call(t, h, env.A.Admin.Token, http.MethodGet, assistantPath, "")))
		assert.Equal(t, selection{Provider: "gemini", Model: "gemini-2.5-flash"}, data(t, call(t, h, env.B.Admin.Token, http.MethodGet, assistantPath, "")))
		assert.Equal(t, 300, noticeData(t, call(t, h, env.A.Admin.Token, http.MethodGet, noticePath, "")).ChangeNoticeMinutes)
		assert.Equal(t, 120, noticeData(t, call(t, h, env.B.Admin.Token, http.MethodGet, noticePath, "")).ChangeNoticeMinutes)
		require.Equal(t, http.StatusOK, call(t, h, env.B.Admin.Token, http.MethodPut, noticePath, `{"change_notice_minutes":15}`).Code)
		assert.Equal(t, selection{Provider: "gemini", Model: "gemini-2.5-flash"}, data(t, call(t, h, env.B.Admin.Token, http.MethodGet, assistantPath, "")))
	})
}

type integration struct {
	State         string `json:"state"`
	ChannelActive bool   `json:"channel_active"`
}

func integrationOf(t *testing.T, w *httptest.ResponseRecorder) integration {
	t.Helper()
	var env struct {
		Data struct {
			Integration integration `json:"integration"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &env), w.Body.String())
	return env.Data.Integration
}

// A tela só diz a verdade se o estado vier da mesma regra do orquestrador:
// chave do provedor escolhido no ambiente do servidor, nunca do corpo.
func TestIntegrationStateFollowsServerKeys(t *testing.T) {
	// Sem t.Parallel: o teste fixa variáveis de ambiente do processo.
	t.Setenv("AI_API_KEY", "ambient-key-must-be-ignored")
	env := testutil.TwoClinics(t)

	cases := []struct {
		name       string
		claudeKey  string
		geminiKey  string
		provider   string
		model      string
		wantState  string
		bodyHasKey bool
	}{
		{"simulator needs no key", "", "", "simulator", "", "simulator", false},
		{"claude without keys", "", "", "claude", "claude-sonnet-4-5", "missing_credentials", false},
		{"claude with only the gemini key", "", secretKey, "claude", "claude-sonnet-4-5", "missing_credentials", false},
		{"claude with its key", secretKey, "", "claude", "claude-sonnet-4-5", "credentials_present", true},
		{"gemini with its key", "", secretKey, "gemini", "gemini-2.5-flash", "credentials_present", true},
		{"gemini with only the claude key", secretKey, "", "gemini", "gemini-2.5-flash", "missing_credentials", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfg := testutil.Config()
			cfg.AIClaudeAPIKey, cfg.AIGeminiAPIKey = tc.claudeKey, tc.geminiKey
			h := server.New(cfg, logging.New(io.Discard), env.Pool, &mail.FakeSender{})
			body := `{"provider":"` + tc.provider + `","model":"` + tc.model + `"}`

			put := call(t, h, env.A.Admin.Token, http.MethodPut, assistantPath, body)
			require.Equal(t, http.StatusOK, put.Code, put.Body.String())
			get := call(t, h, env.A.Admin.Token, http.MethodGet, assistantPath, "")
			require.Equal(t, http.StatusOK, get.Code)

			for _, w := range []*httptest.ResponseRecorder{put, get} {
				assert.Equal(t, integration{State: tc.wantState, ChannelActive: false}, integrationOf(t, w))
				assert.NotContains(t, w.Body.String(), secretKey)
				assert.NotContains(t, w.Body.String(), "ambient-key")
				assert.NotContains(t, w.Body.String(), "api_key")
			}
		})
	}

	t.Run("a clínica B não herda a escolha nem o estado da A", func(t *testing.T) {
		cfg := testutil.Config()
		cfg.AIClaudeAPIKey = secretKey
		h := server.New(cfg, logging.New(io.Discard), env.Pool, &mail.FakeSender{})
		require.Equal(t, http.StatusOK, call(t, h, env.A.Admin.Token, http.MethodPut, assistantPath, `{"provider":"claude","model":"claude-sonnet-4-5"}`).Code)

		w := call(t, h, env.B.Admin.Token, http.MethodGet, assistantPath, "")
		assert.Equal(t, selection{Provider: "simulator"}, data(t, w))
		assert.Equal(t, integration{State: "simulator"}, integrationOf(t, w))
	})
}
