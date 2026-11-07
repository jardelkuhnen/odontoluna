package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"
)

// Transporte HTTP falso: nenhum teste deste pacote abre conexão de rede nem
// usa chave real. Os SDKs oficiais rodam de verdade (serialização, cabeçalhos,
// decodificação); só o último passo, o envio, é trocado.

type reply struct {
	status  int
	body    string
	headers map[string]string
	err     error // erro de transporte (rede)
	hang    bool  // não responde até o contexto da chamada acabar
}

type recorded struct {
	url    string
	header http.Header
	body   []byte
}

type fakeTransport struct {
	mu      sync.Mutex
	replies []reply
	reqs    []recorded
}

func newFake(replies ...reply) *fakeTransport { return &fakeTransport{replies: replies} }

func (f *fakeTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	var body []byte
	if r.Body != nil {
		body, _ = io.ReadAll(r.Body)
	}
	f.mu.Lock()
	idx := len(f.reqs)
	f.reqs = append(f.reqs, recorded{url: r.URL.String(), header: r.Header.Clone(), body: body})
	var rp reply
	if idx < len(f.replies) {
		rp = f.replies[idx]
	} else {
		rp = reply{err: fmt.Errorf("fake transport: unexpected request %d", idx+1)}
	}
	f.mu.Unlock()

	switch {
	case rp.hang:
		<-r.Context().Done()
		return nil, r.Context().Err()
	case rp.err != nil:
		return nil, rp.err
	}
	h := http.Header{"Content-Type": {"application/json"}}
	for k, v := range rp.headers {
		h.Set(k, v)
	}
	return &http.Response{
		StatusCode: rp.status,
		Header:     h,
		Body:       io.NopCloser(strings.NewReader(rp.body)),
		Request:    r,
	}, nil
}

func (f *fakeTransport) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.reqs)
}

func (f *fakeTransport) request(i int) recorded {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.reqs[i]
}

// secretKey e secretText nunca podem aparecer em logs nem em erros.
const (
	secretKey  = "sk-test-NAO-VAZAR-123"
	secretText = "Paciente com dor no dente 36, CPF 000.000.000-00"
)

// logBuffer devolve um logger JSON em memória, no nível debug.
func logBuffer() (*slog.Logger, *bytes.Buffer) {
	buf := &bytes.Buffer{}
	return slog.New(slog.NewJSONHandler(buf, &slog.HandlerOptions{Level: slog.LevelDebug})), buf
}

// sleeps registra as esperas entre tentativas sem esperar de verdade.
type sleeps struct {
	mu sync.Mutex
	ds []time.Duration
}

func (s *sleeps) sleep(_ context.Context, d time.Duration) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ds = append(s.ds, d)
	return nil
}

func (s *sleeps) list() []time.Duration {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]time.Duration(nil), s.ds...)
}

// backend descreve como falar com um provedor pela fiação (JSON) dele, para
// que os mesmos testes de contrato rodem em Claude e Gemini.
type backend struct {
	name  string
	model string
	// ok monta uma resposta HTTP 200 normal.
	ok func(r okReply) reply
	// fail monta uma resposta de erro HTTP.
	fail func(status int, message string) reply
	// garbage é um 200 que não é JSON.
	garbage reply
	// maxOutput lê o limite de saída enviado; model, o modelo.
	maxOutput func(rec recorded) int
	modelOf   func(rec recorded) string
	// apiKeyHeader é o cabeçalho com a chave, precedida de keyPrefix.
	apiKeyHeader string
	keyPrefix    string
	// signature monta uma resposta com estado de raciocínio assinado.
	signed func(sig string) reply
}

type okReply struct {
	text  string
	calls []ToolCall
	stop  StopReason
	usage *Usage
	// rawArgs substitui os argumentos das chamadas (para saídas inválidas).
	rawArgs string
}

func mustJSON(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return string(b)
}

var claudeBackend = backend{
	name:         ProviderClaude,
	model:        "modelo-claude-teste",
	apiKeyHeader: "Authorization",
	keyPrefix:    "Bearer ", // o SDK v2 da Anthropic envia a chave como Bearer
	ok: func(r okReply) reply {
		var content []any
		if r.text != "" {
			content = append(content, map[string]any{"type": "text", "text": r.text})
		}
		for _, c := range r.calls {
			var input any = json.RawMessage(c.Arguments)
			if r.rawArgs != "" {
				input = json.RawMessage(r.rawArgs)
			}
			content = append(content, map[string]any{"type": "tool_use", "id": c.ID, "name": c.Name, "input": input})
		}
		stop := map[StopReason]string{
			StopEndTurn: "end_turn", StopToolUse: "tool_use", StopMaxTokens: "max_tokens", StopRefusal: "refusal",
		}[r.stop]
		msg := map[string]any{
			"id": "msg_1", "type": "message", "role": "assistant", "model": "modelo-claude-teste",
			"content": content, "stop_reason": stop, "stop_sequence": nil,
		}
		if r.usage != nil {
			msg["usage"] = map[string]any{"input_tokens": r.usage.InputTokens, "output_tokens": r.usage.OutputTokens}
		} else {
			msg["usage"] = map[string]any{"input_tokens": 0, "output_tokens": 0}
		}
		return reply{status: 200, body: mustJSON(msg)}
	},
	fail: func(status int, message string) reply {
		return reply{status: status, body: mustJSON(map[string]any{
			"type": "error", "error": map[string]any{"type": "api_error", "message": message},
		})}
	},
	garbage: reply{status: 200, body: "<html>isto não é JSON</html>"},
	maxOutput: func(rec recorded) int {
		var b struct {
			MaxTokens int `json:"max_tokens"`
		}
		_ = json.Unmarshal(rec.body, &b)
		return b.MaxTokens
	},
	modelOf: func(rec recorded) string {
		var b struct {
			Model string `json:"model"`
		}
		_ = json.Unmarshal(rec.body, &b)
		return b.Model
	},
	signed: func(sig string) reply {
		return reply{status: 200, body: mustJSON(map[string]any{
			"id": "msg_2", "type": "message", "role": "assistant", "model": "modelo-claude-teste",
			"content": []any{
				map[string]any{"type": "thinking", "thinking": "raciocínio", "signature": sig},
				map[string]any{"type": "tool_use", "id": "toolu_s", "name": "find_slots", "input": map[string]any{"date": "2026-11-10"}},
			},
			"stop_reason": "tool_use", "stop_sequence": nil,
			"usage": map[string]any{"input_tokens": 1, "output_tokens": 1},
		})}
	},
}

