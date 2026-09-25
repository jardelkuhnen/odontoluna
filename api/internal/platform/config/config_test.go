package config

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Sem t.Parallel: t.Setenv altera o ambiente do processo.

func TestLoadDefaults(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://localhost/db")
	t.Setenv("HTTP_ADDR", "")
	t.Setenv("APP_URL", "")

	cfg, err := Load()

	require.NoError(t, err)
	assert.Equal(t, Config{
		DatabaseURL: "postgres://localhost/db",
		HTTPAddr:    ":8080",
		AppURL:      "http://localhost:3000",
	}, cfg)
}

func TestLoadFromEnv(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://db/x")
	t.Setenv("HTTP_ADDR", ":9090")
	t.Setenv("APP_URL", "https://app.odontoluna.com.br")

	cfg, err := Load()

	require.NoError(t, err)
	assert.Equal(t, Config{
		DatabaseURL: "postgres://db/x",
		HTTPAddr:    ":9090",
		AppURL:      "https://app.odontoluna.com.br",
	}, cfg)
}

func TestLoadRequiresDatabaseURL(t *testing.T) {
	t.Setenv("DATABASE_URL", "")

	_, err := Load()

	assert.ErrorContains(t, err, "DATABASE_URL")
}
