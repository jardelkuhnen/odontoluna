// Package ai define a interface neutra de provedores de IA do atendimento por
// WhatsApp, os adaptadores Claude e Gemini e um simulador determinístico.
//
// O provedor só traduz: recebe uma conversa mínima e as definições de
// funções, chama o modelo e devolve texto e/ou chamadas estruturadas. Ele
// não executa funções, não consulta o banco e não decide clínica nem
// paciente; autorização, confirmação e execução pertencem à camada de
// agenda. O limite total de ações por conversa também é do orquestrador:
// Response.ToolCalls, Response.Attempts e Response.Usage dão a ele o que
// precisa para contar.
//
// Nenhum tipo público deste pacote depende do SDK de um provedor.
package ai

import (
	"context"
	"encoding/json"
)

// Provider chama um modelo uma vez (com tentativas limitadas para falhas
// transitórias) e devolve a resposta normalizada.
//
// A interface existe porque há mais de uma implementação real (Claude,
// Gemini e o simulador): o orquestrador e seus testes só dependem dela.
type Provider interface {
	Generate(ctx context.Context, req Request) (*Response, error)
}

// Role é o autor de uma mensagem da conversa.
type Role string

const (
	RoleUser      Role = "user"
	RoleAssistant Role = "assistant"
	// RoleTool carrega os resultados de funções pedidas pelo assistente.
	RoleTool Role = "tool"
)

// Message é uma mensagem da conversa mínima enviada ao provedor.
type Message struct {
	Role Role
	// Text é o texto da mensagem (usuário ou assistente).
	Text string
	// ToolCalls são as funções pedidas pelo assistente nesta mensagem.
	ToolCalls []ToolCall
	// ToolResults só existem em RoleTool, um por ToolCall pedido.
	ToolResults []ToolResult
	// ProviderState é um dado opaco devolvido em Response.ProviderState.
	// O orquestrador guarda e reenvia sem alterar, na mensagem do
	// assistente: os provedores exigem que blocos de raciocínio e
	// assinaturas voltem intactos junto das chamadas de função. Estado de
	// outro provedor é ignorado.
	ProviderState []byte
}

// ToolCall é uma função que o modelo pediu para executar.
type ToolCall struct {
	// ID liga a chamada ao seu resultado. É único na conversa.
	ID   string
	Name string
	// Arguments é um objeto JSON; vazio equivale a {}.
	Arguments json.RawMessage
}

// ToolResult é o resultado de uma ToolCall, produzido pela camada de agenda.
type ToolResult struct {
	CallID  string
	Content string
	// IsError marca que a função falhou ou foi recusada.
	IsError bool
}

// ToolDefinition descreve uma função que o modelo pode pedir.
type ToolDefinition struct {
	// Name usa letras, dígitos, "_" e "-", começa por letra ou "_" e tem no
	// máximo 64 caracteres (interseção do que Claude e Gemini aceitam).
	Name        string
	Description string
	// Schema é um JSON Schema com "type": "object" para os argumentos.
	// Vazio equivale a um objeto sem propriedades.
	Schema json.RawMessage
}

// Request é uma chamada ao provedor. O modelo e os limites vêm da Config.
type Request struct {
	// System são as instruções do assistente.
	System   string
	Messages []Message
	Tools    []ToolDefinition
	// MaxOutputTokens reduz o limite de saída desta chamada; zero (ou acima
	// do limite da Config) usa o da Config.
	MaxOutputTokens int
}

// StopReason é o motivo pelo qual o modelo parou.
type StopReason string

const (
	// StopEndTurn: o modelo terminou de responder.
	StopEndTurn StopReason = "end_turn"
	// StopToolUse: o modelo pediu funções e espera os resultados.
	StopToolUse StopReason = "tool_use"
	// StopMaxTokens: a saída foi cortada pelo limite de tokens.
	StopMaxTokens StopReason = "max_tokens"
	// StopRefusal: o provedor recusou ou filtrou a resposta.
	StopRefusal StopReason = "refusal"
	// StopOther: qualquer outro motivo informado pelo provedor.
	StopOther StopReason = "other"
)

// Usage é o consumo de tokens informado pelo provedor.
type Usage struct {
	InputTokens  int
	OutputTokens int
}

// Response é a resposta normalizada de um provedor.
type Response struct {
	Text       string
	ToolCalls  []ToolCall
	StopReason StopReason
	// Usage é nil quando o provedor não informou o consumo.
	Usage *Usage
	// Attempts é o número de chamadas ao provedor feitas (1 se não houve
	// nova tentativa).
	Attempts int
	// ProviderState deve ser reenviado em Message.ProviderState.
	ProviderState []byte
}

// AssistantMessage devolve a mensagem a acrescentar ao histórico para a
// próxima chamada.
func (r *Response) AssistantMessage() Message {
	return Message{
		Role:          RoleAssistant,
		Text:          r.Text,
		ToolCalls:     r.ToolCalls,
		ProviderState: r.ProviderState,
	}
}
