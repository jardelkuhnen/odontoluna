package ai

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestContract roda os mesmos testes de contrato em todos os provedores
// reais, cada um falando a fiação (JSON) própria por um transporte falso.
func TestContract(t *testing.T) {
	t.Parallel()
	for _, b := range backends {
		t.Run(b.name, func(t *testing.T) {
			t.Parallel()
			contractResponses(t, b)
			contractConversation(t, b)
			contractInvalidOutputs(t, b)
			contractFailures(t, b)
			contractPreflight(t, b)
			contractPrivacy(t, b)
		})
	}
}

func contractResponses(t *testing.T, b backend) {
	t.Run("text", func(t *testing.T) {
		ft := newFake(b.ok(okReply{text: "Olá! Como posso ajudar?", stop: StopEndTurn, usage: &Usage{InputTokens: 12, OutputTokens: 7}}))
		p, _, _ := newProvider(t, b, ft)

		resp, err := p.Generate(context.Background(), userRequest("Oi"))

		require.NoError(t, err)
		assert.Equal(t, "Olá! Como posso ajudar?", resp.Text)
		assert.Empty(t, resp.ToolCalls)
		assert.Equal(t, StopEndTurn, resp.StopReason)
		assert.Equal(t, &Usage{InputTokens: 12, OutputTokens: 7}, resp.Usage)
		assert.Equal(t, 1, resp.Attempts)
	})

	t.Run("usage is nil when provider does not report it", func(t *testing.T) {
		if b.name == ProviderClaude {
			t.Skip("a API da Anthropic sempre informa o consumo")
		}
		ft := newFake(b.ok(okReply{text: "ok", stop: StopEndTurn}))
		p, _, _ := newProvider(t, b, ft)

		resp, err := p.Generate(context.Background(), userRequest("Oi"))

		require.NoError(t, err)
		assert.Nil(t, resp.Usage)
	})

	t.Run("multiple structured calls", func(t *testing.T) {
		calls := []ToolCall{
			{ID: "toolu_a", Name: "find_slots", Arguments: json.RawMessage(`{"date":"2026-11-10"}`)},
			{ID: "toolu_b", Name: "book_slot", Arguments: json.RawMessage(`{"slot":"09:00"}`)},
		}
		ft := newFake(b.ok(okReply{text: "Vou consultar.", calls: calls, stop: StopToolUse}))
		p, _, _ := newProvider(t, b, ft)

		resp, err := p.Generate(context.Background(), userRequest("Quero marcar"))

		require.NoError(t, err)
		assert.Equal(t, StopToolUse, resp.StopReason)
		assert.Equal(t, "Vou consultar.", resp.Text)
		require.Len(t, resp.ToolCalls, 2)
		assert.Equal(t, "find_slots", resp.ToolCalls[0].Name)
		assert.JSONEq(t, `{"date":"2026-11-10"}`, string(resp.ToolCalls[0].Arguments))
		assert.Equal(t, "book_slot", resp.ToolCalls[1].Name)
		assert.JSONEq(t, `{"slot":"09:00"}`, string(resp.ToolCalls[1].Arguments))
		assert.NotEmpty(t, resp.ToolCalls[0].ID)
		assert.NotEqual(t, resp.ToolCalls[0].ID, resp.ToolCalls[1].ID)
	})

	t.Run("call without arguments becomes empty object", func(t *testing.T) {
		ft := newFake(b.ok(okReply{
			calls: []ToolCall{{ID: "toolu_a", Name: "find_slots", Arguments: json.RawMessage(`{}`)}},
			stop:  StopToolUse,
		}))
		p, _, _ := newProvider(t, b, ft)

		resp, err := p.Generate(context.Background(), userRequest("Oi"))

		require.NoError(t, err)
		assert.JSONEq(t, `{}`, string(resp.ToolCalls[0].Arguments))
	})

	t.Run("token limit keeps the partial text", func(t *testing.T) {
		ft := newFake(b.ok(okReply{text: "Resposta cort", stop: StopMaxTokens}))
		p, _, _ := newProvider(t, b, ft)

		resp, err := p.Generate(context.Background(), userRequest("Oi"))

		require.NoError(t, err)
		assert.Equal(t, StopMaxTokens, resp.StopReason)
		assert.Equal(t, "Resposta cort", resp.Text)
	})

	t.Run("refusal is a stop reason, not an error", func(t *testing.T) {
		ft := newFake(b.ok(okReply{stop: StopRefusal}))
		p, _, _ := newProvider(t, b, ft)

		resp, err := p.Generate(context.Background(), userRequest("Oi"))

		require.NoError(t, err)
		assert.Equal(t, StopRefusal, resp.StopReason)
	})

	t.Run("output limit comes from config and request can only lower it", func(t *testing.T) {
		cases := []struct {
			name string
			req  int
			want int
		}{
			{"config default", 0, 300},
			{"request lowers", 50, 50},
			{"request cannot raise", 5000, 300},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				ft := newFake(b.ok(okReply{text: "ok", stop: StopEndTurn}))
				p, _, _ := newProvider(t, b, ft, func(c *Config) { c.MaxOutputTokens = 300 })
				req := userRequest("Oi")
				req.MaxOutputTokens = tc.req

				_, err := p.Generate(context.Background(), req)

				require.NoError(t, err)
				assert.Equal(t, tc.want, b.maxOutput(ft.request(0)))
			})
		}
	})

	t.Run("model and key come from config", func(t *testing.T) {
		ft := newFake(b.ok(okReply{text: "ok", stop: StopEndTurn}))
		p, _, _ := newProvider(t, b, ft)

		_, err := p.Generate(context.Background(), userRequest("Oi"))

		require.NoError(t, err)
		assert.Equal(t, b.model, b.modelOf(ft.request(0)))
		assert.Equal(t, b.keyPrefix+secretKey, ft.request(0).header.Get(b.apiKeyHeader))
	})
}

