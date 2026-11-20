//go:build integration

package server

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/newrelic/go-agent/v3/newrelic/integrationsupport"
	"github.com/stretchr/testify/assert"

	"github.com/jardelkuhnen/odontoluna/api/internal/platform/logging"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/mail"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/observability"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/testutil"
)

const missingID = "6f1c2a9e-3b7d-4c58-9a41-2d8e5f0b7c13"

// newObservedApp é o app de teste do SDK com a configuração real de produção.
func newObservedApp() integrationsupport.ExpectApp {
	opts := append(observability.Options(observability.Config{LogForwarding: true}), integrationsupport.DTEnabledCfgFn)
	return integrationsupport.NewTestApp(integrationsupport.SampleEverythingReplyFn, opts...)
}

func observedAPI(env testutil.Clinics, app integrationsupport.ExpectApp) http.Handler {
	return New(testutil.Config(), logging.New(io.Discard), env.Pool, &mail.FakeSender{}, WithNewRelic(app.Application))
}

// Com a API real (router, handlers, Postgres): a transação leva o padrão da
// rota, não o UUID, e os 4xx esperados não viram erro.
func TestRealRoutesAreNamedByPattern(t *testing.T) {
	t.Parallel()
	env := testutil.TwoClinics(t)
	tests := []struct {
		name         string
		method, path string
		body         string
		token        string
		status       int
		want         string
	}{
		{"por id", "GET", "/api/v1/patients/" + missingID, "", env.A.Admin.Token, 404, "GET /api/v1/patients/{id}"},
		{"coleção", "GET", "/api/v1/patients", "", env.A.Admin.Token, 200, "GET /api/v1/patients"},
		{"ação sobre o id", "POST", "/api/v1/appointments/" + missingID + "/status", `{"status":"confirmed"}`, env.A.Admin.Token, 404,
			"POST /api/v1/appointments/{id}/status"},
		{"orçamento", "GET", "/api/v1/quotes/" + missingID, "", env.A.Admin.Token, 404, "GET /api/v1/quotes/{id}"},
		{"rota estática sob Mount", "GET", "/api/v1/clinic/hours", "", env.A.Admin.Token, 200, "GET /api/v1/clinic/hours"},
		{"validação 422", "POST", "/api/v1/patients", `{}`, env.A.Admin.Token, 422, "POST /api/v1/patients"},
		{"sem papel 403", "GET", "/api/v1/reports/summary", "", env.A.Reception.Token, 403, ""},
		{"sem token 401", "GET", "/api/v1/patients/" + missingID, "", "", 401, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			app := newObservedApp()
			req := httptest.NewRequest(tt.method, tt.path, strings.NewReader(tt.body))
			req.Header.Set("Content-Type", "application/json")
			if tt.token != "" {
				req.Header.Set("Authorization", "Bearer "+tt.token)
			}
			w := httptest.NewRecorder()

			observedAPI(env, app).ServeHTTP(w, req)

			assert.Equal(t, tt.status, w.Code, w.Body.String())
			if tt.want != "" {
				app.ExpectMetricsPresent(t, []integrationsupport.WantMetric{{Name: "WebTransaction/Go/" + tt.want}})
			}
			app.ExpectErrors(t, []integrationsupport.WantError{}) // 4xx esperado não é erro
		})
	}
}

// A query do sqlc aparece como segmento de banco dentro da transação da rota.
func TestRealRouteRecordsDatastoreSegment(t *testing.T) {
	t.Parallel()
	env := testutil.TwoClinics(t)
	app := newObservedApp()
	req := httptest.NewRequest("GET", "/api/v1/patients/"+missingID, nil)
	req.Header.Set("Authorization", "Bearer "+env.A.Admin.Token)

	observedAPI(env, app).ServeHTTP(httptest.NewRecorder(), req)

	app.ExpectMetricsPresent(t, []integrationsupport.WantMetric{
		{Name: "Datastore/statement/Postgres/patients/select", Scope: "WebTransaction/Go/GET /api/v1/patients/{id}"},
	})
}

// O healthcheck real não gera transação e continua respondendo.
func TestRealHealthcheckIsIgnored(t *testing.T) {
	t.Parallel()
	env := testutil.TwoClinics(t)
	app := newObservedApp()
	w := httptest.NewRecorder()

	observedAPI(env, app).ServeHTTP(w, httptest.NewRequest("GET", healthPath, nil))

	assert.Equal(t, http.StatusOK, w.Code)
	app.ExpectTxnEvents(t, []integrationsupport.WantEvent{})
}

// Sem o agente (padrão local, CI e testes) a API roda igual.
func TestServerWithoutNewRelic(t *testing.T) {
	t.Parallel()
	env := testutil.TwoClinics(t)
	h := New(testutil.Config(), logging.New(io.Discard), env.Pool, &mail.FakeSender{}, WithNewRelic(nil))
	req := httptest.NewRequest("GET", "/api/v1/patients", nil)
	req.Header.Set("Authorization", "Bearer "+env.A.Admin.Token)
	w := httptest.NewRecorder()

	h.ServeHTTP(w, req)

	assert.Equal(t, http.StatusOK, w.Code)
}
