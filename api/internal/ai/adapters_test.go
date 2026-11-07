package ai

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Testes da fiação própria de cada adaptador: o que vai no corpo da
// requisição. O comportamento comum está em contract_test.go.

func decodeBody(t *testing.T, rec recorded) map[string]any {
	t.Helper()
	var m map[string]any
	require.NoError(t, json.Unmarshal(rec.body, &m))
	return m
}

func twoCalls() []ToolCall {
	return []ToolCall{
		{ID: "toolu_a", Name: "find_slots", Arguments: json.RawMessage(`{"date":"2026-11-10"}`)},
		{ID: "toolu_b", Name: "book_slot", Arguments: json.RawMessage(`{"slot":"09:00"}`)},
	}
}

func TestClaudeWire(t *testing.T) {
	t.Parallel()
	b := claudeBackend

	t.Run("request carries system, tools and no forced tool choice", func(t *testing.T) {
		t.Parallel()
		ft := newFake(b.ok(okReply{text: "ok", stop: StopEndTurn}))
		p, _, _ := newProvider(t, b, ft)

		_, err := p.Generate(context.Background(), userRequest("Oi"))
		require.NoError(t, err)

		body := decodeBody(t, ft.request(0))
		assert.Equal(t, "Você atende pacientes de uma clínica.", body["system"].([]any)[0].(map[string]any)["text"])
		assert.NotContains(t, body, "tool_choice")
		assert.NotContains(t, body, "thinking", "o modelo decide o raciocínio; o adaptador não força")
		tools := body["tools"].([]any)
		require.Len(t, tools, 2)
		first := tools[0].(map[string]any)
		assert.Equal(t, "find_slots", first["name"])
		assert.Equal(t, "Lista horários livres em uma data", first["description"])
		assert.Equal(t, map[string]any{
			"type":       "object",
			"properties": map[string]any{"date": map[string]any{"type": "string"}},
			"required":   []any{"date"},
		}, first["input_schema"])
		second := tools[1].(map[string]any)["input_schema"].(map[string]any)
		assert.Equal(t, false, second["additionalProperties"], "palavras extras do esquema seguem intactas")
	})

	t.Run("tool without schema gets an empty object schema and no system is omitted", func(t *testing.T) {
		t.Parallel()
		ft := newFake(b.ok(okReply{text: "ok", stop: StopEndTurn}))
		p, _, _ := newProvider(t, b, ft)
		req := Request{
			Messages: []Message{{Role: RoleUser, Text: "Oi"}},
			Tools:    []ToolDefinition{{Name: "ping", Description: "Teste"}},
		}

		_, err := p.Generate(context.Background(), req)
		require.NoError(t, err)

		body := decodeBody(t, ft.request(0))
		assert.NotContains(t, body, "system")
		assert.Equal(t, map[string]any{"type": "object", "properties": map[string]any{}},
			body["tools"].([]any)[0].(map[string]any)["input_schema"])
	})

	t.Run("conversation maps to user, assistant tool_use and one grouped tool_result turn", func(t *testing.T) {
		t.Parallel()
		ft := newFake(b.ok(okReply{text: "ok", stop: StopEndTurn}))
		p, _, _ := newProvider(t, b, ft)
		req := userRequest("Quero marcar")
		req.Messages = append(req.Messages,
			Message{Role: RoleAssistant, Text: "Vou ver.", ToolCalls: twoCalls()},
			Message{Role: RoleTool, ToolResults: []ToolResult{{CallID: "toolu_a", Content: "[]"}}},
			Message{Role: RoleTool, ToolResults: []ToolResult{{CallID: "toolu_b", Content: "falhou", IsError: true}}},
		)

		_, err := p.Generate(context.Background(), req)
		require.NoError(t, err)

		msgs := decodeBody(t, ft.request(0))["messages"].([]any)
		require.Len(t, msgs, 3, "resultados consecutivos viram um único turno de usuário")
		assistant := msgs[1].(map[string]any)
		assert.Equal(t, "assistant", assistant["role"])
		blocks := assistant["content"].([]any)
		require.Len(t, blocks, 3)
		assert.Equal(t, "text", blocks[0].(map[string]any)["type"])
		use := blocks[2].(map[string]any)
		assert.Equal(t, "tool_use", use["type"])
		assert.Equal(t, "toolu_b", use["id"])
		assert.Equal(t, map[string]any{"slot": "09:00"}, use["input"])
		results := msgs[2].(map[string]any)
		assert.Equal(t, "user", results["role"])
		rs := results["content"].([]any)
		require.Len(t, rs, 2)
		assert.Equal(t, "tool_result", rs[0].(map[string]any)["type"])
		assert.Equal(t, "toolu_a", rs[0].(map[string]any)["tool_use_id"])
		assert.NotEqual(t, true, rs[0].(map[string]any)["is_error"])
		assert.Equal(t, "toolu_b", rs[1].(map[string]any)["tool_use_id"])
		assert.Equal(t, true, rs[1].(map[string]any)["is_error"])
	})

	t.Run("tool call without arguments is sent as an empty object", func(t *testing.T) {
		t.Parallel()
		ft := newFake(b.ok(okReply{text: "ok", stop: StopEndTurn}))
		p, _, _ := newProvider(t, b, ft)
		req := userRequest("Oi")
		req.Messages = append(req.Messages,
			Message{Role: RoleAssistant, ToolCalls: []ToolCall{{ID: "c1", Name: "find_slots"}}},
			Message{Role: RoleTool, ToolResults: []ToolResult{{CallID: "c1", Content: "[]"}}})

		_, err := p.Generate(context.Background(), req)
		require.NoError(t, err)

		msgs := decodeBody(t, ft.request(0))["messages"].([]any)
		use := msgs[1].(map[string]any)["content"].([]any)[0].(map[string]any)
		assert.Equal(t, map[string]any{}, use["input"])
	})

	t.Run("thinking blocks come first and redacted ones are kept", func(t *testing.T) {
		t.Parallel()
		ft := newFake(b.ok(okReply{text: "ok", stop: StopEndTurn}))
		p, _, _ := newProvider(t, b, ft)
		req := userRequest("Oi")
		state := []claudeThinking{{Thinking: "pensei", Signature: "sig1"}, {Redacted: "cifrado"}}
		req.Messages = append(req.Messages,
			Message{Role: RoleAssistant, Text: "Olá", ProviderState: encodeState(ProviderClaude, state)},
			Message{Role: RoleUser, Text: "E aí?"})

		_, err := p.Generate(context.Background(), req)
		require.NoError(t, err)

		blocks := decodeBody(t, ft.request(0))["messages"].([]any)[1].(map[string]any)["content"].([]any)
		require.Len(t, blocks, 3)
		assert.Equal(t, map[string]any{"type": "thinking", "thinking": "pensei", "signature": "sig1"}, blocks[0])
		assert.Equal(t, map[string]any{"type": "redacted_thinking", "data": "cifrado"}, blocks[1])
		assert.Equal(t, "text", blocks[2].(map[string]any)["type"])
	})

	t.Run("response keeps thinking blocks as state, text blocks concatenated", func(t *testing.T) {
		t.Parallel()
		body := `{"id":"m","type":"message","role":"assistant","model":"x","stop_reason":"end_turn","stop_sequence":null,
			"usage":{"input_tokens":1,"output_tokens":2},
			"content":[{"type":"thinking","thinking":"hmm","signature":"s"},{"type":"redacted_thinking","data":"d"},
			{"type":"text","text":"Olá, "},{"type":"text","text":"mundo"}]}`
		ft := newFake(reply{status: 200, body: body})
		p, _, _ := newProvider(t, b, ft)

		resp, err := p.Generate(context.Background(), userRequest("Oi"))
		require.NoError(t, err)

		assert.Equal(t, "Olá, mundo", resp.Text)
		var got []claudeThinking
		require.True(t, decodeState(ProviderClaude, resp.ProviderState, &got))
		assert.Equal(t, []claudeThinking{{Thinking: "hmm", Signature: "s"}, {Redacted: "d"}}, got)
	})

	t.Run("no thinking means no state", func(t *testing.T) {
		t.Parallel()
		ft := newFake(b.ok(okReply{text: "ok", stop: StopEndTurn}))
		p, _, _ := newProvider(t, b, ft)

		resp, err := p.Generate(context.Background(), userRequest("Oi"))
		require.NoError(t, err)

		assert.Nil(t, resp.ProviderState)
	})
}

