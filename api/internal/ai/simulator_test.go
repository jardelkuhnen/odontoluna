package ai

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/url"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// quiet é uma Config de simulador sem logs no teste.
func quiet(mods ...func(*Config)) Config {
	c := Config{Logger: slog.New(slog.DiscardHandler)}
	for _, m := range mods {
		m(&c)
	}
	return c
}

func TestEcho(t *testing.T) {
	t.Parallel()
	sim := NewSimulator(quiet(), Echo)
	ctx := context.Background()

	t.Run("plain text", func(t *testing.T) {
		t.Parallel()
		resp, err := sim.Generate(ctx, userRequest("Bom dia"))

		require.NoError(t, err)
		assert.Equal(t, "Simulador: mensagem recebida.", resp.Text)
		assert.Equal(t, StopEndTurn, resp.StopReason)
		assert.Equal(t, 1, resp.Attempts)
		require.NotNil(t, resp.Usage)
		assert.Positive(t, resp.Usage.InputTokens)
		assert.Positive(t, resp.Usage.OutputTokens)
	})

	t.Run("usage is estimated from sizes", func(t *testing.T) {
		t.Parallel()
		req := Request{Messages: []Message{{Role: RoleUser, Text: "12345678"}}} // 8 bytes
		resp, err := sim.Generate(ctx, req)

		require.NoError(t, err)
		assert.Equal(t, &Usage{InputTokens: 2, OutputTokens: 8}, resp.Usage) // "Simulador: mensagem recebida." = 29 bytes -> (29+3)/4
	})

	t.Run("call directives become deterministic structured calls", func(t *testing.T) {
		t.Parallel()
		text := "/call find_slots {\"date\":\"2026-11-10\"}\n/call book_slot {\"slot\":\"09:00\"}"

		resp, err := sim.Generate(ctx, userRequest(text))

		require.NoError(t, err)
		assert.Equal(t, StopToolUse, resp.StopReason)
		require.Len(t, resp.ToolCalls, 2)
		assert.Equal(t, ToolCall{ID: "sim_1", Name: "find_slots", Arguments: json.RawMessage(`{"date":"2026-11-10"}`)}, resp.ToolCalls[0])
		assert.Equal(t, "sim_2", resp.ToolCalls[1].ID)
		assert.Equal(t, "book_slot", resp.ToolCalls[1].Name)
	})

	t.Run("call without arguments and blank lines", func(t *testing.T) {
		t.Parallel()
		resp, err := sim.Generate(ctx, userRequest("/call find_slots\n/call "))

		require.NoError(t, err)
		require.Len(t, resp.ToolCalls, 1)
		assert.JSONEq(t, `{}`, string(resp.ToolCalls[0].Arguments))
	})

	t.Run("ids continue after earlier calls in the conversation", func(t *testing.T) {
		t.Parallel()
		req := userRequest("/call find_slots {}")
		first, err := sim.Generate(ctx, req)
		require.NoError(t, err)
		req.Messages = append(req.Messages, first.AssistantMessage(),
			Message{Role: RoleTool, ToolResults: []ToolResult{{CallID: "sim_1", Content: "[]"}}},
			Message{Role: RoleUser, Text: "/call find_slots {}"})

		second, err := sim.Generate(ctx, req)

		require.NoError(t, err)
		assert.Equal(t, "sim_2", second.ToolCalls[0].ID)
	})

	t.Run("tool results", func(t *testing.T) {
		t.Parallel()
		req := userRequest("/call find_slots {}")
		first, err := sim.Generate(ctx, req)
		require.NoError(t, err)
		req.Messages = append(req.Messages, first.AssistantMessage(),
			Message{Role: RoleTool, ToolResults: []ToolResult{{CallID: "sim_1", Content: "[]"}}})

		resp, err := sim.Generate(ctx, req)

		require.NoError(t, err)
		assert.Equal(t, "Concluído: 1 resultado(s).", resp.Text)
		assert.Equal(t, StopEndTurn, resp.StopReason)
	})

	t.Run("a directive for an undefined function is rejected like a real provider", func(t *testing.T) {
		t.Parallel()
		_, err := sim.Generate(ctx, userRequest("/call apagar_tudo {}"))

		assert.ErrorIs(t, err, ErrInvalidResponse)
	})

	t.Run("invalid arguments are rejected", func(t *testing.T) {
		t.Parallel()
		_, err := sim.Generate(ctx, userRequest("/call find_slots [1]"))

		assert.ErrorIs(t, err, ErrInvalidResponse)
	})
}