func contractConversation(t *testing.T, b backend) {
	t.Run("tool results are sent back and the conversation continues", func(t *testing.T) {
		calls := []ToolCall{
			{ID: "toolu_a", Name: "find_slots", Arguments: json.RawMessage(`{"date":"2026-11-10"}`)},
			{ID: "toolu_b", Name: "book_slot", Arguments: json.RawMessage(`{"slot":"09:00"}`)},
		}
		ft := newFake(
			b.ok(okReply{calls: calls, stop: StopToolUse}),
			b.ok(okReply{text: "Agendado para 09:00.", stop: StopEndTurn}),
		)
		p, _, _ := newProvider(t, b, ft)
		req := userRequest("Quero marcar")

		first, err := p.Generate(context.Background(), req)
		require.NoError(t, err)

		req.Messages = append(req.Messages,
			first.AssistantMessage(),
			Message{Role: RoleTool, ToolResults: []ToolResult{
				{CallID: first.ToolCalls[0].ID, Content: `{"slots":["09:00"]}`},
				{CallID: first.ToolCalls[1].ID, Content: "horário indisponível", IsError: true},
			}},
		)
		second, err := p.Generate(context.Background(), req)

		require.NoError(t, err)
		assert.Equal(t, "Agendado para 09:00.", second.Text)
		assert.Equal(t, 2, ft.count())
		body := string(ft.request(1).body)
		assert.Contains(t, body, `slots`)
		assert.Contains(t, body, "horário indisponível")
	})

	t.Run("provider state is replayed untouched", func(t *testing.T) {
		const sig = "YXNzaW5hdHVyYQ==" // base64 válido nos dois provedores
		ft := newFake(b.signed(sig), b.ok(okReply{text: "feito", stop: StopEndTurn}))
		p, _, _ := newProvider(t, b, ft)
		req := userRequest("Oi")

		first, err := p.Generate(context.Background(), req)
		require.NoError(t, err)
		require.NotEmpty(t, first.ProviderState)

		req.Messages = append(req.Messages, first.AssistantMessage(),
			Message{Role: RoleTool, ToolResults: []ToolResult{{CallID: first.ToolCalls[0].ID, Content: "[]"}}})
		_, err = p.Generate(context.Background(), req)

		require.NoError(t, err)
		assert.Contains(t, string(ft.request(1).body), sig)
	})

	t.Run("state from another provider is ignored", func(t *testing.T) {
		ft := newFake(b.ok(okReply{text: "ok", stop: StopEndTurn}))
		p, _, _ := newProvider(t, b, ft)
		req := userRequest("Oi")
		req.Messages = append(req.Messages,
			Message{Role: RoleAssistant, Text: "Olá", ProviderState: encodeState("outro", []string{"assinatura-alheia"})},
			Message{Role: RoleUser, Text: "Tudo bem?"})

		_, err := p.Generate(context.Background(), req)

		require.NoError(t, err)
		assert.NotContains(t, string(ft.request(0).body), "assinatura-alheia")
		assert.Contains(t, string(ft.request(0).body), "Olá")
	})
}

