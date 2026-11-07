package ai

import (
	"bytes"
	"encoding/json"
	"fmt"
	"regexp"
)

// toolNameRE é a interseção das regras de nome de função de Claude e Gemini.
var toolNameRE = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_-]{0,63}$`)

// isJSONObject diz se raw é um objeto JSON; vazio vale como {}.
func isJSONObject(raw json.RawMessage) bool {
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 {
		return true
	}
	var m map[string]json.RawMessage
	return raw[0] == '{' && json.Unmarshal(raw, &m) == nil
}

// objectOrEmpty devolve o objeto JSON de raw, trocando vazio por {}.
func objectOrEmpty(raw json.RawMessage) json.RawMessage {
	if len(bytes.TrimSpace(raw)) == 0 {
		return json.RawMessage(`{}`)
	}
	return raw
}

// validate confere a consistência do que o chamador enviou, antes de
// qualquer chamada de rede. As mensagens de erro citam só índices, IDs e
// nomes de função, nunca o conteúdo da conversa.
func (r Request) validate() error {
	if len(r.Messages) == 0 {
		return fmt.Errorf("no messages")
	}
	if r.MaxOutputTokens < 0 {
		return fmt.Errorf("negative max output tokens")
	}
	if err := validateTools(r.Tools); err != nil {
		return err
	}
	return validateMessages(r.Messages)
}

func validateTools(tools []ToolDefinition) error {
	seen := make(map[string]bool, len(tools))
	for i, t := range tools {
		if !toolNameRE.MatchString(t.Name) {
			return fmt.Errorf("tool %d: invalid name", i)
		}
		if seen[t.Name] {
			return fmt.Errorf("tool %q: duplicated", t.Name)
		}
		seen[t.Name] = true
		if t.Description == "" {
			return fmt.Errorf("tool %q: description is required", t.Name)
		}
		if err := validateSchema(t.Schema); err != nil {
			return fmt.Errorf("tool %q: %w", t.Name, err)
		}
	}
	return nil
}

func validateSchema(raw json.RawMessage) error {
	if len(bytes.TrimSpace(raw)) == 0 {
		return nil
	}
	var m map[string]json.RawMessage
	if err := json.Unmarshal(raw, &m); err != nil {
		return fmt.Errorf("schema is not a JSON object")
	}
	if typ, ok := m["type"]; ok && string(typ) != `"object"` {
		return fmt.Errorf(`schema type must be "object"`)
	}
	return nil
}

func validateMessages(msgs []Message) error {
	ids := map[string]bool{}     // todas as chamadas já vistas
	pending := map[string]bool{} // chamadas do último assistente sem resultado
	for i, m := range msgs {
		if m.Role != RoleTool && len(pending) > 0 {
			return fmt.Errorf("message %d: tool calls without result", i)
		}
		switch m.Role {
		case RoleUser:
			if m.Text == "" || len(m.ToolCalls) > 0 || len(m.ToolResults) > 0 {
				return fmt.Errorf("message %d: user message needs text only", i)
			}
		case RoleAssistant:
			if (m.Text == "" && len(m.ToolCalls) == 0) || len(m.ToolResults) > 0 {
				return fmt.Errorf("message %d: assistant message needs text or tool calls", i)
			}
			for _, c := range m.ToolCalls {
				if c.ID == "" || ids[c.ID] {
					return fmt.Errorf("message %d: empty or duplicated tool call id", i)
				}
				if !toolNameRE.MatchString(c.Name) || !isJSONObject(c.Arguments) {
					return fmt.Errorf("message %d: tool call %q is malformed", i, c.ID)
				}
				ids[c.ID], pending[c.ID] = true, true
			}
		case RoleTool:
			if len(m.ToolResults) == 0 || m.Text != "" || len(m.ToolCalls) > 0 {
				return fmt.Errorf("message %d: tool message needs results only", i)
			}
			for _, res := range m.ToolResults {
				if !pending[res.CallID] {
					return fmt.Errorf("message %d: result for unknown or answered call %q", i, res.CallID)
				}
				if res.Content == "" {
					return fmt.Errorf("message %d: empty result for call %q", i, res.CallID)
				}
				delete(pending, res.CallID)
			}
		default:
			return fmt.Errorf("message %d: unknown role", i)
		}
	}
	if last := msgs[len(msgs)-1]; last.Role == RoleAssistant {
		return fmt.Errorf("conversation must end with a user or tool message")
	}
	if len(pending) > 0 {
		return fmt.Errorf("tool calls without result")
	}
	return nil
}

// inputSize estima o tamanho da conversa enviada, em bytes.
func (r Request) inputSize() int {
	n := len(r.System)
	for _, m := range r.Messages {
		n += len(m.Text) + len(m.ProviderState)
		for _, c := range m.ToolCalls {
			n += len(c.Name) + len(c.Arguments)
		}
		for _, res := range m.ToolResults {
			n += len(res.Content)
		}
	}
	for _, t := range r.Tools {
		n += len(t.Name) + len(t.Description) + len(t.Schema)
	}
	return n
}

// validateResponse recusa saídas que o contrato não aceita: o orquestrador
// nunca recebe chamada de função inventada, sem ID ou com argumentos que
// não são um objeto JSON.
func validateResponse(provider string, req Request, resp *Response) error {
	known := make(map[string]bool, len(req.Tools))
	for _, t := range req.Tools {
		known[t.Name] = true
	}
	used := map[string]bool{}
	for _, m := range req.Messages {
		for _, c := range m.ToolCalls {
			used[c.ID] = true
		}
	}
	for i := range resp.ToolCalls {
		c := &resp.ToolCalls[i]
		switch {
		case c.ID == "" || used[c.ID]:
			return invalidResponse(provider, fmt.Sprintf("tool call %d: empty or reused id", i))
		case !known[c.Name]:
			return invalidResponse(provider, fmt.Sprintf("tool call %d: undefined function", i))
		case !isJSONObject(c.Arguments):
			return invalidResponse(provider, fmt.Sprintf("tool call %d: arguments are not a JSON object", i))
		}
		used[c.ID] = true
		c.Arguments = objectOrEmpty(c.Arguments)
	}
	if resp.StopReason == StopMaxTokens && len(resp.ToolCalls) > 0 {
		return invalidResponse(provider, "tool call cut by token limit")
	}
	if resp.Text == "" && len(resp.ToolCalls) == 0 &&
		resp.StopReason != StopMaxTokens && resp.StopReason != StopRefusal {
		return invalidResponse(provider, "empty response")
	}
	return nil
}