func TestSimulatorScripted(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	t.Run("steps run in order and requests are recorded", func(t *testing.T) {
		t.Parallel()
		sim := NewSimulator(quiet(), Scripted(
			Step{Response: &Response{Text: "um", StopReason: StopEndTurn}},
			Step{Response: &Response{Text: "dois", StopReason: StopEndTurn}},
		))

		r1, err := sim.Generate(ctx, userRequest("a"))
		require.NoError(t, err)
		r2, err := sim.Generate(ctx, userRequest("b"))
		require.NoError(t, err)

		assert.Equal(t, "um", r1.Text)
		assert.Equal(t, "dois", r2.Text)
		reqs := sim.Requests()
		require.Len(t, reqs, 2)
		assert.Equal(t, "a", reqs[0].Messages[0].Text)
		assert.Equal(t, "b", reqs[1].Messages[0].Text)
	})

	t.Run("an exhausted script fails", func(t *testing.T) {
		t.Parallel()
		sim := NewSimulator(quiet(func(c *Config) { c.MaxAttempts = 1 }), Scripted())

		_, err := sim.Generate(ctx, userRequest("a"))

		assert.ErrorIs(t, err, ErrInvalidResponse)
	})

	t.Run("scripted failures go through retry and classification", func(t *testing.T) {
		t.Parallel()
		sl := &sleeps{}
		sim := NewSimulator(quiet(func(c *Config) { c.MaxAttempts, c.sleep = 3, sl.sleep }), Scripted(
			Step{Err: &Error{Kind: ErrRateLimited, Provider: ProviderSimulator, Retryable: true}},
			Step{Err: &url.Error{Op: "Post", URL: "https://x", Err: errors.New("falha de rede")}},
			Step{Response: &Response{Text: "ok", StopReason: StopEndTurn}},
		))

		resp, err := sim.Generate(ctx, userRequest("a"))

		require.NoError(t, err)
		assert.Equal(t, 3, resp.Attempts)
		assert.Len(t, sl.list(), 2)
		assert.Len(t, sim.Requests(), 3, "uma requisição por tentativa")
	})

	t.Run("invalid requests never reach the responder", func(t *testing.T) {
		t.Parallel()
		sim := NewSimulator(quiet(), Scripted(Step{Response: &Response{Text: "x", StopReason: StopEndTurn}}))

		_, err := sim.Generate(ctx, Request{})

		assert.ErrorIs(t, err, ErrInvalidRequest)
		assert.Empty(t, sim.Requests())
	})

	t.Run("input exactly at the limit is accepted", func(t *testing.T) {
		t.Parallel()
		req := Request{Messages: []Message{{Role: RoleUser, Text: "12345"}}}
		sim := NewSimulator(quiet(func(c *Config) { c.MaxInputBytes = 5 }), Echo)

		_, err := sim.Generate(ctx, req)
		require.NoError(t, err)

		req.Messages[0].Text = "123456"
		_, err = sim.Generate(ctx, req)
		assert.ErrorIs(t, err, ErrContextTooLarge)
	})

	t.Run("oversized input is refused", func(t *testing.T) {
		t.Parallel()
		sim := NewSimulator(quiet(func(c *Config) { c.MaxInputBytes = 5 }), Echo)

		_, err := sim.Generate(ctx, userRequest("muito longo"))

		assert.ErrorIs(t, err, ErrContextTooLarge)
		assert.Empty(t, sim.Requests())
	})
}
