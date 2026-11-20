package observability

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/newrelic/go-agent/v3/newrelic/integrationsupport"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jardelkuhnen/odontoluna/api/internal/platform/httpx"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/logging"
)

const (
	healthPath = "/healthz"
	patientID  = "6f1c2a9e-3b7d-4c58-9a41-2d8e5f0b7c13"
)

// newApp usa a configuração real de produção (options), sobre o app de teste
// do SDK, que captura tudo em memória sem abrir conexão.
func newApp() integrationsupport.ExpectApp {
	opts := append(Options(Config{LogForwarding: true}), integrationsupport.DTEnabledCfgFn)
	return integrationsupport.NewTestApp(integrationsupport.SampleEverythingReplyFn, opts...)
}

// newRouter monta a mesma ordem da API: observabilidade por fora do Recover.
// Os padrões usam Mount, como o server.routes, que é onde o RoutePattern do
// chi mais engana.
func newRouter(app integrationsupport.ExpectApp, extra func(chi.Router)) chi.Router {
	r := chi.NewRouter()
	r.Use(Middleware(app.Application, healthPath), logging.Recover(logging.New(io.Discard)))
	r.Get(healthPath, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	r.Route("/api/v1", func(r chi.Router) {
		sub := chi.NewRouter()
		sub.Get("/", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
		sub.Get("/{id}", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
		sub.Post("/{id}/archive", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })
		r.Mount("/patients", sub)
	})
	if extra != nil {
		extra(r)
	}
	return r
}

func serve(h http.Handler, method, target string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(method, target, nil))
	return w
}

func TestMiddlewareNamesTransactionByRoutePattern(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, method, path, want string
	}{
		{"por id vira o padrão, não o UUID", "GET", "/api/v1/patients/" + patientID, "GET /api/v1/patients/{id}"},
		{"coleção", "GET", "/api/v1/patients", "GET /api/v1/patients"},
		{"subrota com id", "POST", "/api/v1/patients/" + patientID + "/archive", "POST /api/v1/patients/{id}/archive"},
		{"sem rota agrupa tudo em unmatched", "GET", "/wp-login.php", "GET unmatched"},
		// 405 dentro de um Mount: o chi devolve o curinga do prefixo, que continua
		// sendo um nome fixo (sem UUID).
		{"método sem rota sob o Mount", "DELETE", "/api/v1/patients/" + patientID, "DELETE /api/v1/patients/*"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			app := newApp()

			serve(newRouter(app, nil), tt.method, tt.path)

			app.ExpectTxnMetrics(t, integrationsupport.WantTxn{
				Name: tt.want, IsWeb: true, UnknownCaller: true,
			})
		})
	}
}

func TestMiddlewareIgnoresHealthcheck(t *testing.T) {
	t.Parallel()
	app := newApp()
	h := newRouter(app, nil)

	w := serve(h, "GET", healthPath)

	assert.Equal(t, http.StatusOK, w.Code, "o healthcheck segue respondendo")
	app.ExpectTxnEvents(t, []integrationsupport.WantEvent{})
}

func TestMiddlewareNilAppPassesThrough(t *testing.T) {
	t.Parallel()
	app := integrationsupport.ExpectApp{} // Application nil
	h := newRouter(app, func(r chi.Router) {
		r.Get("/boom", func(w http.ResponseWriter, _ *http.Request) { httpx.WriteError(w, errors.New("db down")) })
		r.Get("/panic", func(http.ResponseWriter, *http.Request) { panic("boom") })
	})

	assert.NotPanics(t, func() {
		assert.Equal(t, http.StatusOK, serve(h, "GET", "/api/v1/patients/"+patientID).Code)
		assert.Equal(t, http.StatusInternalServerError, serve(h, "GET", "/boom").Code)
		assert.Equal(t, http.StatusInternalServerError, serve(h, "GET", "/panic").Code)
		assert.Equal(t, http.StatusOK, serve(h, "GET", healthPath).Code)
	})
}

