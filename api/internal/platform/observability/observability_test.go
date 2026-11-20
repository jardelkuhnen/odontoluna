package observability

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"regexp"
	"testing"

	"github.com/newrelic/go-agent/v3/newrelic"
	"github.com/newrelic/go-agent/v3/newrelic/integrationsupport"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// secret é uma licença de mentira: o teste confere que ela nunca vaza.
const secret = "licenca-que-nunca-pode-vazar"

func TestNewDisabledIsNoop(t *testing.T) {
	t.Parallel()
	app, err := New(Config{Enabled: false, AppName: "x", LicenseKey: secret})

	require.NoError(t, err)
	assert.Nil(t, app, "desligado não abre conexão: sem agente")
	// nil-safe no SDK: o resto do código não testa nil.
	assert.NotPanics(t, func() {
		app.StartTransaction("x").End()
		app.Shutdown(0)
	})
}

func TestNewEnabledRejectsBadLicenseWithoutLeakingIt(t *testing.T) {
	t.Parallel()
	// Licença com tamanho inválido: o SDK recusa antes de abrir conexão.
	app, err := New(Config{Enabled: true, AppName: "x", LicenseKey: secret})

	require.Error(t, err)
	assert.Nil(t, app)
	assert.NotContains(t, err.Error(), secret)
}

func TestOptions(t *testing.T) {
	t.Parallel()
	// Parte do que o SDK liga por padrão e que o LGPD proíbe.
	var c newrelic.Config
	c.DatastoreTracer.QueryParameters.Enabled = true
	c.DatastoreTracer.RawQuery.Enabled = true
	c.ErrorCollector.IgnoreStatusCodes = []int{http.StatusNotFound}

	for _, opt := range Options(Config{AppName: "odontoluna-api-test", LicenseKey: secret, LogForwarding: true}) {
		opt(&c)
	}

	assert.Equal(t, "odontoluna-api-test", c.AppName)
	assert.Equal(t, secret, c.License)
	assert.True(t, c.DistributedTracer.Enabled)
	assert.True(t, c.ApplicationLogging.Forwarding.Enabled)
	assert.False(t, c.DatastoreTracer.QueryParameters.Enabled, "parâmetros da query levariam CPF e telefone")
	assert.False(t, c.DatastoreTracer.RawQuery.Enabled, "SQL cru fica de fora")
	assert.Contains(t, c.Attributes.Exclude, newrelic.AttributeRequestReferer)
	codes := c.ErrorCollector.IgnoreStatusCodes
	assert.Len(t, codes, 200, "o erro automático por status sai: o 5xx é reportado com a causa")
	assert.Equal(t, 400, codes[0])
	assert.Equal(t, 599, codes[len(codes)-1])
}

func TestOptionsLogForwardingOff(t *testing.T) {
	t.Parallel()
	var c newrelic.Config
	c.ApplicationLogging.Forwarding.Enabled = true

	for _, opt := range Options(Config{LogForwarding: false}) {
		opt(&c)
	}

	assert.False(t, c.ApplicationLogging.Forwarding.Enabled)
}

func TestWrapLoggerNilAppKeepsLogger(t *testing.T) {
	t.Parallel()
	logger := slog.New(slog.NewJSONHandler(&bytes.Buffer{}, nil))

	assert.Same(t, logger, WrapLogger(nil, logger))
}

func TestWrapLoggerAddsTraceContext(t *testing.T) {
	t.Parallel()
	app := integrationsupport.NewTestApp(integrationsupport.SampleEverythingReplyFn, integrationsupport.AppLogEnabledCfgFn)
	var out bytes.Buffer
	logger := WrapLogger(app.Application, slog.New(slog.NewJSONHandler(&out, nil)))

	txn := app.StartTransaction("log")
	logger.InfoContext(newrelic.NewContext(context.Background(), txn), "tudo certo", "request_id", "req-1")
	txn.End()

	app.ExpectLogEvents(t, []integrationsupport.WantLog{{
		Severity:   "INFO",
		Message:    "tudo certo",
		TraceID:    integrationsupport.MatchAnyString,
		SpanID:     integrationsupport.MatchAnyString,
		Timestamp:  integrationsupport.MatchAnyUnixMilli,
		Attributes: map[string]any{"request_id": "req-1"},
	}})
	var line map[string]any
	require.NoError(t, json.Unmarshal(out.Bytes(), &line), "o handler original continua escrevendo")
	assert.Equal(t, "tudo certo", line["msg"])
}

var traceparent = regexp.MustCompile(`^00-[0-9a-f]{32}-[0-9a-f]{16}-0[01]$`)

func TestHTTPClientCreatesExternalSegmentAndPropagatesTraceparent(t *testing.T) {
	t.Parallel()
	var got string
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.Header.Get("traceparent")
	}))
	t.Cleanup(upstream.Close)
	app := integrationsupport.NewTestApp(func(reply *integrationsupport.ConnectReply) {
		integrationsupport.SampleEverythingReplyFn(reply)
		// Sem as contas, o agente não monta cabeçalhos de rastreamento.
		reply.AccountID, reply.TrustedAccountKey, reply.PrimaryAppID = "1", "1", "1"
	}, integrationsupport.DTEnabledCfgFn)
	txn := app.StartTransaction("job")

	req, err := http.NewRequestWithContext(newrelic.NewContext(context.Background(), txn), http.MethodGet, upstream.URL, nil)
	require.NoError(t, err)
	resp, err := HTTPClient(nil).Do(req)
	require.NoError(t, err)
	_ = resp.Body.Close()
	txn.End()

	assert.Regexp(t, traceparent, got, "o upstream recebe o traceparent da transação")
	host := upstream.Listener.Addr().String()
	app.ExpectMetricsPresent(t, []integrationsupport.WantMetric{
		{Name: "External/all", Forced: true},
		{Name: "External/" + host + "/all"},
		{Name: "External/" + host + "/http/GET", Scope: "OtherTransaction/Go/job"},
	})
}

func TestHTTPClientKeepsBaseClientSettings(t *testing.T) {
	t.Parallel()
	base := &http.Client{Timeout: 7}
	original := base.Transport

	got := HTTPClient(base)

	assert.NotSame(t, base, got)
	assert.Equal(t, base.Timeout, got.Timeout)
	assert.Equal(t, original, base.Transport, "o cliente recebido não é alterado")
	assert.NotNil(t, got.Transport)
}

func TestHTTPClientWithoutTransactionJustForwards(t *testing.T) {
	t.Parallel()
	var got string
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.Header.Get("traceparent")
	}))
	t.Cleanup(upstream.Close)

	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, upstream.URL, nil)
	require.NoError(t, err)
	resp, err := HTTPClient(nil).Do(req)

	require.NoError(t, err)
	_ = resp.Body.Close()
	assert.Empty(t, got)
}

func TestStartSegment(t *testing.T) {
	t.Parallel()
	app := integrationsupport.NewTestApp(integrationsupport.SampleEverythingReplyFn, integrationsupport.DTEnabledCfgFn)
	txn := app.StartTransaction("job")

	func() {
		defer StartSegment(newrelic.NewContext(context.Background(), txn), "Quotes.Recalculate")()
	}()
	txn.End()

	app.ExpectMetricsPresent(t, []integrationsupport.WantMetric{
		{Name: "Custom/Quotes.Recalculate", Scope: "OtherTransaction/Go/job"},
	})
}

func TestStartSegmentWithoutTransactionIsNoop(t *testing.T) {
	t.Parallel()
	assert.NotPanics(t, func() {
		defer StartSegment(context.Background(), "Quotes.Recalculate")()
	})
}
