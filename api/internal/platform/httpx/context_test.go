package httpx

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5/middleware"
	"github.com/newrelic/go-agent/v3/newrelic"
	"github.com/newrelic/go-agent/v3/newrelic/integrationsupport"
	"github.com/stretchr/testify/assert"
)

type ctxKey struct{}

func TestRequestContext(t *testing.T) {
	t.Parallel()
	ctx := context.WithValue(context.Background(), ctxKey{}, "req")
	bound := BindContext(httptest.NewRecorder(), ctx)
	tests := []struct {
		name string
		w    http.ResponseWriter
		want context.Context
	}{
		{"direto", bound, ctx},
		{"dentro de outro writer, como o do chi", middleware.NewWrapResponseWriter(bound, 1), ctx},
		{"dois níveis", middleware.NewWrapResponseWriter(middleware.NewWrapResponseWriter(bound, 1), 1), ctx},
		{"sem BindContext", httptest.NewRecorder(), context.Background()},
		{"writer nil", nil, context.Background()},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.want, requestContext(tt.w))
		})
	}
}

func TestBindContextKeepsResponseWriterBehavior(t *testing.T) {
	t.Parallel()
	rec := httptest.NewRecorder()

	w := BindContext(rec, context.Background())
	w.Header().Set("X-Test", "1")
	w.WriteHeader(http.StatusAccepted)
	_, _ = w.Write([]byte("ok"))

	assert.Equal(t, http.StatusAccepted, rec.Code)
	assert.Equal(t, "1", rec.Header().Get("X-Test"))
	assert.Equal(t, "ok", rec.Body.String())
	assert.Same(t, rec, w.(interface{ Unwrap() http.ResponseWriter }).Unwrap())
}

func TestWriteErrorReportsServerErrorsToTransaction(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		err    error
		status int
		want   []integrationsupport.WantError
	}{
		{"erro inesperado", errors.New("db down"), 500, []integrationsupport.WantError{{Msg: "db down"}}},
		{"5xx deliberado", &Error{Status: 503, Code: "unavailable", Message: "fora"}, 503,
			[]integrationsupport.WantError{{Msg: "unavailable: fora"}}},
		{"ErrInternal direto já foi reportado por quem o usou", ErrInternal, 500, []integrationsupport.WantError{}},
		{"404", ErrNotFound, 404, []integrationsupport.WantError{}},
		{"422", ValidationError(map[string]string{"cpf": "CPF inválido"}), 422, []integrationsupport.WantError{}},
		{"401", ErrUnauthorized, 401, []integrationsupport.WantError{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			app := integrationsupport.NewBasicTestApp()
			txn := app.StartTransaction("req")
			rec := httptest.NewRecorder()

			WriteError(BindContext(rec, newrelic.NewContext(context.Background(), txn)), tt.err)
			txn.End()

			assert.Equal(t, tt.status, rec.Code)
			app.ExpectErrors(t, tt.want)
		})
	}
}

func TestWriteErrorWithoutBoundContext(t *testing.T) {
	t.Parallel()
	rec := httptest.NewRecorder()

	assert.NotPanics(t, func() { WriteError(rec, errors.New("db down")) })

	assert.Equal(t, http.StatusInternalServerError, rec.Code)
	assert.JSONEq(t, `{"error":{"code":"internal_error","message":"Erro interno. Tente novamente."}}`, rec.Body.String())
}
