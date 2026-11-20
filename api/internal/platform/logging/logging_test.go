package logging

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/newrelic/go-agent/v3/newrelic"
	"github.com/newrelic/go-agent/v3/newrelic/integrationsupport"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRequestIDMiddleware(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		incoming string
		reuse    bool
	}{
		{"gera quando não vem", "", false},
		{"reaproveita o recebido", "abc-123", true},
		{"reaproveita no limite de 64", strings.Repeat("a", 64), true},
		{"gera quando o recebido passa de 64", strings.Repeat("a", 65), false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var seen string
			h := RequestIDMiddleware(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
				seen = RequestID(r.Context())
			}))
			req := httptest.NewRequest("GET", "/", nil)
			if tt.incoming != "" {
				req.Header.Set(RequestIDHeader, tt.incoming)
			}
			w := httptest.NewRecorder()

			h.ServeHTTP(w, req)

			assert.Equal(t, seen, w.Header().Get(RequestIDHeader), "contexto e resposta com o mesmo id")
			if tt.reuse {
				assert.Equal(t, tt.incoming, seen)
			} else {
				assert.Len(t, seen, 32)
				assert.NotEqual(t, tt.incoming, seen)
			}
		})
	}
}

func TestRequestIDIsUnique(t *testing.T) {
	t.Parallel()
	assert.NotEqual(t, newID(), newID())
}

func TestRequestIDEmptyContext(t *testing.T) {
	t.Parallel()
	assert.Empty(t, RequestID(httptest.NewRequest("GET", "/", nil).Context()))
}

func logLine(t *testing.T, buf *bytes.Buffer) map[string]any {
	t.Helper()
	var line map[string]any
	require.NoError(t, json.Unmarshal(buf.Bytes(), &line), "log: %s", buf.String())
	return line
}

func TestAccessLog(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name       string
		handler    http.HandlerFunc
		wantStatus float64
		wantLevel  string
		wantBytes  float64
	}{
		{"sucesso", func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte("ok"))
		}, 201, "INFO", 2},
		{"sem escrita conta como 200", func(http.ResponseWriter, *http.Request) {}, 200, "INFO", 0},
		{"4xx é info", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(499) }, 499, "INFO", 0},
		{"5xx é erro", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(500) }, 500, "ERROR", 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var buf bytes.Buffer
			h := RequestIDMiddleware(AccessLog(New(&buf))(tt.handler))
			req := httptest.NewRequest("POST", "/api/v1/patients?q=ana", nil)
			req.Header.Set(RequestIDHeader, "req-1")

			h.ServeHTTP(httptest.NewRecorder(), req)

			line := logLine(t, &buf)
			assert.Equal(t, tt.wantLevel, line["level"])
			assert.Equal(t, "http request", line["msg"])
			assert.Equal(t, "req-1", line["request_id"])
			assert.Equal(t, "POST", line["method"])
			assert.Equal(t, "/api/v1/patients", line["path"], "sem query string, que pode ter dado pessoal")
			assert.Equal(t, tt.wantStatus, line["status"])
			assert.Equal(t, tt.wantBytes, line["bytes"])
			assert.Contains(t, line, "duration_ms")
		})
	}
}

func TestRecover(t *testing.T) {
	t.Parallel()
	var buf bytes.Buffer
	h := RequestIDMiddleware(Recover(New(&buf))(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		panic("boom")
	})))
	req := httptest.NewRequest("GET", "/", nil)
	req.Header.Set(RequestIDHeader, "req-2")
	w := httptest.NewRecorder()

	h.ServeHTTP(w, req)

	assert.Equal(t, http.StatusInternalServerError, w.Code)
	assert.JSONEq(t, `{"error":{"code":"internal_error","message":"Erro interno. Tente novamente."}}`, w.Body.String())
	line := logLine(t, &buf)
	assert.Equal(t, "ERROR", line["level"])
	assert.Equal(t, "panic", line["msg"])
	assert.Equal(t, "boom", line["panic"])
	assert.Equal(t, "req-2", line["request_id"])
	assert.Contains(t, line["stack"], "logging_test.go")
}

func TestRecoverPassesThrough(t *testing.T) {
	t.Parallel()
	var buf bytes.Buffer
	w := httptest.NewRecorder()
	Recover(New(&buf))(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusAccepted)
	})).ServeHTTP(w, httptest.NewRequest("GET", "/", nil))

	assert.Equal(t, http.StatusAccepted, w.Code)
	assert.Empty(t, buf.String())
}

func TestRecoverRepanicsAbortHandler(t *testing.T) {
	t.Parallel()
	var buf bytes.Buffer
	h := Recover(New(&buf))(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		panic(http.ErrAbortHandler)
	}))

	assert.PanicsWithValue(t, http.ErrAbortHandler, func() {
		h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", "/", nil))
	})
	assert.Empty(t, buf.String())
}

func TestRecoverReportsPanicToTransaction(t *testing.T) {
	t.Parallel()
	app := integrationsupport.NewBasicTestApp()
	txn := app.StartTransaction("req")
	h := Recover(New(&bytes.Buffer{}))(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		panic("boom")
	}))
	req := httptest.NewRequest("GET", "/", nil).WithContext(newrelic.NewContext(context.Background(), txn))

	h.ServeHTTP(httptest.NewRecorder(), req)
	txn.End()

	app.ExpectErrors(t, []integrationsupport.WantError{{Msg: "panic: boom", Klass: "panic"}})
}

func TestRecoverPassThroughReportsNothing(t *testing.T) {
	t.Parallel()
	app := integrationsupport.NewBasicTestApp()
	txn := app.StartTransaction("req")
	h := Recover(New(&bytes.Buffer{}))(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusAccepted)
	}))
	req := httptest.NewRequest("GET", "/", nil).WithContext(newrelic.NewContext(context.Background(), txn))

	h.ServeHTTP(httptest.NewRecorder(), req)
	txn.End()

	app.ExpectErrors(t, []integrationsupport.WantError{})
}
