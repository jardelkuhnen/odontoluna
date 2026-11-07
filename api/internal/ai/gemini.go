package ai

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"

	"google.golang.org/genai"
)

// newGemini monta o adaptador do Gemini sobre o SDK oficial (API Gemini,
// não Vertex). O SDK não repete chamadas quando RetryOptions é nil: a
// política de tentativas é a de guarded.
func newGemini(cfg Config) (*guarded, error) {
	client, err := genai.NewClient(context.Background(), &genai.ClientConfig{
		APIKey:     cfg.APIKey,
		Backend:    genai.BackendGeminiAPI,
		HTTPClient: cfg.HTTPClient,
	})
	if err != nil {
		return nil, fmt.Errorf("ai: gemini client: %w", err)
	}

	return &guarded{
		name: ProviderGemini,
		cfg:  cfg,
		attempt: func(ctx context.Context, req Request, maxOutput int) (*Response, error) {
			contents, gcfg, err := geminiRequest(req, maxOutput)
			if err != nil {
				return nil, invalidResponse(ProviderGemini, "tool schema")
			}
			resp, err := client.Models.GenerateContent(ctx, cfg.Model, contents, gcfg)
			if err != nil {
				return nil, geminiError(err)
			}
			return geminiResponse(req, resp)
		},
	}, nil
}

func geminiRequest(req Request, maxOutput int) ([]*genai.Content, *genai.GenerateContentConfig, error) {
	cfg := &genai.GenerateContentConfig{
		MaxOutputTokens: int32(maxOutput),
		CandidateCount:  1,
	}
	if req.System != "" {
		cfg.SystemInstruction = genai.NewContentFromText(req.System, genai.RoleUser)
	}
	if len(req.Tools) > 0 {
		decls := make([]*genai.FunctionDeclaration, 0, len(req.Tools))
		for _, t := range req.Tools {
			schema := map[string]any{"type": "object", "properties": map[string]any{}}
			if len(t.Schema) > 0 {
				schema = nil
				if err := json.Unmarshal(t.Schema, &schema); err != nil {
					return nil, nil, err
				}
			}
			decls = append(decls, &genai.FunctionDeclaration{
				Name:                 t.Name,
				Description:          t.Description,
				ParametersJsonSchema: schema,
			})
		}
		cfg.Tools = []*genai.Tool{{FunctionDeclarations: decls}}
	}
	return geminiContents(req.Messages), cfg, nil
}

type callRef struct {
	name  string
	index int
}

// geminiContents converte a conversa. O Gemini liga resultado e chamada pelo
// nome e pela ordem, não pelo ID, então o ID é traduzido para o nome da
// chamada original e os resultados seguem a ordem das chamadas.
func geminiContents(msgs []Message) []*genai.Content {
	calls := map[string]callRef{}
	var out []*genai.Content
	var results []*genai.Part
	var order []int
	flush := func() {
		if len(results) == 0 {
			return
		}
		sort.Sort(&byIndex{parts: results, idx: order})
		out = append(out, &genai.Content{Role: genai.RoleUser, Parts: results})
		results, order = nil, nil
	}
	for _, m := range msgs {
		if m.Role == RoleTool {
			for _, r := range m.ToolResults {
				ref := calls[r.CallID]
				key := "output"
				if r.IsError {
					key = "error"
				}
				results = append(results, &genai.Part{FunctionResponse: &genai.FunctionResponse{
					Name:     ref.name,
					Response: map[string]any{key: r.Content},
				}})
				order = append(order, ref.index)
			}
			continue
		}
		flush()
		switch m.Role {
		case RoleUser:
			out = append(out, genai.NewContentFromText(m.Text, genai.RoleUser))
		case RoleAssistant:
			for _, c := range m.ToolCalls {
				calls[c.ID] = callRef{name: c.Name, index: len(calls)}
			}
			out = append(out, &genai.Content{Role: genai.RoleModel, Parts: geminiAssistantParts(m)})
		}
	}
	flush()
	return out
}

type byIndex struct {
	parts []*genai.Part
	idx   []int
}

