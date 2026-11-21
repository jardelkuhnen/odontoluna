// Package config lê a configuração das variáveis de ambiente.
package config

import (
	"errors"
	"fmt"
	"net/netip"

	"github.com/caarlos0/env/v11"

	"github.com/jardelkuhnen/odontoluna/api/internal/platform/httpx"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/observability"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/storage"
)

// MinJWTSecretLen é o tamanho mínimo do segredo HS256 (256 bits).
const MinJWTSecretLen = 32

type Config struct {
	DatabaseURL string `env:"DATABASE_URL,required,notEmpty"`
	// HTTPAddr tem prioridade; sem ele, usa PORT (Render) e por fim :8080.
	HTTPAddr string `env:"HTTP_ADDR"`
	Port     string `env:"PORT"`
	// AppURL é a origem do frontend: base dos links dos e-mails e sempre
	// liberada no CORS.
	AppURL string `env:"APP_URL" envDefault:"http://localhost:3000"`
	// CORSOrigins são origens extras liberadas no CORS, separadas por vírgula
	// (ex.: domínios de preview da Vercel).
	CORSOrigins []string `env:"CORS_ORIGINS" envSeparator:","`
	JWTSecret   string   `env:"JWT_SECRET,required,notEmpty"`

	// TrustedProxiesRaw são os proxies reversos confiáveis (CIDRs ou IPs,
	// separados por vírgula). Só de uma conexão vinda deles a API lê o IP
	// do cliente em CF-Connecting-IP, True-Client-IP ou X-Forwarded-For;
	// vazio (padrão), vale o IP do socket. Load o converte em TrustedProxies.
	TrustedProxiesRaw []string `env:"TRUSTED_PROXIES" envSeparator:","`
	TrustedProxies    []netip.Prefix

	// SMTP de saída dos e-mails; o padrão é o mailpit local. Sem usuário,
	// envia sem autenticação.
	SMTPHost     string `env:"SMTP_HOST" envDefault:"localhost"`
	SMTPPort     int    `env:"SMTP_PORT" envDefault:"1025"`
	SMTPUsername string `env:"SMTP_USERNAME"`
	SMTPPassword string `env:"SMTP_PASSWORD"`
	MailFrom     string `env:"MAIL_FROM" envDefault:"OdontoLuna <nao-responda@odontoluna.dev>"`

	// Object storage privado dos documentos do paciente (S3-compatível:
	// Supabase Storage, MinIO). O endpoint precisa ser alcançável pelo
	// navegador, que usa as URLs assinadas direto contra ele.
	StorageEndpoint        string `env:"STORAGE_ENDPOINT,required,notEmpty"`
	StorageRegion          string `env:"STORAGE_REGION,required,notEmpty"`
	StorageBucket          string `env:"STORAGE_BUCKET,required,notEmpty"`
	StorageAccessKeyID     string `env:"STORAGE_ACCESS_KEY_ID,required,notEmpty"`
	StorageSecretAccessKey string `env:"STORAGE_SECRET_ACCESS_KEY,required,notEmpty"`

	// Chaves dos provedores de IA do atendimento. São opcionais: sem chave,
	// a clínica que escolheu aquele provedor é encaminhada à recepção e
	// nenhuma chamada é feita (docs/adr/0009). Nunca vão ao frontend nem
	// ao log.
	AIClaudeAPIKey string `env:"AI_CLAUDE_API_KEY"`
	AIGeminiAPIKey string `env:"AI_GEMINI_API_KEY"`

	// New Relic (APM, traces e logs). Desligado por padrão: sem
	// NEW_RELIC_ENABLED=true nenhuma conexão externa é aberta. A licença só
	// existe no ambiente do Render e do .env local; nunca no repositório
	// nem em log.
	NewRelicEnabled       bool   `env:"NEW_RELIC_ENABLED"`
	NewRelicAppName       string `env:"NEW_RELIC_APP_NAME" envDefault:"odontoluna-api-local"`
	NewRelicLicenseKey    string `env:"NEW_RELIC_LICENSE_KEY"`
	NewRelicLogForwarding bool   `env:"NEW_RELIC_LOG_FORWARDING_ENABLED" envDefault:"true"`
}

// Observability devolve a configuração do New Relic.
func (c Config) Observability() observability.Config {
	return observability.Config{
		Enabled: c.NewRelicEnabled, AppName: c.NewRelicAppName,
		LicenseKey: c.NewRelicLicenseKey, LogForwarding: c.NewRelicLogForwarding,
	}
}

// Storage devolve a configuração do bucket.
func (c Config) Storage() storage.Config {
	return storage.Config{
		Endpoint: c.StorageEndpoint, Region: c.StorageRegion, Bucket: c.StorageBucket,
		AccessKeyID: c.StorageAccessKeyID, SecretAccessKey: c.StorageSecretAccessKey,
	}
}

// Load falha se faltar variável obrigatória; a API não sobe sem ela.
func Load() (Config, error) {
	cfg, err := env.ParseAs[Config]()
	if err != nil {
		return Config{}, err
	}
	if len(cfg.JWTSecret) < MinJWTSecretLen {
		return Config{}, errors.New("config: JWT_SECRET precisa de pelo menos 32 bytes (gere com: openssl rand -base64 48)")
	}
	if cfg.TrustedProxies, err = httpx.ParseTrustedProxies(cfg.TrustedProxiesRaw); err != nil {
		return Config{}, fmt.Errorf("config: %w", err)
	}
	cfg.HTTPAddr = listenAddr(cfg.HTTPAddr, cfg.Port)
	return cfg, nil
}

func listenAddr(httpAddr, port string) string {
	switch {
	case httpAddr != "":
		return httpAddr
	case port != "":
		return ":" + port
	default:
		return ":8080"
	}
}
