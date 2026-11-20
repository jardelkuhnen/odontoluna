// Package observability liga a API ao New Relic: APM, traces distribuídos,
// segmentos de banco e logs correlacionados (AGENTS.md, "Observabilidade").
//
// Tudo é opt-in. Com Config.Enabled falso, New devolve nil e nenhuma conexão
// externa é aberta: *newrelic.Application e *newrelic.Transaction são
// nil-safe no SDK, então o resto do código não testa nil.
//
// LGPD: nenhum dado de paciente pode sair daqui. O SDK liga por padrão o
// envio dos parâmetros das queries (CPF, telefone); options os desliga, e o
// tracer do pgx (database.New) também.
package observability

import (
	"fmt"
	"log/slog"
	"net/http"

	"github.com/newrelic/go-agent/v3/integrations/logcontext-v2/nrslog"
	"github.com/newrelic/go-agent/v3/newrelic"
)

// Config vem do ambiente (config.Config.Observability). A chave nunca é
// logada nem tem valor padrão.
type Config struct {
	Enabled       bool
	AppName       string
	LicenseKey    string
	LogForwarding bool
}

// New inicia o agente. Desligado, devolve (nil, nil) sem tocar a rede. O
// chamador deve chamar app.Shutdown ao encerrar, para descarregar os buffers.
func New(cfg Config) (*newrelic.Application, error) {
	if !cfg.Enabled {
		return nil, nil
	}
	app, err := newrelic.NewApplication(Options(cfg)...)
	if err != nil {
		// O erro do SDK não carrega a chave; ainda assim não a repassamos.
		return nil, fmt.Errorf("observability: start new relic agent: %w", err)
	}
	return app, nil
}

// Options é a configuração do agente, separada de New para ser testada sem
// abrir conexão: os testes a aplicam sobre o app de teste do SDK
// (integrationsupport.NewTestApp) e exercitam a configuração real.
func Options(cfg Config) []newrelic.ConfigOption {
	return []newrelic.ConfigOption{
		newrelic.ConfigAppName(cfg.AppName),
		newrelic.ConfigLicense(cfg.LicenseKey),
		newrelic.ConfigDistributedTracerEnabled(true),
		newrelic.ConfigAppLogForwardingEnabled(cfg.LogForwarding),
		func(c *newrelic.Config) {
			// SQL sempre parametrizado ($1, $2): valores e SQL cru ficam de fora
			// dos Slow SQL traces e dos segmentos de banco.
			c.DatastoreTracer.QueryParameters.Enabled = false
			c.DatastoreTracer.RawQuery.Enabled = false
			// O SDK registra como erro todo status >= 400 que não esteja nesta
			// lista (por padrão só o 404 está). 4xx é resposta esperada
			// (validação, regra de negócio, 401); 5xx é reportado com a causa
			// real por NoticeError (httpx.WriteError e logging.Recover), então
			// o erro automático só duplicaria.
			c.ErrorCollector.IgnoreStatusCodes = errorStatusCodes()
			// O Referer do navegador pode trazer a busca da tela (?q=nome).
			c.Attributes.Exclude = append(c.Attributes.Exclude, newrelic.AttributeRequestReferer)
		},
	}
}

// WrapLogger liga o logger ao New Relic: cada log com ctx de uma requisição
// sai com trace.id, span.id e entity.guid (Logs in Context) e é encaminhado
// direto ao New Relic. Sem app, devolve o mesmo logger.
func WrapLogger(app *newrelic.Application, logger *slog.Logger) *slog.Logger {
	if app == nil {
		return logger
	}
	return slog.New(nrslog.WrapHandler(app, logger.Handler()))
}

// HTTPClient devolve base com o transporte instrumentado: toda chamada feita
// com http.NewRequestWithContext(ctx, ...) dentro de uma transação vira um
// ExternalSegment e leva o cabeçalho traceparent. base nil usa um cliente
// novo com http.DefaultTransport; o cliente recebido não é alterado. Sem
// transação no ctx, o transporte apenas repassa a chamada.
func HTTPClient(base *http.Client) *http.Client {
	c := &http.Client{}
	if base != nil {
		clone := *base
		c = &clone
	}
	c.Transport = newrelic.NewRoundTripper(c.Transport)
	return c
}

// errorStatusCodes lista os status 400 a 599.
func errorStatusCodes() []int {
	codes := make([]int, 0, 200)
	for code := http.StatusBadRequest; code < 600; code++ {
		codes = append(codes, code)
	}
	return codes
}
