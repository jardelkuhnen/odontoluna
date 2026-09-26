package config

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Sem t.Parallel: t.Setenv altera o ambiente do processo.

var secret = strings.Repeat("s", MinJWTSecretLen)

func setRequired(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://localhost/db")
	t.Setenv("JWT_SECRET", secret)
}

func TestLoadDefaults(t *testing.T) {
	setRequired(t)
	t.Setenv("HTTP_ADDR", "")
	t.Setenv("APP_URL", "")

	cfg, err := Load()

	require.NoError(t, err)
	assert.Equal(t, Config{
		DatabaseURL: "postgres://localhost/db",
		HTTPAddr:    ":8080",
		AppURL:      "http://localhost:3000",
		JWTSecret:   secret,
	}, cfg)
}

func TestLoadFromEnv(t *testing.T) {
	setRequired(t)
	t.Setenv("DATABASE_URL", "postgres://db/x")
	t.Setenv("HTTP_ADDR", ":9090")
	t.Setenv("APP_URL", "https://app.odontoluna.com.br")

	cfg, err := Load()

	require.NoError(t, err)
	assert.Equal(t, Config{
		DatabaseURL: "postgres://db/x",
		HTTPAddr:    ":9090",
		AppURL:      "https://app.odontoluna.com.br",
		JWTSecret:   secret,
	}, cfg)
}

func TestLoadRequired(t *testing.T) {
	for _, name := range []string{"DATABASE_URL", "JWT_SECRET"} {
		t.Run(name, func(t *testing.T) {
			setRequired(t)
			t.Setenv(name, "")

			_, err := Load()

			assert.ErrorContains(t, err, name)
		})
	}
}

func TestLoadJWTSecretLength(t *testing.T) {
	setRequired(t)
	t.Setenv("JWT_SECRET", secret[1:])

	_, err := Load()

	assert.ErrorContains(t, err, "JWT_SECRET precisa de pelo menos 32 bytes")
}
