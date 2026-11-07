package assist

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jardelkuhnen/odontoluna/api/internal/ai"
	"github.com/jardelkuhnen/odontoluna/api/internal/assistantsettings"
	"github.com/jardelkuhnen/odontoluna/api/internal/selfschedule"
)

func TestClinicConfig(t *testing.T) {
	t.Parallel()
	// A base só empresta limites: provedor, modelo e chave dela são trocados.
	base := ai.Config{
		Provider: ai.ProviderGemini, Model: "base-model", APIKey: "base-key",
		MaxAttempts: 2, Timeout: 7 * time.Second, MaxOutputTokens: 300,
	}
	cases := []struct {
		name  string
		sel   assistantsettings.Selection
		state assistantsettings.State
		key   string
		want  ai.Config
		err   error
	}{
		{
			name:  "simulator ignores base provider, model and key",
			sel:   assistantsettings.Selection{Provider: assistantsettings.ProviderSimulator},
			state: assistantsettings.StateSimulator,
			want:  ai.Config{Provider: ai.ProviderSimulator, MaxAttempts: 2, Timeout: 7 * time.Second, MaxOutputTokens: 300},
		},
		{
			name:  "claude with key",
			sel:   assistantsettings.Selection{Provider: assistantsettings.ProviderClaude, Model: "claude-sonnet-4-5"},
			state: assistantsettings.StateCredentialsPresent,
			key:   "claude-key",
			want:  ai.Config{Provider: ai.ProviderClaude, Model: "claude-sonnet-4-5", APIKey: "claude-key", MaxAttempts: 2, Timeout: 7 * time.Second, MaxOutputTokens: 300},
		},
		{
			name:  "gemini with key",
			sel:   assistantsettings.Selection{Provider: assistantsettings.ProviderGemini, Model: "gemini-2.5-flash"},
			state: assistantsettings.StateCredentialsPresent,
			key:   "gemini-key",
			want:  ai.Config{Provider: ai.ProviderGemini, Model: "gemini-2.5-flash", APIKey: "gemini-key", MaxAttempts: 2, Timeout: 7 * time.Second, MaxOutputTokens: 300},
		},
		{
			name:  "claude without key is unavailable",
			sel:   assistantsettings.Selection{Provider: assistantsettings.ProviderClaude, Model: "claude-sonnet-4-5"},
			state: assistantsettings.StateMissingCredentials,
			err:   ErrProviderUnavailable,
		},
		{
			name:  "gemini without key is unavailable",
			sel:   assistantsettings.Selection{Provider: assistantsettings.ProviderGemini, Model: "gemini-2.5-flash"},
			state: assistantsettings.StateMissingCredentials,
			err:   ErrProviderUnavailable,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, err := clinicConfig(base, tc.sel, tc.state, tc.key)
			if tc.err != nil {
				assert.ErrorIs(t, err, tc.err)
				assert.Equal(t, ai.Config{}, got)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tc.want, got)
		})
	}
}

func TestSetupCode(t *testing.T) {
	t.Parallel()
	assert.Equal(t, "provider_unavailable", setupCode(ErrProviderUnavailable))
	assert.Equal(t, "provider_unavailable", setupCode(fmt.Errorf("wrap: %w", ErrProviderUnavailable)))
	assert.Equal(t, "provider_setup_failed", setupCode(errors.New("sk-secret-in-error")))
	assert.Equal(t, "provider_setup_failed", setupCode(nil))
}

func TestConverseHandsOffWhenProviderIsUnavailable(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		src  ProviderSource
		code string
	}{
		{"no key", func(context.Context, uuid.UUID) (ai.Provider, error) { return nil, ErrProviderUnavailable }, "provider_unavailable"},
		{"setup error", func(context.Context, uuid.UUID) (ai.Provider, error) { return nil, errors.New("sk-secret-in-error") }, "provider_setup_failed"},
		{"nil provider", func(context.Context, uuid.UUID) (ai.Provider, error) { return nil, nil }, "provider_setup_failed"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var logs bytes.Buffer
			o, err := New(tc.src, selfschedule.NewService(nil, nil, nil, nil, nil, nil, nil), NewRepository(nil),
				WithLogger(slog.New(slog.NewTextHandler(&logs, nil))))
			require.NoError(t, err)
			sess := &session{}

			reply := o.converseOK(context.Background(), sess, selfschedule.Identity{}, "quero agendar")

			assert.Equal(t, Reply{Text: msgUnsafe, Outcome: OutcomeHandoff}, reply)
			assert.Empty(t, sess.messages, "a mensagem não entra no contexto de um modelo que não abriu")
			assert.Nil(t, sess.pending)
			assert.Contains(t, logs.String(), "code="+tc.code)
			assert.NotContains(t, logs.String(), "sk-secret-in-error")
		})
	}
}

func TestConverseAsksTheSourceForTheIdentityClinic(t *testing.T) {
	t.Parallel()
	var asked []uuid.UUID
	var calls int
	src := func(_ context.Context, clinicID uuid.UUID) (ai.Provider, error) {
		asked = append(asked, clinicID)
		return scripted{fn: func(ai.Request) (*ai.Response, error) {
			calls++
			return &ai.Response{Text: "ignorado", StopReason: ai.StopEndTurn}, nil
		}}, nil
	}
	o, err := New(src, selfschedule.NewService(nil, nil, nil, nil, nil, nil, nil), NewRepository(nil),
		WithLogger(slog.New(slog.NewTextHandler(&bytes.Buffer{}, nil))))
	require.NoError(t, err)

	reply := o.converseOK(context.Background(), &session{}, selfschedule.Identity{}, "oi")

	assert.Equal(t, Reply{Text: msgHelp, Outcome: OutcomeReply}, reply)
	assert.Equal(t, []uuid.UUID{uuid.Nil}, asked, "uma consulta por mensagem, com a clínica da identidade")
	assert.Equal(t, 1, calls)
}
