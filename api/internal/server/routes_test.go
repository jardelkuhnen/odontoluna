package server

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/jardelkuhnen/odontoluna/api/internal/platform/auth"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/config"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/database"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/logging"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/mail"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const appURL = "http://localhost:3000"

func newHandler(ping func(context.Context) error) http.Handler {
	return routes(config.Config{AppURL: appURL}, logging.New(io.Discard), nil, deps{ping: ping})
}

func serve(h http.Handler, req *http.Request) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	return w
}

func pingOK(context.Context) error { return nil }

func TestHealthz(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name       string
		ping       func(context.Context) error
		wantStatus int
		wantBody   string
	}{
		{"banco no ar", pingOK, 200, `{"data":{"status":"ok"}}`},
		{"banco fora do ar", func(context.Context) error { return errors.New("connection refused") },
			503, `{"error":{"code":"unavailable","message":"Serviço indisponível"}}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			w := serve(newHandler(tt.ping), httptest.NewRequest("GET", "/healthz", nil))

			assert.Equal(t, tt.wantStatus, w.Code)
			assert.JSONEq(t, tt.wantBody, w.Body.String())
		})
	}
}

func TestHealthzPingHasDeadline(t *testing.T) {
	t.Parallel()
	var deadline time.Time
	h := newHandler(func(ctx context.Context) error {
		deadline, _ = ctx.Deadline()
		return nil
	})

	serve(h, httptest.NewRequest("GET", "/healthz", nil))

	assert.WithinDuration(t, time.Now().Add(healthTimeout), deadline, time.Second)
}

// Pool real apontando para uma porta sem Postgres: o /healthz responde 503
// sem derrubar a API.
func TestHealthzWithUnreachableDatabase(t *testing.T) {
	t.Parallel()
	pool, err := database.New(context.Background(), "postgres://x:x@127.0.0.1:1/x?connect_timeout=1")
	require.NoError(t, err)
	t.Cleanup(pool.Close)

	cfg := config.Config{AppURL: appURL, JWTSecret: "0123456789abcdef0123456789abcdef"}
	w := serve(New(cfg, logging.New(io.Discard), pool, &mail.FakeSender{}), httptest.NewRequest("GET", "/healthz", nil))

	assert.Equal(t, http.StatusServiceUnavailable, w.Code)
}

func TestUnknownRoutes(t *testing.T) {
	t.Parallel()
	tests := []struct {
		method, path string
		wantStatus   int
		wantBody     string
	}{
		{"GET", "/nope", 404, `{"error":{"code":"not_found","message":"Registro não encontrado"}}`},
		{"GET", "/api/v1/nope", 404, `{"error":{"code":"not_found","message":"Registro não encontrado"}}`},
		{"POST", "/healthz", 405, `{"error":{"code":"method_not_allowed","message":"Método não permitido"}}`},
	}
	for _, tt := range tests {
		t.Run(tt.method+" "+tt.path, func(t *testing.T) {
			t.Parallel()
			w := serve(newHandler(pingOK), httptest.NewRequest(tt.method, tt.path, nil))

			assert.Equal(t, tt.wantStatus, w.Code)
			assert.JSONEq(t, tt.wantBody, w.Body.String())
		})
	}
}

func TestResponseHasRequestID(t *testing.T) {
	t.Parallel()
	w := serve(newHandler(pingOK), httptest.NewRequest("GET", "/healthz", nil))

	assert.Len(t, w.Header().Get(logging.RequestIDHeader), 32)
}

func TestCORSPreflight(t *testing.T) {
	t.Parallel()
	req := httptest.NewRequest("OPTIONS", "/api/v1/patients", nil)
	req.Header.Set("Origin", appURL)
	req.Header.Set("Access-Control-Request-Method", "POST")

	w := serve(newHandler(pingOK), req)

	assert.Equal(t, http.StatusNoContent, w.Code)
	assert.Equal(t, appURL, w.Header().Get("Access-Control-Allow-Origin"))
	assert.Equal(t, "GET, POST, PUT, PATCH, DELETE", w.Header().Get("Access-Control-Allow-Methods"))
	assert.Equal(t, "Authorization, Content-Type", w.Header().Get("Access-Control-Allow-Headers"))
	assert.Equal(t, "600", w.Header().Get("Access-Control-Max-Age"))
	assert.Equal(t, "Origin", w.Header().Get("Vary"))
	assert.Empty(t, w.Header().Get("Access-Control-Allow-Credentials"))
}

func TestCORSSimpleRequest(t *testing.T) {
	t.Parallel()
	req := httptest.NewRequest("GET", "/healthz", nil)
	req.Header.Set("Origin", appURL)

	w := serve(newHandler(pingOK), req)

	assert.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, appURL, w.Header().Get("Access-Control-Allow-Origin"))
	assert.Equal(t, logging.RequestIDHeader, w.Header().Get("Access-Control-Expose-Headers"))
	assert.Empty(t, w.Header().Get("Access-Control-Allow-Methods"), "só no preflight")
}

// OPTIONS sem Access-Control-Request-Method não é preflight: segue para o router.
func TestCORSOptionsWithoutPreflight(t *testing.T) {
	t.Parallel()
	req := httptest.NewRequest("OPTIONS", "/healthz", nil)
	req.Header.Set("Origin", appURL)

	w := serve(newHandler(pingOK), req)

	assert.Equal(t, http.StatusMethodNotAllowed, w.Code)
	assert.Empty(t, w.Header().Get("Access-Control-Allow-Methods"))
}

func TestCORSOtherOrigin(t *testing.T) {
	t.Parallel()
	req := httptest.NewRequest("OPTIONS", "/api/v1/patients", nil)
	req.Header.Set("Origin", "https://evil.example")
	req.Header.Set("Access-Control-Request-Method", "POST")

	w := serve(newHandler(pingOK), req)

	assert.NotEqual(t, http.StatusNoContent, w.Code)
	assert.Empty(t, w.Header().Get("Access-Control-Allow-Origin"))
	assert.Equal(t, "Origin", w.Header().Get("Vary"))
}

func TestCORSExtraOrigin(t *testing.T) {
	t.Parallel()
	const vercel = "https://odontoluna-teste.vercel.app"
	h := routes(config.Config{AppURL: appURL, CORSOrigins: []string{vercel}}, logging.New(io.Discard), nil, deps{ping: pingOK})
	req := httptest.NewRequest("GET", "/healthz", nil)
	req.Header.Set("Origin", vercel)

	w := serve(h, req)

	assert.Equal(t, vercel, w.Header().Get("Access-Control-Allow-Origin"))
}

func TestAllowedOrigins(t *testing.T) {
	t.Parallel()
	got := allowedOrigins("http://localhost:3000/", []string{" https://a.vercel.app/ ", "", "http://localhost:3000"})

	assert.Equal(t, map[string]bool{"http://localhost:3000": true, "https://a.vercel.app": true}, got)
}

func TestCORSWithoutOrigin(t *testing.T) {
	t.Parallel()
	w := serve(newHandler(pingOK), httptest.NewRequest("GET", "/healthz", nil))

	assert.Empty(t, w.Header().Get("Access-Control-Allow-Origin"))
	assert.Empty(t, w.Header().Get("Vary"))
}

// /api/v1/me está no grupo autenticado: sem token, 401 antes do handler.
func TestAuthenticatedGroup(t *testing.T) {
	t.Parallel()
	h := routes(config.Config{AppURL: appURL}, logging.New(io.Discard), nil, deps{
		ping: pingOK,
		jwt:  auth.NewJWT([]byte("0123456789abcdef0123456789abcdef")),
	})

	w := serve(h, httptest.NewRequest("GET", "/api/v1/me", nil))

	assert.Equal(t, http.StatusUnauthorized, w.Code)
	assert.JSONEq(t, `{"error":{"code":"unauthorized","message":"Não autenticado"}}`, w.Body.String())
}
