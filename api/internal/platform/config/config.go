// Package config lê a configuração das variáveis de ambiente.
package config

import (
	"errors"

	"github.com/caarlos0/env/v11"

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
	// TrustedProxyHops é quantos proxies confiáveis ficam entre o cliente e a
	// API (Render: 1). Com 0, o IP do cliente é o do socket e o
	// X-Forwarded-For é ignorado (ele é forjável). Alimenta a trilha de
	// auditoria da assinatura.
	TrustedProxyHops int `env:"TRUSTED_PROXY_HOPS" envDefault:"0"`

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