func TestGeminiWire(t *testing.T) {
	t.Parallel()
	b := geminiBackend

	t.Run("request carries system, function declarations and output limit", func(t *testing.T) {
		t.Parallel()
		ft := newFake(b.ok(okReply{text: "ok", stop: StopEndTurn}))
		p, _, _ := newProvider(t, b, ft)

		_, err := p.Generate(context.Background(), userRequest("Oi"))
		require.NoError(t, err)

		body := decodeBody(t, ft.request(0))
		sys := body["systemInstruction"].(map[string]any)["parts"].([]any)[0].(map[string]any)
		assert.Equal(t, "Você atende pacientes de uma clínica.", sys["text"])
		decls := body["tools"].([]any)[0].(map[string]any)["functionDeclarations"].([]any)
		require.Len(t, decls, 2)
		d := decls[0].(map[string]any)
		assert.Equal(t, "find_slots", d["name"])
		assert.Equal(t, "Lista horários livres em uma data", d["description"])
		assert.Equal(t, map[string]any{
			"type":       "object",
			"properties": map[string]any{"date": map[string]any{"type": "string"}},
			"required":   []any{"date"},
		}, d["parametersJsonSchema"])
		assert.NotContains(t, body, "toolConfig")
	})

	t.Run("no tools and no system omit both", func(t *testing.T) {
		t.Parallel()
		ft := newFake(b.ok(okReply{text: "ok", stop: StopEndTurn}))
		p, _, _ := newProvider(t, b, ft)

		_, err := p.Generate(context.Background(), Request{Messages: []Message{{Role: RoleUser, Text: "Oi"}}})
		require.NoError(t, err)

		body := decodeBody(t, ft.request(0))
		assert.NotContains(t, body, "tools")
		assert.NotContains(t, body, "systemInstruction")
	})

	t.Run("tool without schema gets an empty object schema", func(t *testing.T) {
		t.Parallel()
		ft := newFake(b.ok(okReply{text: "ok", stop: StopEndTurn}))
		p, _, _ := newProvider(t, b, ft)
		req := Request{
			Messages: []Message{{Role: RoleUser, Text: "Oi"}},
			Tools:    []ToolDefinition{{Name: "ping", Description: "Teste"}},
		}

		_, err := p.Generate(context.Background(), req)
		require.NoError(t, err)

		decl := decodeBody(t, ft.request(0))["tools"].([]any)[0].(map[string]any)["functionDeclarations"].([]any)[0].(map[string]any)
		assert.Equal(t, map[string]any{"type": "object", "properties": map[string]any{}}, decl["parametersJsonSchema"])
	})

	t.Run("results are matched to calls by name and ordered like the calls", func(t *testing.T) {
		t.Parallel()
		ft := newFake(b.ok(okReply{text: "ok", stop: StopEndTurn}))
		p, _, _ := newProvider(t, b, ft)
		req := userRequest("Quero marcar")
		req.Messages = append(req.Messages,
			Message{Role: RoleAssistant, Text: "Vou ver.", ToolCalls: twoCalls()},
			// Resultados fora de ordem e em mensagens separadas.
			Message{Role: RoleTool, ToolResults: []ToolResult{{CallID: "toolu_b", Content: "falhou", IsError: true}}},
			Message{Role: RoleTool, ToolResults: []ToolResult{{CallID: "toolu_a", Content: "[]"}}},
		)

		_, err := p.Generate(context.Background(), req)
		require.NoError(t, err)

		contents := decodeBody(t, ft.request(0))["contents"].([]any)
		require.Len(t, contents, 3)
		model := contents[1].(map[string]any)
		assert.Equal(t, "model", model["role"])
		parts := model["parts"].([]any)
		require.Len(t, parts, 3)
		assert.Equal(t, "Vou ver.", parts[0].(map[string]any)["text"])
		assert.Equal(t, map[string]any{"slot": "09:00"},
			parts[2].(map[string]any)["functionCall"].(map[string]any)["args"])
		results := contents[2].(map[string]any)
		assert.Equal(t, "user", results["role"])
		rs := results["parts"].([]any)
		require.Len(t, rs, 2)
		r0 := rs[0].(map[string]any)["functionResponse"].(map[string]any)
		r1 := rs[1].(map[string]any)["functionResponse"].(map[string]any)
		assert.Equal(t, "find_slots", r0["name"])
		assert.Equal(t, map[string]any{"output": "[]"}, r0["response"])
		assert.Equal(t, "book_slot", r1["name"])
		assert.Equal(t, map[string]any{"error": "falhou"}, r1["response"])
	})

	t.Run("synthesized call ids are unique across turns", func(t *testing.T) {
		t.Parallel()
		ft := newFake(
			b.ok(okReply{calls: twoCalls(), stop: StopToolUse}),
			b.ok(okReply{calls: twoCalls()[:1], stop: StopToolUse}),
		)
		p, _, _ := newProvider(t, b, ft)
		req := userRequest("Oi")

		first, err := p.Generate(context.Background(), req)
		require.NoError(t, err)
		req.Messages = append(req.Messages, first.AssistantMessage(), Message{Role: RoleTool, ToolResults: []ToolResult{
			{CallID: first.ToolCalls[0].ID, Content: "a"}, {CallID: first.ToolCalls[1].ID, Content: "b"},
		}})
		second, err := p.Generate(context.Background(), req)
		require.NoError(t, err)

		assert.Equal(t, []string{"call_1", "call_2"}, []string{first.ToolCalls[0].ID, first.ToolCalls[1].ID})
		assert.Equal(t, "call_3", second.ToolCalls[0].ID)
	})

	t.Run("signed parts are replayed verbatim, thought text is not exposed", func(t *testing.T) {
		t.Parallel()
		body := `{"candidates":[{"finishReason":"STOP","content":{"role":"model","parts":[
			{"text":"pensando","thought":true},
			{"text":"Resposta."},
			{"functionCall":{"name":"find_slots","args":{"date":"2026-11-10"}},"thoughtSignature":"YXNzaW5hdHVyYQ=="}]}}]}`
		ft := newFake(reply{status: 200, body: body}, b.ok(okReply{text: "ok", stop: StopEndTurn}))
		p, _, _ := newProvider(t, b, ft)
		req := userRequest("Oi")

		first, err := p.Generate(context.Background(), req)
		require.NoError(t, err)
		assert.Equal(t, "Resposta.", first.Text, "o raciocínio não vira texto para o paciente")
		assert.Equal(t, StopToolUse, first.StopReason)

		req.Messages = append(req.Messages, first.AssistantMessage(),
			Message{Role: RoleTool, ToolResults: []ToolResult{{CallID: first.ToolCalls[0].ID, Content: "[]"}}})
		_, err = p.Generate(context.Background(), req)
		require.NoError(t, err)

		parts := decodeBody(t, ft.request(1))["contents"].([]any)[1].(map[string]any)["parts"].([]any)
		require.Len(t, parts, 3)
		assert.Equal(t, true, parts[0].(map[string]any)["thought"])
		assert.Equal(t, "YXNzaW5hdHVyYQ==", parts[2].(map[string]any)["thoughtSignature"])
	})

	t.Run("empty stored parts fall back to the neutral fields", func(t *testing.T) {
		t.Parallel()
		ft := newFake(b.ok(okReply{text: "ok", stop: StopEndTurn}))
		p, _, _ := newProvider(t, b, ft)
		req := userRequest("Oi")
		req.Messages = append(req.Messages,
			Message{Role: RoleAssistant, Text: "Olá de novo", ProviderState: encodeState(ProviderGemini, []any{})},
			Message{Role: RoleUser, Text: "E aí?"})

		_, err := p.Generate(context.Background(), req)
		require.NoError(t, err)

		parts := decodeBody(t, ft.request(0))["contents"].([]any)[1].(map[string]any)["parts"].([]any)
		require.Len(t, parts, 1)
		assert.Equal(t, "Olá de novo", parts[0].(map[string]any)["text"])
	})

	t.Run("without signatures there is no state", func(t *testing.T) {
		t.Parallel()
		ft := newFake(b.ok(okReply{calls: twoCalls(), stop: StopToolUse}))
		p, _, _ := newProvider(t, b, ft)

		resp, err := p.Generate(context.Background(), userRequest("Oi"))
		require.NoError(t, err)

		assert.Nil(t, resp.ProviderState)
	})

	t.Run("function call id from the provider is kept", func(t *testing.T) {
		t.Parallel()
		body := `{"candidates":[{"finishReason":"STOP","content":{"role":"model","parts":[
			{"functionCall":{"id":"fc-9","name":"find_slots","args":{"date":"x"}}}]}}]}`
		ft := newFake(reply{status: 200, body: body})
		p, _, _ := newProvider(t, b, ft)

		resp, err := p.Generate(context.Background(), userRequest("Oi"))
		require.NoError(t, err)

		assert.Equal(t, "fc-9", resp.ToolCalls[0].ID)
	})

	t.Run("usage counts thought tokens as output", func(t *testing.T) {
		t.Parallel()
		body := `{"candidates":[{"finishReason":"STOP","content":{"role":"model","parts":[{"text":"ok"}]}}],
			"usageMetadata":{"promptTokenCount":10,"candidatesTokenCount":5,"thoughtsTokenCount":30}}`
		ft := newFake(reply{status: 200, body: body})
		p, _, _ := newProvider(t, b, ft)

		resp, err := p.Generate(context.Background(), userRequest("Oi"))
		require.NoError(t, err)

		assert.Equal(t, &Usage{InputTokens: 10, OutputTokens: 35}, resp.Usage)
	})

	t.Run("prompt blocked before generation is a refusal", func(t *testing.T) {
		t.Parallel()
		ft := newFake(reply{status: 200, body: `{"promptFeedback":{"blockReason":"SAFETY"}}`})
		p, _, _ := newProvider(t, b, ft)

		resp, err := p.Generate(context.Background(), userRequest("Oi"))
		require.NoError(t, err)

		assert.Equal(t, StopRefusal, resp.StopReason)
	})

	t.Run("no candidates and no block reason is invalid", func(t *testing.T) {
		t.Parallel()
		ft := newFake(reply{status: 200, body: `{}`})
		p, _, _ := newProvider(t, b, ft)

		_, err := p.Generate(context.Background(), userRequest("Oi"))

		assert.ErrorIs(t, err, ErrInvalidResponse)
	})

	t.Run("malformed function call is retried once more", func(t *testing.T) {
		t.Parallel()
		bad := reply{status: 200, body: `{"candidates":[{"finishReason":"MALFORMED_FUNCTION_CALL"}]}`}
		ft := newFake(bad, b.ok(okReply{text: "ok", stop: StopEndTurn}))
		p, _, _ := newProvider(t, b, ft)

		resp, err := p.Generate(context.Background(), userRequest("Oi"))
		require.NoError(t, err)

		assert.Equal(t, 2, resp.Attempts)
	})

	t.Run("malformed function call every time ends as invalid response", func(t *testing.T) {
		t.Parallel()
		bad := reply{status: 200, body: `{"candidates":[{"finishReason":"MALFORMED_FUNCTION_CALL"}]}`}
		ft := newFake(bad, bad, bad)
		p, _, _ := newProvider(t, b, ft)

		_, err := p.Generate(context.Background(), userRequest("Oi"))

		assert.ErrorIs(t, err, ErrInvalidResponse)
		assert.Equal(t, 3, ft.count())
	})
}
