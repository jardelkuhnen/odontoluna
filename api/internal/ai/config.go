package ai

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/jardelkuhnen/odontoluna/api/internal/platform/observability"
)

// Nomes de provedor aceitos em Config.Provider.
const (
	ProviderClaude    = "claude"
	ProviderGemini    = "gemini"
	ProviderSimulator = "simulator"
)

// Valores usados quando o campo da Config é zero.
const (
	defaultMaxOutputTokens = 2048
	defaultMaxInputBytes   = 200_000
	defaultTimeout         = 30 * time.Second
	defaultMaxAttempts     = 3
	defaultRetryBaseDelay  = 500 * time.Millisecond
	defaultRetryMaxDelay   = 5 * time.Second

	// As chamadas não usam streaming; acima disso o SDK da Anthropic
	// recusa a requisição por risco de estourar o timeout HTTP.
	maxOutputTokensLimit = 16_000
	maxAttemptsLimit     = 10
)

// Config escolhe e limita o provedor. As tags permitem que
// platform/config a incorpore depois; este pacote não lê o ambiente.
//
// Não há modelo padrão: os nomes de modelo mudam e o pacote não supõe
// nenhum. O modelo é obrigatório para Claude e Gemini, e nenhuma chamada
// de descoberta de modelos é feita.
type Config struct {
	// Provider é "claude", "gemini" ou "simulator".
	Provider string `env:"AI_PROVIDER"`
	// Model é o identificador do modelo no provedor.
	Model  string `env:"AI_MODEL"`
	APIKey string `env:"AI_API_KEY"`

	// MaxOutputTokens limita a saída de cada chamada (padrão 2048). No
	// Gemini o limite inclui os tokens de raciocínio.
	MaxOutputTokens int `env:"AI_MAX_OUTPUT_TOKENS"`
	// MaxInputBytes limita o tamanho da conversa enviada (padrão
	// 200000 bytes). É um proxy conservador do limite de contexto: o
	// pacote não tokeniza nem faz chamadas só para contar tokens.
	MaxInputBytes int `env:"AI_MAX_INPUT_BYTES"`
	// Timeout vale para cada tentativa (padrão 30s).
	Timeout time.Duration `env:"AI_TIMEOUT"`
	// MaxAttempts é o total de chamadas por Generate, contando a primeira
	// (padrão 3). Só falhas transitórias são repetidas.
	MaxAttempts int `env:"AI_MAX_ATTEMPTS"`
	// RetryBaseDelay e RetryMaxDelay definem a espera exponencial entre
	// tentativas (padrão 500ms e 5s).
	RetryBaseDelay time.Duration `env:"AI_RETRY_BASE_DELAY"`
	RetryMaxDelay  time.Duration `env:"AI_RETRY_MAX_DELAY"`

	// HTTPClient substitui o cliente HTTP dos SDKs (testes e proxies).
	HTTPClient *http.Client `env:"-"`
	// Logger recebe só metadados (provedor, modelo, tentativa, status,
	// tokens); nunca conversa, prompts nem chaves. Nil usa slog.Default().
	Logger *slog.Logger `env:"-"`

	// sleep espera entre tentativas; testes o trocam para não esperar.
	sleep func(ctx context.Context, d time.Duration) error
}

// LogValue impede que a chave vaze se a Config for logada.
func (c Config) LogValue() slog.Value {
	return slog.GroupValue(
		slog.String("provider", c.Provider),
		slog.String("model", c.Model),
		slog.Bool("api_key_set", c.APIKey != ""),
	)
}

// String também esconde a chave em fmt (%v, %+v).
func (c Config) String() string {
	return fmt.Sprintf("ai.Config{provider=%s model=%s}", c.Provider, c.Model)
}

func (c Config) withDefaults() Config {
	if c.MaxOutputTokens == 0 {
		c.MaxOutputTokens = defaultMaxOutputTokens
	}
	if c.MaxInputBytes == 0 {
		c.MaxInputBytes = defaultMaxInputBytes
	}
	if c.Timeout == 0 {
		c.Timeout = defaultTimeout
	}
	if c.MaxAttempts == 0 {
		c.MaxAttempts = defaultMaxAttempts
	}
	if c.RetryBaseDelay == 0 {
		c.RetryBaseDelay = defaultRetryBaseDelay
	}
	if c.RetryMaxDelay == 0 {
		c.RetryMaxDelay = defaultRetryMaxDelay
	}
	if c.Logger == nil {
		c.Logger = slog.Default()
	}
	return c
}

func (c Config) validate() error {
	var errs []error
	switch c.Provider {
	case ProviderClaude, ProviderGemini:
		if c.Model == "" {
			errs = append(errs, errors.New("model is required"))
		}
		if c.APIKey == "" {
			errs = append(errs, errors.New("api key is required"))
		}
	case ProviderSimulator:
	default:
		errs = append(errs, fmt.Errorf("unknown provider %q", c.Provider))
	}
	if c.MaxOutputTokens < 1 || c.MaxOutputTokens > maxOutputTokensLimit {
		errs = append(errs, fmt.Errorf("max output tokens must be between 1 and %d", maxOutputTokensLimit))
	}
	if c.MaxInputBytes < 1 {
		errs = append(errs, errors.New("max input bytes must be positive"))
	}
	if c.Timeout < 0 {
		errs = append(errs, errors.New("timeout must be positive"))
	}
	if c.MaxAttempts < 1 || c.MaxAttempts > maxAttemptsLimit {
		errs = append(errs, fmt.Errorf("max attempts must be between 1 and %d", maxAttemptsLimit))
	}
	if c.RetryBaseDelay < 0 || c.RetryMaxDelay < 0 || c.RetryMaxDelay < c.RetryBaseDelay {
		errs = append(errs, errors.New("retry delays must be positive and max >= base"))
	}
	if err := errors.Join(errs...); err != nil {
		return fmt.Errorf("ai: invalid config: %w", err)
	}
	return nil
}

// New devolve o provedor escolhido pela Config.
func New(cfg Config) (Provider, error) {
	cfg = cfg.withDefaults()
	if err := cfg.validate(); err != nil {
		return nil, err
	}
	// As chamadas aos provedores viram segmentos externos e propagam o
	// traceparent quando o ctx traz uma transação do New Relic.
	cfg.HTTPClient = observability.HTTPClient(cfg.HTTPClient)
	switch cfg.Provider {
	case ProviderClaude:
		return newClaude(cfg), nil
	case ProviderGemini:
		return newGemini(cfg)
	default:
		return NewSimulator(cfg, Echo), nil
	}
}