func contractInvalidOutputs(t *testing.T, b backend) {
	call := func(name string) []ToolCall {
		return []ToolCall{{ID: "toolu_a", Name: name, Arguments: json.RawMessage(`{"date":"x"}`)}}
	}
	cases := []struct {
		name  string
		reply reply
	}{
		{"body is not JSON", b.garbage},
		{"undefined function", b.ok(okReply{calls: call("apagar_banco"), stop: StopToolUse})},
		{"arguments are not an object", b.ok(okReply{calls: call("find_slots"), stop: StopToolUse, rawArgs: `[1,2]`})},
		{"call cut by token limit", b.ok(okReply{calls: call("find_slots"), stop: StopMaxTokens})},
		{"empty response", b.ok(okReply{stop: StopEndTurn})},
	}
	for _, tc := range cases {
		t.Run("invalid output: "+tc.name, func(t *testing.T) {
			ft := newFake(tc.reply)
			p, _, _ := newProvider(t, b, ft)

			resp, err := p.Generate(context.Background(), userRequest("Oi"))

			require.Error(t, err)
			assert.Nil(t, resp)
			assert.ErrorIs(t, err, ErrInvalidResponse)
			assert.Equal(t, 1, ft.count(), "saída inválida não é repetida")
		})
	}
}

func contractFailures(t *testing.T, b backend) {
	t.Run("transient failure is retried with exponential backoff", func(t *testing.T) {
		ft := newFake(
			b.fail(500, "x"),
			b.fail(503, "x"),
			b.ok(okReply{text: "ok", stop: StopEndTurn}),
		)
		p, sl, _ := newProvider(t, b, ft, func(c *Config) {
			c.RetryBaseDelay = 100 * time.Millisecond
			c.RetryMaxDelay = time.Second
		})

		resp, err := p.Generate(context.Background(), userRequest("Oi"))

		require.NoError(t, err)
		assert.Equal(t, 3, resp.Attempts)
		assert.Equal(t, []time.Duration{100 * time.Millisecond, 200 * time.Millisecond}, sl.list())
	})

	t.Run("attempts are limited", func(t *testing.T) {
		ft := newFake(b.fail(503, "x"), b.fail(503, "x"), b.fail(503, "x"), b.fail(503, "x"))
		p, sl, _ := newProvider(t, b, ft, func(c *Config) { c.MaxAttempts = 3 })

		resp, err := p.Generate(context.Background(), userRequest("Oi"))

		require.Error(t, err)
		assert.Nil(t, resp)
		assert.ErrorIs(t, err, ErrUnavailable)
		var aerr *Error
		require.ErrorAs(t, err, &aerr)
		assert.Equal(t, 3, aerr.Attempts)
		assert.True(t, aerr.Retryable)
		assert.Equal(t, 503, aerr.Status)
		assert.Equal(t, 3, ft.count())
		assert.Len(t, sl.list(), 2, "não espera depois da última tentativa")
	})

	t.Run("max attempts of one never retries", func(t *testing.T) {
		ft := newFake(b.fail(503, "x"), b.ok(okReply{text: "ok", stop: StopEndTurn}))
		p, _, _ := newProvider(t, b, ft, func(c *Config) { c.MaxAttempts = 1 })

		_, err := p.Generate(context.Background(), userRequest("Oi"))

		assert.ErrorIs(t, err, ErrUnavailable)
		assert.Equal(t, 1, ft.count())
	})

	t.Run("rate limit honors retry-after up to the max delay", func(t *testing.T) {
		if b.name == ProviderGemini {
			t.Skip("o SDK do Gemini não expõe os cabeçalhos do erro")
		}
		limited := b.fail(429, "x")
		limited.headers = map[string]string{"Retry-After": "2"}
		ft := newFake(limited, limited, b.ok(okReply{text: "ok", stop: StopEndTurn}))
		p, sl, _ := newProvider(t, b, ft, func(c *Config) {
			c.RetryBaseDelay = 100 * time.Millisecond
			c.RetryMaxDelay = 1500 * time.Millisecond
		})

		_, err := p.Generate(context.Background(), userRequest("Oi"))

		require.NoError(t, err)
		assert.Equal(t, []time.Duration{1500 * time.Millisecond, 1500 * time.Millisecond}, sl.list())
	})

	t.Run("rate limit without retry-after is retried and classified", func(t *testing.T) {
		ft := newFake(b.fail(429, "x"), b.fail(429, "x"), b.fail(429, "x"))
		p, _, _ := newProvider(t, b, ft)

		_, err := p.Generate(context.Background(), userRequest("Oi"))

		assert.ErrorIs(t, err, ErrRateLimited)
		assert.Equal(t, 3, ft.count())
	})

	statuses := []struct {
		status int
		want   error
	}{
		{400, ErrBadRequest},
		{401, ErrAuth},
		{403, ErrAuth},
		{404, ErrBadRequest},
		{413, ErrContextTooLarge},
		{422, ErrBadRequest},
	}
	for _, tc := range statuses {
		t.Run(fmt.Sprintf("status %d is final", tc.status), func(t *testing.T) {
			ft := newFake(b.fail(tc.status, "x"), b.ok(okReply{text: "ok", stop: StopEndTurn}))
			p, sl, _ := newProvider(t, b, ft)

			_, err := p.Generate(context.Background(), userRequest("Oi"))

			assert.ErrorIs(t, err, tc.want)
			var aerr *Error
			require.ErrorAs(t, err, &aerr)
			assert.False(t, aerr.Retryable)
			assert.Equal(t, tc.status, aerr.Status)
			assert.Equal(t, 1, ft.count())
			assert.Empty(t, sl.list())
		})
	}

	t.Run("overloaded 529 is retried", func(t *testing.T) {
		ft := newFake(b.fail(529, "x"), b.ok(okReply{text: "ok", stop: StopEndTurn}))
		p, _, _ := newProvider(t, b, ft)

		resp, err := p.Generate(context.Background(), userRequest("Oi"))

		require.NoError(t, err)
		assert.Equal(t, 2, resp.Attempts)
	})

	t.Run("network error is retried and becomes unavailable", func(t *testing.T) {
		ft := newFake(reply{err: errors.New("connection reset")}, reply{err: errors.New("connection reset")})
		p, _, _ := newProvider(t, b, ft, func(c *Config) { c.MaxAttempts = 2 })

		_, err := p.Generate(context.Background(), userRequest("Oi"))

		assert.ErrorIs(t, err, ErrUnavailable)
		assert.Equal(t, 2, ft.count())
	})

	t.Run("attempt timeout is retried and becomes timeout", func(t *testing.T) {
		ft := newFake(reply{hang: true}, reply{hang: true})
		p, _, _ := newProvider(t, b, ft, func(c *Config) {
			c.Timeout = 20 * time.Millisecond
			c.MaxAttempts = 2
		})

		_, err := p.Generate(context.Background(), userRequest("Oi"))

		assert.ErrorIs(t, err, ErrTimeout)
		assert.NotErrorIs(t, err, context.DeadlineExceeded)
		assert.Equal(t, 2, ft.count())
	})

	t.Run("slow attempt followed by success", func(t *testing.T) {
		ft := newFake(reply{hang: true}, b.ok(okReply{text: "ok", stop: StopEndTurn}))
		p, _, _ := newProvider(t, b, ft, func(c *Config) { c.Timeout = 20 * time.Millisecond })

		resp, err := p.Generate(context.Background(), userRequest("Oi"))

		require.NoError(t, err)
		assert.Equal(t, 2, resp.Attempts)
	})

	t.Run("caller cancellation stops at once without retry", func(t *testing.T) {
		ft := newFake(reply{hang: true}, b.ok(okReply{text: "ok", stop: StopEndTurn}))
		p, sl, _ := newProvider(t, b, ft)
		ctx, cancel := context.WithCancel(context.Background())
		go func() {
			for ft.count() == 0 {
				time.Sleep(time.Millisecond)
			}
			cancel()
		}()

		_, err := p.Generate(ctx, userRequest("Oi"))

		assert.ErrorIs(t, err, context.Canceled)
		assert.Equal(t, 1, ft.count())
		assert.Empty(t, sl.list())
	})

	t.Run("canceled before start sends nothing", func(t *testing.T) {
		ft := newFake(b.ok(okReply{text: "ok", stop: StopEndTurn}))
		p, _, _ := newProvider(t, b, ft)
		ctx, cancel := context.WithCancel(context.Background())
		cancel()

		_, err := p.Generate(ctx, userRequest("Oi"))

		assert.ErrorIs(t, err, context.Canceled)
		assert.Zero(t, ft.count())
	})

	t.Run("cancellation during backoff stops retrying", func(t *testing.T) {
		ft := newFake(b.fail(503, "x"), b.ok(okReply{text: "ok", stop: StopEndTurn}))
		ctx, cancel := context.WithCancel(context.Background())
		p, _, _ := newProvider(t, b, ft, func(c *Config) {
			c.sleep = func(ctx context.Context, _ time.Duration) error {
				cancel()
				return ctx.Err()
			}
		})

		_, err := p.Generate(ctx, userRequest("Oi"))

		assert.ErrorIs(t, err, context.Canceled)
		assert.Equal(t, 1, ft.count())
	})

	t.Run("caller deadline is not retried", func(t *testing.T) {
		ft := newFake(reply{hang: true}, b.ok(okReply{text: "ok", stop: StopEndTurn}))
		p, _, _ := newProvider(t, b, ft)
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
		defer cancel()

		_, err := p.Generate(ctx, userRequest("Oi"))

		assert.ErrorIs(t, err, context.DeadlineExceeded)
		assert.Equal(t, 1, ft.count())
	})
}

