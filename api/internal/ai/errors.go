package ai

import (
	"errors"
	"fmt"
	"net/http"
	"time"
)

// Categorias de falha. Use errors.Is para decidir o que fazer; o
// orquestrador não precisa conhecer o provedor.
var (
	// ErrInvalidRequest: a conversa ou as funções enviadas pelo chamador
	// são inconsistentes. Nada foi enviado ao provedor.
	ErrInvalidRequest = errors.New("invalid request")
	// ErrContextTooLarge: a conversa passa do limite de entrada. Nada foi
	// enviado, ou o provedor recusou por tamanho (HTTP 413).
	ErrContextTooLarge = errors.New("context too large")
	// ErrAuth: chave inválida ou sem permissão. Não adianta tentar de novo.
	ErrAuth = errors.New("authentication failed")
	// ErrBadRequest: o provedor rejeitou a requisição (4xx).
	ErrBadRequest = errors.New("request rejected by provider")
	// ErrRateLimited: limite de uso do provedor (HTTP 429).
	ErrRateLimited = errors.New("rate limited")
	// ErrUnavailable: provedor fora do ar, sobrecarregado ou rede falhou.
	ErrUnavailable = errors.New("provider unavailable")
	// ErrTimeout: uma tentativa passou de Config.Timeout.
	ErrTimeout = errors.New("timeout")
	// ErrInvalidResponse: o provedor respondeu algo que o contrato não
	// aceita (JSON inválido, função desconhecida, resposta vazia ou
	// cortada no meio de uma chamada).
	ErrInvalidResponse = errors.New("invalid provider response")
)

// Error é a falha de uma chamada. Não carrega a mensagem do provedor nem
// trechos da conversa: elas podem repetir dados clínicos e nunca vão a
// logs ou a erros devolvidos.
type Error struct {
	// Kind é uma das variáveis Err* acima.
	Kind     error
	Provider string
	// Status é o HTTP status do provedor, quando houve resposta.
	Status int
	// Retryable diz se vale tentar de novo (o pacote já tentou até
	// Config.MaxAttempts).
	Retryable bool
	// RetryAfter é a espera pedida pelo provedor, quando informada.
	RetryAfter time.Duration
	// Attempts é quantas chamadas foram feitas antes de desistir.
	Attempts int
	// Detail é um diagnóstico fixo, sem texto vindo do modelo.
	Detail string
}

func (e *Error) Error() string {
	msg := fmt.Sprintf("ai: %s: %v", e.Provider, e.Kind)
	if e.Status != 0 {
		msg += fmt.Sprintf(" (status %d)", e.Status)
	}
	if e.Detail != "" {
		msg += ": " + e.Detail
	}
	if e.Attempts > 1 {
		msg += fmt.Sprintf(" after %d attempts", e.Attempts)
	}
	return msg
}

func (e *Error) Unwrap() error { return e.Kind }

// classifyStatus traduz um HTTP status de erro do provedor.
func classifyStatus(provider string, status int, retryAfter time.Duration) *Error {
	e := &Error{Provider: provider, Status: status, RetryAfter: retryAfter}
	switch {
	case status == http.StatusUnauthorized || status == http.StatusForbidden:
		e.Kind = ErrAuth
	case status == http.StatusRequestEntityTooLarge:
		e.Kind = ErrContextTooLarge
	case status == http.StatusTooManyRequests:
		e.Kind, e.Retryable = ErrRateLimited, true
	case status == http.StatusRequestTimeout:
		e.Kind, e.Retryable = ErrTimeout, true
	case status >= 500:
		// Inclui 529 (sobrecarga da Anthropic).
		e.Kind, e.Retryable = ErrUnavailable, true
	default:
		e.Kind = ErrBadRequest
	}
	return e
}

func invalidResponse(provider, detail string) *Error {
	return &Error{Kind: ErrInvalidResponse, Provider: provider, Detail: detail}
}
