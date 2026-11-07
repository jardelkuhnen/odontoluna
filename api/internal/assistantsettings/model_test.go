package assistantsettings

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jardelkuhnen/odontoluna/api/internal/platform/httpx"
)

func TestNormalize(t *testing.T) {
	t.Parallel()
	long := "m" + strings.Repeat("a", 127)
	cases := []struct {
		name     string
		provider string
		model    string
		want     Selection
		field    string
	}{
		{name: "simulator", provider: ProviderSimulator, want: Selection{Provider: ProviderSimulator}},
		{name: "simulator trims empty model", provider: " simulator ", model: "  ", want: Selection{Provider: ProviderSimulator}},
		{name: "claude", provider: ProviderClaude, model: "claude-sonnet-4-5", want: Selection{Provider: ProviderClaude, Model: "claude-sonnet-4-5"}},
		{name: "gemini trims", provider: " gemini ", model: " gemini-2.5-flash ", want: Selection{Provider: ProviderGemini, Model: "gemini-2.5-flash"}},
		{name: "model of one character", provider: ProviderClaude, model: "m", want: Selection{Provider: ProviderClaude, Model: "m"}},
		{name: "model at 128 characters", provider: ProviderGemini, model: long, want: Selection{Provider: ProviderGemini, Model: long}},
		{name: "digits dots colon underscore", provider: ProviderGemini, model: "gemini-2.5:flash_v1", want: Selection{Provider: ProviderGemini, Model: "gemini-2.5:flash_v1"}},
		{name: "empty provider", field: "provider"},
		{name: "blank provider", provider: "  ", field: "provider"},
		{name: "unknown provider", provider: "openai", model: "gpt", field: "provider"},
		{name: "provider case", provider: "Claude", model: "m", field: "provider"},
		{name: "simulator with model", provider: ProviderSimulator, model: "echo", field: "model"},
		{name: "claude without model", provider: ProviderClaude, field: "model"},
		{name: "gemini blank model", provider: ProviderGemini, model: "  ", field: "model"},
		{name: "model too long", provider: ProviderClaude, model: long + "x", field: "model"},
		{name: "space inside model", provider: ProviderClaude, model: "claude sonnet", field: "model"},
		{name: "slash", provider: ProviderGemini, model: "models/gemini", field: "model"},
		{name: "leading dot", provider: ProviderClaude, model: ".model", field: "model"},
		{name: "anthropic key prefix", provider: ProviderClaude, model: "sk-ant-secret", field: "model"},
		{name: "google key prefix", provider: ProviderGemini, model: "AIzaSySecret", field: "model"},
		{name: "bearer", provider: ProviderClaude, model: "bearer-token", field: "model"},
		{name: "api key word", provider: ProviderGemini, model: "my_api_key", field: "model"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, err := Normalize(tc.provider, tc.model)
			if tc.field == "" {
				require.NoError(t, err)
				assert.Equal(t, tc.want, got)
				return
			}
			var he *httpx.Error
			require.ErrorAs(t, err, &he)
			assert.Equal(t, "validation_error", he.Code)
			assert.Contains(t, he.Fields, tc.field)
			assert.Empty(t, got.Provider)
			assert.Empty(t, got.Model)
		})
	}
}

func TestProviderNamesMatchContract(t *testing.T) {
	t.Parallel()
	// Literais de ai.Config.Provider. Não importar internal/ai daqui.
	assert.Equal(t, "simulator", ProviderSimulator)
	assert.Equal(t, "claude", ProviderClaude)
	assert.Equal(t, "gemini", ProviderGemini)
}

func TestValidModelBoundaries(t *testing.T) {
	t.Parallel()
	assert.True(t, validModel("A"))
	assert.True(t, validModel("9"))
	assert.False(t, validModel(""))
	assert.False(t, validModel("sk-ok"))
	assert.False(t, validModel("modelAIzaX"))
	assert.False(t, validModel("API_KEY"))
	assert.False(t, validModel("BeArEr"))
}
