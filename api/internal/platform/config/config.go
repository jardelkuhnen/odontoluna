// Package config lê a configuração das variáveis de ambiente.
package config

import (
	"errors"

	"github.com/caarlos0/env/v11"
)

// MinJWTSecretLen é o tamanho mínimo do segredo HS256 (256 bits).
const MinJWTSecretLen = 32

type Config struct {
	DatabaseURL string `env:"DATABASE_URL,required,notEmpty"`
	HTTPAddr    string `env:"HTTP_ADDR" envDefault:":8080"`
	// AppURL é a origem do frontend, a única liberada no CORS.
	AppURL    string `env:"APP_URL" envDefault:"http://localhost:3000"`
	JWTSecret string `env:"JWT_SECRET,required,notEmpty"`

	// SMTP de saída dos e-mails; o padrão é o mailpit local. Sem usuário,
	// envia sem autenticação.
	SMTPHost     string `env:"SMTP_HOST" envDefault:"localhost"`
	SMTPPort     int    `env:"SMTP_PORT" envDefault:"1025"`
	SMTPUsername string `env:"SMTP_USERNAME"`
	SMTPPassword string `env:"SMTP_PASSWORD"`
	MailFrom     string `env:"MAIL_FROM" envDefault:"OdontoLuna <nao-responda@odontoluna.dev>"`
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
	return cfg, nil
}
