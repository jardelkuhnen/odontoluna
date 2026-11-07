package ai

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
)

// Responder produz a resposta do simulador para uma requisição.
type Responder func(req Request) (*Response, error)

// Simulator é um provedor determinístico, sem rede nem chave, para CI e
// testes do orquestrador. Passa pela mesma validação, limites e tentativas
// dos provedores reais, e guarda as requisições recebidas.
type Simulator struct {
	g *guarded

	mu   sync.Mutex
	reqs []Request
}

// NewSimulator cria um simulador que responde com respond.
func NewSimulator(cfg Config, respond Responder) *Simulator {
	cfg = cfg.withDefaults()
	s := &Simulator{}
	s.g = &guarded{
		name: ProviderSimulator,
		cfg:  cfg,
		attempt: func(_ context.Context, req Request, _ int) (*Response, error) {
			s.mu.Lock()
			s.reqs = append(s.reqs, req)
			s.mu.Unlock()
			return respond(req)
		},
	}
	return s
}

func (s *Simulator) Generate(ctx context.Context, req Request) (*Response, error) {
	return s.g.Generate(ctx, req)
}

// Requests devolve as requisições que chegaram ao responder (uma por
// tentativa), na ordem.
func (s *Simulator) Requests() []Request {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]Request(nil), s.reqs...)
}

// Scripted devolve um Responder que entrega, em ordem, uma resposta (ou
// erro) por chamada. Esgotado o roteiro, falha: o teste pediu mais
// chamadas do que previu.
func Scripted(steps ...Step) Responder {
	var mu sync.Mutex
	next := 0
	return func(Request) (*Response, error) {
		mu.Lock()
		defer mu.Unlock()
		if next >= len(steps) {
			return nil, fmt.Errorf("simulator: script exhausted after %d steps", len(steps))
		}
		st := steps[next]
		next++
		return st.Response, st.Err
	}
}

// Step é um passo do roteiro: uma resposta ou um erro.
type Step struct {
	Response *Response
	Err      error
}

// Echo é o responder padrão do provider "simulator". Reage ao último turno:
//   - mensagem de usuário com linhas "/call <função> <json>": pede essas
//     funções (IDs sim_1, sim_2...), uma por linha;
//   - resultados de funções: responde "Concluído: <n> resultado(s).";
//   - qualquer outro texto: responde "Simulador: mensagem recebida.".
//
// O consumo é a contagem de bytes dividida por 4, só para exercitar limites.
func Echo(req Request) (*Response, error) {
	last := req.Messages[len(req.Messages)-1]
	resp := &Response{StopReason: StopEndTurn}
	switch {
	case last.Role == RoleTool:
		resp.Text = fmt.Sprintf("Concluído: %d resultado(s).", len(last.ToolResults))
	case last.Role == RoleUser && strings.HasPrefix(last.Text, "/call "):
		for line := range strings.SplitSeq(last.Text, "\n") {
			name, args, _ := strings.Cut(strings.TrimPrefix(line, "/call "), " ")
			if name == "" {
				continue
			}
			if args = strings.TrimSpace(args); args == "" {
				args = "{}"
			}
			resp.ToolCalls = append(resp.ToolCalls, ToolCall{
				ID:        fmt.Sprintf("sim_%d", len(resp.ToolCalls)+1+countCalls(req)),
				Name:      name,
				Arguments: json.RawMessage(args),
			})
		}
		resp.StopReason = StopToolUse
	default:
		resp.Text = "Simulador: mensagem recebida."
	}
	resp.Usage = &Usage{InputTokens: req.inputSize() / 4, OutputTokens: (len(resp.Text) + 3) / 4}
	return resp, nil
}

func countCalls(req Request) int {
	n := 0
	for _, m := range req.Messages {
		n += len(m.ToolCalls)
	}
	return n
}
