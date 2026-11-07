package ai

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/anthropics/anthropic-sdk-go/v2"
	"github.com/anthropics/anthropic-sdk-go/v2/option"
)

// newClaude monta o adaptador da Anthropic sobre o SDK oficial. As tentativas
// do SDK ficam desligadas: a política de tentativas é a de guarded, igual
// para todos os provedores.
func newClaude(cfg Config) *guarded {
	opts := []option.RequestOption{
		option.WithAPIKey(cfg.APIKey),
		option.WithMaxRetries(0),
	}
	if cfg.HTTPClient != nil {
		opts = append(opts, option.WithHTTPClient(cfg.HTTPClient))
	}
	client := anthropic.NewClient(opts...)

	return &guarded{
		name: ProviderClaude,
		cfg:  cfg,
		attempt: func(ctx context.Context, req Request, maxOutput int) (*Response, error) {
			params, err := claudeParams(cfg.Model, req, maxOutput)
			if err != nil {
				return nil, invalidResponse(ProviderClaude, "tool schema")
			}
			msg, err := client.Messages.New(ctx, params)
			if err != nil {
				return nil, claudeError(err)
			}
			return claudeResponse(msg), nil
		},
	}
}

// claudeThinking guarda um bloco de raciocínio para devolvê-lo intacto: o
// Claude exige os blocos (com assinatura) de volta ao usar funções.
type claudeThinking struct {
	Thinking  string `json:"thinking,omitempty"`
	Signature string `json:"signature,omitempty"`
	Redacted  string `json:"redacted,omitempty"`
}

func claudeParams(model string, req Request, maxOutput int) (anthropic.MessageNewParams, error) {
	params := anthropic.MessageNewParams{
		Model:     anthropic.Model(model),
		MaxTokens: int64(maxOutput),
	}
	if req.System != "" {
		params.System = []anthropic.TextBlockParam{{Text: req.System}}
	}
	for _, t := range req.Tools {
		tool, err := claudeTool(t)
		if err != nil {
			return params, err
		}
		params.Tools = append(params.Tools, anthropic.ToolUnionParam{OfTool: &tool})
	}
	params.Messages = claudeMessages(req.Messages)
	return params, nil
}

func claudeTool(t ToolDefinition) (anthropic.ToolParam, error) {
	schema := map[string]any{}
	if len(strings.TrimSpace(string(t.Schema))) > 0 {
		if err := json.Unmarshal(t.Schema, &schema); err != nil {
			return anthropic.ToolParam{}, err
		}
	}
	input := anthropic.ToolInputSchemaParam{Properties: schema["properties"]}
	if input.Properties == nil {
		input.Properties = map[string]any{}
	}
	if req, ok := schema["required"].([]any); ok {
		for _, r := range req {
			if s, ok := r.(string); ok {
				input.Required = append(input.Required, s)
			}
		}
	}
	// Demais palavras do esquema (additionalProperties, $defs...) seguem como estão.
	for k, v := range schema {
		if k == "type" || k == "properties" || k == "required" {
			continue
		}
		if input.ExtraFields == nil {
			input.ExtraFields = map[string]any{}
		}
		input.ExtraFields[k] = v
	}
	return anthropic.ToolParam{
		Name:        t.Name,
		Description: anthropic.String(t.Description),
		InputSchema: input,
	}, nil
}

func claudeMessages(msgs []Message) []anthropic.MessageParam {
	var out []anthropic.MessageParam
	var results []anthropic.ContentBlockParamUnion // resultados consecutivos viram um só turno
	flush := func() {
		if len(results) > 0 {
			out = append(out, anthropic.NewUserMessage(results...))
			results = nil
		}
	}
	for _, m := range msgs {
		if m.Role == RoleTool {
			for _, r := range m.ToolResults {
				results = append(results, anthropic.NewToolResultBlock(r.CallID, r.Content, r.IsError))
			}
			continue
		}
		flush()
		if m.Role == RoleUser {
			out = append(out, anthropic.NewUserMessage(anthropic.NewTextBlock(m.Text)))
			continue
		}
		var blocks []anthropic.ContentBlockParamUnion
		var thinking []claudeThinking
		if decodeState(ProviderClaude, m.ProviderState, &thinking) {
			for _, t := range thinking {
				if t.Redacted != "" {
					blocks = append(blocks, anthropic.NewRedactedThinkingBlock(t.Redacted))
				} else {
					blocks = append(blocks, anthropic.NewThinkingBlock(t.Signature, t.Thinking))
				}
			}
		}
		if m.Text != "" {
			blocks = append(blocks, anthropic.NewTextBlock(m.Text))
		}
		for _, c := range m.ToolCalls {
			blocks = append(blocks, anthropic.NewToolUseBlock(c.ID, objectOrEmpty(c.Arguments), c.Name))
		}
		out = append(out, anthropic.NewAssistantMessage(blocks...))
	}
	flush()
	return out
}

func claudeResponse(msg *anthropic.Message) *Response {
	resp := &Response{
		StopReason: claudeStop(msg.StopReason),
		Usage: &Usage{
			InputTokens:  int(msg.Usage.InputTokens),
			OutputTokens: int(msg.Usage.OutputTokens),
		},
	}
	var text strings.Builder
	var thinking []claudeThinking
	for _, block := range msg.Content {
		switch b := block.AsAny().(type) {
		case anthropic.TextBlock:
			text.WriteString(b.Text)
		case anthropic.ToolUseBlock:
			resp.ToolCalls = append(resp.ToolCalls, ToolCall{ID: b.ID, Name: b.Name, Arguments: b.Input})
		case anthropic.ThinkingBlock:
			thinking = append(thinking, claudeThinking{Thinking: b.Thinking, Signature: b.Signature})
		case anthropic.RedactedThinkingBlock:
			thinking = append(thinking, claudeThinking{Redacted: b.Data})
		}
	}
	resp.Text = text.String()
	if len(thinking) > 0 {
		resp.ProviderState = encodeState(ProviderClaude, thinking)
	}
	return resp
}

func claudeStop(r anthropic.StopReason) StopReason {
	switch r {
	case anthropic.StopReasonEndTurn, anthropic.StopReasonStopSequence:
		return StopEndTurn
	case anthropic.StopReasonToolUse:
		return StopToolUse
	case anthropic.StopReasonMaxTokens, anthropic.StopReasonModelContextWindowExceeded:
		return StopMaxTokens
	case anthropic.StopReasonRefusal:
		return StopRefusal
	default:
		return StopOther
	}
}

// claudeError classifica erros HTTP do SDK; os demais seguem crus.
func claudeError(err error) error {
	var apiErr *anthropic.Error
	if !errors.As(err, &apiErr) {
		return err
	}
	var retryAfter time.Duration
	if apiErr.Response != nil {
		retryAfter = retryAfterSeconds(apiErr.Response.Header.Get("Retry-After"))
	}
	return classifyStatus(ProviderClaude, apiErr.StatusCode, retryAfter)
}
