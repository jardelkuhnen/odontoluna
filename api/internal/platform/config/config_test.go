package config

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jardelkuhnen/odontoluna/api/internal/platform/storage"
)

// Sem t.Parallel: t.Setenv altera o ambiente do processo.

var secret = strings.Repeat("s", MinJWTSecretLen)

func setRequired(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://localhost/db")
	t.Setenv("JWT_SECRET", secret)
	t.Setenv("STORAGE_ENDPOINT", "http://localhost:9000")
	t.Setenv("STORAGE_REGION", "us-east-1")
	t.Setenv("STORAGE_BUCKET", "documents")
	t.Setenv("STORAGE_ACCESS_KEY_ID", "key")
	t.Setenv("STORAGE_SECRET_ACCESS_KEY", "sec")
}

// wantStorage são os valores de setRequired nos campos de storage.
var wantStorage = storage.Config{
	Endpoint: "http://localhost:9000", Region: "us-east-1", Bucket: "documents",
	AccessKeyID: "key", SecretAccessKey: "sec",
}

func TestLoadDefaults(t *testing.T) {
	setRequired(t)
	t.Setenv("HTTP_ADDR", "")
	t.Setenv("PORT", "")
	t.Setenv("CORS_ORIGINS", "")
	t.Setenv("APP_URL", "")
	t.Setenv("SMTP_HOST", "")
	t.Setenv("SMTP_PORT", "")
	t.Setenv("MAIL_FROM", "")

	cfg, err := Load()

	require.NoError(t, err)
	assert.Equal(t, Config{
		DatabaseURL: "postgres://localhost/db",
		HTTPAddr:    ":8080",
		AppURL:      "http://localhost:3000",
		JWTSecret:   secret,
		SMTPHost:    "localhost",
		SMTPPort:    1025,
		MailFrom:    "OdontoLuna <nao-responda@odontoluna.dev>",

		StorageEndpoint: "http://localhost:9000", StorageRegion: "us-east-1", StorageBucket: "documents",
		StorageAccessKeyID: "key", StorageSecretAccessKey: "sec",
	}, cfg)
	assert.Equal(t, wantStorage, cfg.Storage())
}

func TestLoadFromEnv(t *testing.T) {
	setRequired(t)
	t.Setenv("DATABASE_URL", "postgres://db/x")
	t.Setenv("HTTP_ADDR", ":9090")
	t.Setenv("PORT", "8081")
	t.Setenv("CORS_ORIGINS", "https://a.vercel.app,https://b.vercel.app")
	t.Setenv("APP_URL", "https://app.odontoluna.com.br")
	t.Setenv("SMTP_HOST", "smtp.example.com")
	t.Setenv("SMTP_PORT", "587")
	t.Setenv("SMTP_USERNAME", "user")
	t.Setenv("SMTP_PASSWORD", "pass")
	t.Setenv("MAIL_FROM", "Clínica <x@example.com>")

	cfg, err := Load()

	require.NoError(t, err)
	assert.Equal(t, Config{
		DatabaseURL:  "postgres://db/x",
		HTTPAddr:     ":9090",
		Port:         "8081",
		CORSOrigins:  []string{"https://a.vercel.app", "https://b.vercel.app"},
		AppURL:       "https://app.odontoluna.com.br",
		JWTSecret:    secret,
		SMTPHost:     "smtp.example.com",
		SMTPPort:     587,
		SMTPUsername: "user",
		SMTPPassword: "pass",
		MailFrom:     "Clínica <x@example.com>",

		StorageEndpoint: "http://localhost:9000", StorageRegion: "us-east-1", StorageBucket: "documents",
		StorageAccessKeyID: "key", StorageSecretAccessKey: "sec",
	}, cfg)
}

func TestLoadRequired(t *testing.T) {
	for _, name := range []string{
		"DATABASE_URL", "JWT_SECRET", "STORAGE_ENDPOINT", "STORAGE_REGION",
		"STORAGE_BUCKET", "STORAGE_ACCESS_KEY_ID", "STORAGE_SECRET_ACCESS_KEY",
	} {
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

func TestListenAddr(t *testing.T) {
	t.Parallel()
	tests := []struct{ name, httpAddr, port, want string }{
		{"padrão", "", "", ":8080"},
		{"PORT do Render", "", "8081", ":8081"},
		{"HTTP_ADDR vence PORT", ":9090", "8081", ":9090"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.want, listenAddr(tt.httpAddr, tt.port))
		})
	}
}

func TestLoadAIKeysAreOptional(t *testing.T) {
	setRequired(t)
	t.Setenv("AI_CLAUDE_API_KEY", "")
	t.Setenv("AI_GEMINI_API_KEY", "")

	cfg, err := Load()

	require.NoError(t, err)
	assert.Empty(t, cfg.AIClaudeAPIKey)
	assert.Empty(t, cfg.AIGeminiAPIKey)
}

func TestLoadAIKeysFromEnv(t *testing.T) {
	setRequired(t)
	t.Setenv("AI_CLAUDE_API_KEY", "claude-key")
	t.Setenv("AI_GEMINI_API_KEY", "gemini-key")

	cfg, err := Load()

	require.NoError(t, err)
	assert.Equal(t, "claude-key", cfg.AIClaudeAPIKey)
	assert.Equal(t, "gemini-key", cfg.AIGeminiAPIKey)
}
