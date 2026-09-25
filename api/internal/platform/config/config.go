// Package config lê a configuração das variáveis de ambiente.
package config

import "github.com/caarlos0/env/v11"

type Config struct {
	DatabaseURL string `env:"DATABASE_URL,required,notEmpty"`
	HTTPAddr    string `env:"HTTP_ADDR" envDefault:":8080"`
	// AppURL é a origem do frontend, a única liberada no CORS.
	AppURL string `env:"APP_URL" envDefault:"http://localhost:3000"`
}

// Load falha se faltar variável obrigatória; a API não sobe sem ela.
func Load() (Config, error) {
	return env.ParseAs[Config]()
}