var geminiBackend = backend{
	name:         ProviderGemini,
	model:        "modelo-gemini-teste",
	apiKeyHeader: "X-Goog-Api-Key",
	ok: func(r okReply) reply {
		var parts []any
		if r.text != "" {
			parts = append(parts, map[string]any{"text": r.text})
		}
		for _, c := range r.calls {
			var args any = json.RawMessage(c.Arguments)
			if r.rawArgs != "" {
				args = json.RawMessage(r.rawArgs)
			}
			parts = append(parts, map[string]any{"functionCall": map[string]any{"name": c.Name, "args": args}})
		}
		finish := map[StopReason]string{
			StopEndTurn: "STOP", StopToolUse: "STOP", StopMaxTokens: "MAX_TOKENS", StopRefusal: "SAFETY",
		}[r.stop]
		cand := map[string]any{"finishReason": finish}
		if len(parts) > 0 {
			cand["content"] = map[string]any{"role": "model", "parts": parts}
		}
		resp := map[string]any{"candidates": []any{cand}}
		if r.usage != nil {
			resp["usageMetadata"] = map[string]any{
				"promptTokenCount": r.usage.InputTokens, "candidatesTokenCount": r.usage.OutputTokens,
			}
		}
		return reply{status: 200, body: mustJSON(resp)}
	},
	fail: func(status int, message string) reply {
		return reply{status: status, body: mustJSON(map[string]any{
			"error": map[string]any{"code": status, "message": message, "status": "ERRO"},
		})}
	},
	garbage: reply{status: 200, body: "<html>isto não é JSON</html>"},
	maxOutput: func(rec recorded) int {
		var b struct {
			GenerationConfig struct {
				MaxOutputTokens int `json:"maxOutputTokens"`
			} `json:"generationConfig"`
		}
		_ = json.Unmarshal(rec.body, &b)
		return b.GenerationConfig.MaxOutputTokens
	},
	modelOf: func(rec recorded) string {
		_, rest, _ := strings.Cut(rec.url, "/models/")
		name, _, _ := strings.Cut(rest, ":")
		return name
	},
	signed: func(sig string) reply {
		return reply{status: 200, body: mustJSON(map[string]any{
			"candidates": []any{map[string]any{
				"finishReason": "STOP",
				"content": map[string]any{"role": "model", "parts": []any{
					map[string]any{
						"functionCall":     map[string]any{"name": "find_slots", "args": map[string]any{"date": "2026-11-10"}},
						"thoughtSignature": sig,
					},
				}},
			}},
		})}
	},
}

var backends = []backend{claudeBackend, geminiBackend}

// newProvider cria o provedor do backend sobre o transporte falso. Sem
// espera real entre tentativas.
func newProvider(t *testing.T, b backend, ft *fakeTransport, mods ...func(*Config)) (Provider, *sleeps, *bytes.Buffer) {
	t.Helper()
	logger, buf := logBuffer()
	sl := &sleeps{}
	cfg := Config{
		Provider:   b.name,
		Model:      b.model,
		APIKey:     secretKey,
		HTTPClient: &http.Client{Transport: ft},
		Logger:     logger,
		sleep:      sl.sleep,
	}
	for _, m := range mods {
		m(&cfg)
	}
	p, err := New(cfg)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	return p, sl, buf
}

// Fixtures de conversa (dados fictícios, sem pessoa real).

var (
	findSlotsTool = ToolDefinition{
		Name:        "find_slots",
		Description: "Lista horários livres em uma data",
		Schema:      json.RawMessage(`{"type":"object","properties":{"date":{"type":"string"}},"required":["date"]}`),
	}
	bookSlotTool = ToolDefinition{
		Name:        "book_slot",
		Description: "Reserva um horário",
		Schema:      json.RawMessage(`{"type":"object","properties":{"slot":{"type":"string"}},"required":["slot"],"additionalProperties":false}`),
	}
)

func userRequest(text string) Request {
	return Request{
		System:   "Você atende pacientes de uma clínica.",
		Messages: []Message{{Role: RoleUser, Text: text}},
		Tools:    []ToolDefinition{findSlotsTool, bookSlotTool},
	}
}