func contractPreflight(t *testing.T, b backend) {
	invalid := map[string]func(r *Request){
		"no messages":         func(r *Request) { r.Messages = nil },
		"ends with assistant": func(r *Request) { r.Messages = append(r.Messages, Message{Role: RoleAssistant, Text: "oi"}) },
		"result without call": func(r *Request) {
			r.Messages = append(r.Messages, Message{Role: RoleTool, ToolResults: []ToolResult{{CallID: "nada", Content: "x"}}})
		},
		"call without result": func(r *Request) {
			r.Messages = append(r.Messages,
				Message{Role: RoleAssistant, ToolCalls: []ToolCall{{ID: "c1", Name: "find_slots"}}},
				Message{Role: RoleUser, Text: "e então?"})
		},
		"duplicated tool": func(r *Request) { r.Tools = append(r.Tools, findSlotsTool) },
		"bad tool name": func(r *Request) {
			r.Tools = append(r.Tools, ToolDefinition{Name: "1 ruim!", Description: "x"})
		},
		"schema not object": func(r *Request) {
			r.Tools = append(r.Tools, ToolDefinition{Name: "ok_name", Description: "x", Schema: json.RawMessage(`[1]`)})
		},
	}
	for name, mutate := range invalid {
		t.Run("invalid request: "+name, func(t *testing.T) {
			ft := newFake(b.ok(okReply{text: "ok", stop: StopEndTurn}))
			p, _, _ := newProvider(t, b, ft)
			req := userRequest("Oi")
			mutate(&req)

			_, err := p.Generate(context.Background(), req)

			assert.ErrorIs(t, err, ErrInvalidRequest)
			assert.Zero(t, ft.count(), "nada é enviado ao provedor")
		})
	}

	t.Run("input over the limit is not sent", func(t *testing.T) {
		ft := newFake(b.ok(okReply{text: "ok", stop: StopEndTurn}))
		p, _, _ := newProvider(t, b, ft, func(c *Config) { c.MaxInputBytes = 1000 })
		req := userRequest(strings.Repeat("a", 1001))

		_, err := p.Generate(context.Background(), req)

		assert.ErrorIs(t, err, ErrContextTooLarge)
		assert.Zero(t, ft.count())
	})
}

