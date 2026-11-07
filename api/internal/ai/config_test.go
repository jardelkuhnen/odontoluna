package ai

import (
	"context"
	"testing"
	"time"

	"github.com/caarlos0/env/v11"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestConfigFromEnv(t *testing.T) {
	t.Setenv("AI_PROVIDER", "gemini")
	t.Setenv("AI_MODEL", "algum-modelo")
	t.Setenv("AI_API_KEY", "chave")
	t.Setenv("AI_MAX_OUTPUT_TOKENS", "512")
	t.Setenv("AI_MAX_INPUT_BYTES", "9000")
	t.Setenv("AI_TIMEOUT", "7s")
	t.Setenv("AI_MAX_ATTEMPTS", "4")
	t.Setenv("AI_RETRY_BASE_DELAY", "250ms")
	t.Setenv("AI_RETRY_MAX_DELAY", "3s")

	var cfg Config
	require.NoError(t, env.Parse(&cfg))

	assert.Equal(t, "gemini", cfg.Provider)
	assert.Equal(t, "algum-modelo", cfg.Model)
	assert.Equal(t, "chave", cfg.APIKey)
	assert.Equal(t, 512, cfg.MaxOutputTokens)
	assert.Equal(t, 9000, cfg.MaxInputBytes)
	assert.Equal(t, 7*time.Second, cfg.Timeout)
	assert.Equal(t, 4, cfg.MaxAttempts)
	assert.Equal(t, 250*time.Millisecond, cfg.RetryBaseDelay)
	assert.Equal(t, 3*time.Second, cfg.RetryMaxDelay)
	assert.Nil(t, cfg.HTTPClient)
}

func TestConfigDefaults(t *testing.T) {
	t.Parallel()
	cfg := Config{}.withDefaults()

	assert.Equal(t, 2048, cfg.MaxOutputTokens)
	assert.Equal(t, 200_000, cfg.MaxInputBytes)
	assert.Equal(t, 30*time.Second, cfg.Timeout)
	assert.Equal(t, 3, cfg.MaxAttempts)
	assert.Equal(t, 500*time.Millisecond, cfg.RetryBaseDelay)
	assert.Equal(t, 5*time.Second, cfg.RetryMaxDelay)
	assert.NotNil(t, cfg.Logger)

	custom := Config{MaxOutputTokens: 1, MaxInputBytes: 2, Timeout: 3, MaxAttempts: 4, RetryBaseDelay: 5, RetryMaxDelay: 6}.withDefaults()
	assert.Equal(t, Config{
		MaxOutputTokens: 1, MaxInputBytes: 2, Timeout: 3, MaxAttempts: 4, RetryBaseDelay: 5, RetryMaxDelay: 6, Logger: custom.Logger,
	}, custom)
}

func TestConfigValidate(t *testing.T) {
	t.Parallel()
	valid := func(mod func(*Config)) Config {
		c := Config{Provider: ProviderClaude, Model: "m", APIKey: "k"}.withDefaults()
		if mod != nil {
			mod(&c)
		}
		return c
	}
	cases := []struct {
		name string
		cfg  Config
		ok   bool
	}{
		{"claude", valid(nil), true},
		{"gemini", valid(func(c *Config) { c.Provider = ProviderGemini }), true},
		{"simulator needs no model nor key", valid(func(c *Config) { c.Provider, c.Model, c.APIKey = ProviderSimulator, "", "" }), true},
		{"no provider", valid(func(c *Config) { c.Provider = "" }), false},
		{"unknown provider", valid(func(c *Config) { c.Provider = "openai" }), false},
		{"claude without model (no default model)", valid(func(c *Config) { c.Model = "" }), false},
		{"gemini without model", valid(func(c *Config) { c.Provider, c.Model = ProviderGemini, "" }), false},
		{"without key", valid(func(c *Config) { c.APIKey = "" }), false},
		{"output tokens low", valid(func(c *Config) { c.MaxOutputTokens = 0 }), false},
		{"output tokens at minimum", valid(func(c *Config) { c.MaxOutputTokens = 1 }), true},
		{"input bytes at minimum", valid(func(c *Config) { c.MaxInputBytes = 1 }), true},
		{"attempts at minimum", valid(func(c *Config) { c.MaxAttempts = 1 }), true},
		{"output tokens at limit", valid(func(c *Config) { c.MaxOutputTokens = maxOutputTokensLimit }), true},
		{"output tokens over limit", valid(func(c *Config) { c.MaxOutputTokens = maxOutputTokensLimit + 1 }), false},
		{"input bytes zero", valid(func(c *Config) { c.MaxInputBytes = 0 }), false},
		{"negative timeout", valid(func(c *Config) { c.Timeout = -1 }), false},
		{"attempts zero", valid(func(c *Config) { c.MaxAttempts = 0 }), false},
		{"attempts at limit", valid(func(c *Config) { c.MaxAttempts = maxAttemptsLimit }), true},
		{"attempts over limit", valid(func(c *Config) { c.MaxAttempts = maxAttemptsLimit + 1 }), false},
		{"negative base delay", valid(func(c *Config) { c.RetryBaseDelay = -1 }), false},
		{"negative max delay", valid(func(c *Config) { c.RetryMaxDelay = -1 }), false},
		{"max delay below base", valid(func(c *Config) { c.RetryBaseDelay, c.RetryMaxDelay = 2, 1 }), false},
		{"max delay equal to base", valid(func(c *Config) { c.RetryBaseDelay, c.RetryMaxDelay = 2, 2 }), true},
	}
	for _, tc := range cases {
		err := tc.cfg.validate()
		if tc.ok {
			assert.NoError(t, err, tc.name)
		} else {
			assert.Error(t, err, tc.name)
		}
	}
}

func TestNew(t *testing.T) {
	t.Parallel()

	t.Run("selects each implementation", func(t *testing.T) {
		t.Parallel()
		for _, name := range []string{ProviderClaude, ProviderGemini, ProviderSimulator} {
			p, err := New(Config{Provider: name, Model: "m", APIKey: "k"})
			require.NoError(t, err, name)
			assert.NotNil(t, p)
		}
		sim, err := New(Config{Provider: ProviderSimulator})
		require.NoError(t, err)
		resp, err := sim.Generate(context.Background(), userRequest("oi"))
		require.NoError(t, err)
		assert.Equal(t, "Simulador: mensagem recebida.", resp.Text)
	})

	t.Run("rejects invalid config", func(t *testing.T) {
		t.Parallel()
		p, err := New(Config{Provider: ProviderClaude, APIKey: "k"})

		assert.Nil(t, p)
		assert.ErrorContains(t, err, "model is required")
	})
}

func TestConfigWait(t *testing.T) {
	t.Parallel()

	t.Run("waits and returns", func(t *testing.T) {
		t.Parallel()
		start := time.Now()

		require.NoError(t, Config{}.wait(context.Background(), 20*time.Millisecond))

		assert.GreaterOrEqual(t, time.Since(start), 20*time.Millisecond)
	})

	t.Run("stops when the context ends", func(t *testing.T) {
		t.Parallel()
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		start := time.Now()

		err := Config{}.wait(ctx, time.Hour)

		assert.ErrorIs(t, err, context.Canceled)
		assert.Less(t, time.Since(start), time.Second)
	})
}