func TestMiddlewareReportsOnlyServerErrors(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		handler http.HandlerFunc
		status  int
		want    []integrationsupport.WantError // vazio: nada reportado
	}{
		{"erro inesperado vira 500 reportado", func(w http.ResponseWriter, _ *http.Request) {
			httpx.WriteError(w, errors.New("db down"))
		}, 500, []integrationsupport.WantError{{TxnName: "WebTransaction/Go/GET /e", Msg: "db down"}}},
		{"erro embrulhado também", func(w http.ResponseWriter, _ *http.Request) {
			httpx.WriteError(w, fmt.Errorf("load patient: %w", errors.New("conn reset")))
		}, 500, []integrationsupport.WantError{{TxnName: "WebTransaction/Go/GET /e", Msg: "load patient: conn reset"}}},
		{"5xx deliberado é reportado", func(w http.ResponseWriter, _ *http.Request) {
			httpx.WriteError(w, &httpx.Error{Status: 503, Code: "unavailable", Message: "Serviço indisponível"})
		}, 503, []integrationsupport.WantError{{TxnName: "WebTransaction/Go/GET /e", Msg: "unavailable: Serviço indisponível"}}},
		{"pânico vira 500 reportado", func(http.ResponseWriter, *http.Request) {
			panic("boom")
		}, 500, []integrationsupport.WantError{{TxnName: "WebTransaction/Go/GET /e", Msg: "panic: boom", Klass: "panic"}}},
		{"ErrInternal direto não duplica o que o Recover já reportou", func(w http.ResponseWriter, _ *http.Request) {
			httpx.WriteError(w, httpx.ErrInternal)
		}, 500, nil},
		{"400", func(w http.ResponseWriter, _ *http.Request) { httpx.WriteError(w, httpx.ErrBadRequest) }, 400, nil},
		{"401", func(w http.ResponseWriter, _ *http.Request) { httpx.WriteError(w, httpx.ErrUnauthorized) }, 401, nil},
		{"403", func(w http.ResponseWriter, _ *http.Request) { httpx.WriteError(w, httpx.ErrForbidden) }, 403, nil},
		{"404", func(w http.ResponseWriter, _ *http.Request) { httpx.WriteError(w, httpx.ErrNotFound) }, 404, nil},
		{"409", func(w http.ResponseWriter, _ *http.Request) { httpx.WriteError(w, httpx.ErrConflict) }, 409, nil},
		{"422", func(w http.ResponseWriter, _ *http.Request) {
			httpx.WriteError(w, httpx.ValidationError(map[string]string{"cpf": "CPF inválido"}))
		}, 422, nil},
		{"4xx sem passar pelo WriteError", func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusTeapot)
		}, 418, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			app := newApp()
			h := newRouter(app, func(r chi.Router) { r.Get("/e", tt.handler) })

			w := serve(h, "GET", "/e")

			assert.Equal(t, tt.status, w.Code)
			if tt.want == nil {
				tt.want = []integrationsupport.WantError{}
			}
			app.ExpectErrors(t, tt.want)
		})
	}
}

// collector guarda o que o SDK reclama; com AgentAttributes vazio, todo
// atributo presente vira uma "reclamação" com chave e valor.
type collector struct{ msgs []string }

func (c *collector) Error(args ...any) { c.msgs = append(c.msgs, fmt.Sprint(args...)) }

func TestMiddlewareSendsNoPersonalDataAttributes(t *testing.T) {
	t.Parallel()
	app := newApp()
	h := newRouter(app, func(r chi.Router) {
		r.Get("/api/v1/patients/search", func(w http.ResponseWriter, _ *http.Request) {
			httpx.WriteError(w, errors.New("db down"))
		})
	})
	req := httptest.NewRequest("GET", "/api/v1/patients/search?q=Maria+Silva&cpf=12345678900", nil)
	req.Header.Set("Referer", "https://app.odontoluna.dev/pacientes?q=Maria+Silva")
	req.Header.Set("Authorization", "Bearer token-secreto")
	req.Header.Set("Cookie", "sessao=segredo")
	req.Header.Set("Content-Type", "application/json")

	h.ServeHTTP(httptest.NewRecorder(), req)

	var events, errs collector
	app.ExpectTxnEvents(&events, []integrationsupport.WantEvent{{AgentAttributes: map[string]any{}}})
	app.ExpectErrors(&errs, []integrationsupport.WantError{{AgentAttributes: map[string]any{}}})
	seen := strings.Join(append(events.msgs, errs.msgs...), "\n")
	require.Contains(t, seen, "request.uri", "o coletor enxerga os atributos")
	for _, leak := range []string{"Maria", "12345678900", "token-secreto", "segredo", "q=", "cpf="} {
		assert.NotContains(t, seen, leak)
	}
}