// contractPrivacy garante que logs e erros nunca levam conversa, prompt,
// argumentos, resultados de funções, mensagem do provedor nem a chave.
func contractPrivacy(t *testing.T, b backend) {
	t.Run("logs and errors carry no conversation, prompt or key", func(t *testing.T) {
		ft := newFake(
			b.fail(503, secretText),
			b.ok(okReply{
				text:  secretText,
				calls: []ToolCall{{ID: "toolu_a", Name: "find_slots", Arguments: json.RawMessage(`{"date":"` + secretText + `"}`)}},
				stop:  StopToolUse, usage: &Usage{InputTokens: 3, OutputTokens: 4},
			}),
			b.fail(400, secretText),
		)
		p, _, buf := newProvider(t, b, ft)
		req := userRequest(secretText)
		req.System = secretText

		first, err := p.Generate(context.Background(), req)
		require.NoError(t, err)
		req.Messages = append(req.Messages, first.AssistantMessage(),
			Message{Role: RoleTool, ToolResults: []ToolResult{{CallID: first.ToolCalls[0].ID, Content: secretText}}})
		_, err = p.Generate(context.Background(), req)
		require.Error(t, err)

		logs := buf.String()
		assert.NotContains(t, logs, "Paciente")
		assert.NotContains(t, logs, "CPF")
		assert.NotContains(t, logs, secretKey)
		assert.NotContains(t, err.Error(), "Paciente")
		assert.NotContains(t, err.Error(), secretKey)
		assert.Contains(t, logs, `"provider":"`+b.name+`"`)
		assert.Contains(t, logs, `"model":"`+b.model+`"`)
		assert.Contains(t, logs, `"input_tokens":3`)
		assert.Contains(t, logs, `"attempt":2`)
	})

	t.Run("config does not leak the key when logged", func(t *testing.T) {
		logger, buf := logBuffer()
		cfg := Config{Provider: b.name, Model: b.model, APIKey: secretKey}

		logger.Info("config", "cfg", cfg)
		_ = fmt.Sprintf("%v %+v", cfg, cfg)

		assert.NotContains(t, buf.String(), secretKey)
		assert.NotContains(t, fmt.Sprintf("%v %+v", cfg, cfg), secretKey)
		assert.Contains(t, buf.String(), `"api_key_set":true`)
	})
}