func (b *byIndex) Len() int           { return len(b.parts) }
func (b *byIndex) Less(i, j int) bool { return b.idx[i] < b.idx[j] }
func (b *byIndex) Swap(i, j int) {
	b.parts[i], b.parts[j] = b.parts[j], b.parts[i]
	b.idx[i], b.idx[j] = b.idx[j], b.idx[i]
}

// geminiAssistantParts reaproveita as partes originais quando há assinaturas
// de raciocínio guardadas; senão reconstrói a mensagem pelos campos neutros.
func geminiAssistantParts(m Message) []*genai.Part {
	var parts []*genai.Part
	if decodeState(ProviderGemini, m.ProviderState, &parts) && len(parts) > 0 {
		return parts
	}
	if m.Text != "" {
		parts = append(parts, genai.NewPartFromText(m.Text))
	}
	for _, c := range m.ToolCalls {
		var args map[string]any
		_ = json.Unmarshal(objectOrEmpty(c.Arguments), &args) // já validado
		parts = append(parts, &genai.Part{FunctionCall: &genai.FunctionCall{Name: c.Name, Args: args}})
	}
	return parts
}

func geminiResponse(req Request, resp *genai.GenerateContentResponse) (*Response, error) {
	out := &Response{}
	if u := resp.UsageMetadata; u != nil {
		out.Usage = &Usage{
			InputTokens:  int(u.PromptTokenCount),
			OutputTokens: int(u.CandidatesTokenCount + u.ThoughtsTokenCount),
		}
	}
	if len(resp.Candidates) == 0 {
		if pf := resp.PromptFeedback; pf != nil && pf.BlockReason != "" {
			out.StopReason = StopRefusal
			return out, nil
		}
		return nil, invalidResponse(ProviderGemini, "no candidates")
	}
	cand := resp.Candidates[0]
	if cand.FinishReason == genai.FinishReasonMalformedFunctionCall {
		// Falha transitória conhecida do modelo; vale uma nova tentativa.
		e := invalidResponse(ProviderGemini, "malformed function call")
		e.Retryable = true
		return nil, e
	}

	previous := 0
	for _, m := range req.Messages {
		previous += len(m.ToolCalls)
	}
	var parts []*genai.Part
	if cand.Content != nil {
		parts = cand.Content.Parts
	}
	signed := false
	for _, p := range parts {
		signed = signed || len(p.ThoughtSignature) > 0
		switch {
		case p.FunctionCall != nil:
			id := p.FunctionCall.ID
			if id == "" {
				id = fmt.Sprintf("call_%d", previous+len(out.ToolCalls)+1)
			}
			args, err := json.Marshal(p.FunctionCall.Args)
			if err != nil {
				return nil, invalidResponse(ProviderGemini, "function call arguments")
			}
			out.ToolCalls = append(out.ToolCalls, ToolCall{ID: id, Name: p.FunctionCall.Name, Arguments: args})
		case p.Text != "" && !p.Thought:
			out.Text += p.Text
		}
	}
	if signed {
		out.ProviderState = encodeState(ProviderGemini, parts)
	}
	out.StopReason = geminiStop(cand.FinishReason, len(out.ToolCalls) > 0)
	return out, nil
}

func geminiStop(r genai.FinishReason, hasCalls bool) StopReason {
	switch r {
	case genai.FinishReasonStop, genai.FinishReasonUnspecified:
		if hasCalls {
			return StopToolUse
		}
		return StopEndTurn
	case genai.FinishReasonMaxTokens:
		return StopMaxTokens
	case genai.FinishReasonSafety, genai.FinishReasonBlocklist, genai.FinishReasonProhibitedContent,
		genai.FinishReasonSPII, genai.FinishReasonRecitation:
		return StopRefusal
	default:
		return StopOther
	}
}

// geminiError classifica erros HTTP do SDK; os demais seguem crus.
func geminiError(err error) error {
	var apiErr genai.APIError
	if !errors.As(err, &apiErr) {
		return err
	}
	return classifyStatus(ProviderGemini, apiErr.Code, 0)
}
