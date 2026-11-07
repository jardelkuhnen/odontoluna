package assistantsettings

import (
	"bytes"
	"fmt"
	"log/slog"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestStateOf(t *testing.T) {
	t.Parallel()
	both := NewCredentials("claude-key", "gemini-key")
	onlyClaude := NewCredentials("claude-key", "")
	onlyGemini := NewCredentials("", "gemini-key")
	none := NewCredentials("", "")
	blank := NewCredentials("  ", "\t")
	cases := []struct {
		name     string
		provider string
		creds    Credentials
		want     State
	}{
		{"simulator needs no key", ProviderSimulator, none, StateSimulator},
		{"simulator ignores keys", ProviderSimulator, both, StateSimulator},
		{"claude with key", ProviderClaude, both, StateCredentialsPresent},
		{"claude with only its key", ProviderClaude, onlyClaude, StateCredentialsPresent},
		{"claude does not use the gemini key", ProviderClaude, onlyGemini, StateMissingCredentials},
		{"gemini with key", ProviderGemini, both, StateCredentialsPresent},
		{"gemini with only its key", ProviderGemini, onlyGemini, StateCredentialsPresent},
		{"gemini does not use the claude key", ProviderGemini, onlyClaude, StateMissingCredentials},
		{"claude without keys", ProviderClaude, none, StateMissingCredentials},
		{"blank key is no key", ProviderGemini, blank, StateMissingCredentials},
		{"unknown provider fails closed", "openai", both, StateMissingCredentials},
		{"empty provider fails closed", "", both, StateMissingCredentials},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tc.want, stateOf(tc.provider, tc.creds))
		})
	}
}

func TestCredentialsKey(t *testing.T) {
	t.Parallel()
	c := NewCredentials("  claude-key ", " gemini-key\n")
	assert.Equal(t, "claude-key", c.key(ProviderClaude))
	assert.Equal(t, "gemini-key", c.key(ProviderGemini))
	assert.Empty(t, c.key(ProviderSimulator))
	assert.Empty(t, c.key("openai"))
}

func TestCredentialsNeverPrintKeys(t *testing.T) {
	t.Parallel()
	c := NewCredentials("claude-secret-1", "gemini-secret-2")
	var logs bytes.Buffer
	slog.New(slog.NewJSONHandler(&logs, nil)).Info("creds", "creds", c)
	for _, out := range []string{
		fmt.Sprint(c), fmt.Sprintf("%v", c), fmt.Sprintf("%+v", c), fmt.Sprintf("%#v", c), logs.String(),
	} {
		assert.NotContains(t, out, "secret")
	}
	assert.Contains(t, logs.String(), `"claude_key_set":true`)
	assert.Contains(t, logs.String(), `"gemini_key_set":true`)

	logs.Reset()
	slog.New(slog.NewJSONHandler(&logs, nil)).Info("creds", "creds", NewCredentials("", ""))
	assert.Contains(t, logs.String(), `"claude_key_set":false`)
	assert.Contains(t, logs.String(), `"gemini_key_set":false`)
}

func TestResolvedExposesKeyOnlyThroughAPIKey(t *testing.T) {
	t.Parallel()
	r := Resolved{
		Selection: Selection{Provider: ProviderClaude, Model: "claude-sonnet-4-5"},
		State:     StateCredentialsPresent,
		apiKey:    "claude-secret-1",
	}
	assert.Equal(t, "claude-secret-1", r.APIKey())
	assert.Equal(t, "assistantsettings.Resolved{claude claude-sonnet-4-5 credentials_present}", r.String())
	for _, out := range []string{fmt.Sprint(r), fmt.Sprintf("%+v", r), fmt.Sprintf("%#v", r)} {
		assert.NotContains(t, out, "secret")
	}
}

func TestChannelIsNeverActive(t *testing.T) {
	t.Parallel()
	for _, state := range []State{StateSimulator, StateMissingCredentials, StateCredentialsPresent} {
		assert.False(t, toResponse(Selection{Provider: ProviderClaude, Model: "m"}, state).Integration.ChannelActive, state)
	}
}
