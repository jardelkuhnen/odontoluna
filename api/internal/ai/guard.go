package ai

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/url"
	"strconv"
	"time"
)

// attemptFunc faz uma única chamada ao provedor, sem validar nem repetir.
// Devolve erros já classificados (*Error) ou erros crus de transporte.
type attemptFunc func(ctx context.Context, req Request, maxOutput int) (*Response, error)

// guarded aplica a política comum a todos os provedores: validação da
// conversa, limite de entrada, timeout por tentativa, tentativas limitadas
// com espera exponencial, validação da saída e logs sem conteúdo.
type guarded struct {
	name    string
	cfg     Config
	attempt attemptFunc
}

func (g *guarded) Generate(ctx context.Context, req Request) (*Response, error) {
	if err := req.validate(); err != nil {
		return nil, &Error{Kind: ErrInvalidRequest, Provider: g.name, Detail: err.Error()}
	}
	if req.inputSize() > g.cfg.MaxInputBytes {
		return nil, &Error{Kind: ErrContextTooLarge, Provider: g.name, Detail: "input over configured limit"}
	}
	maxOutput := g.cfg.MaxOutputTokens
	if req.MaxOutputTokens > 0 && req.MaxOutputTokens < maxOutput {
		maxOutput = req.MaxOutputTokens
	}

	for attempt := 1; ; attempt++ {
		if err := ctx.Err(); err != nil {
			return nil, fmt.Errorf("ai: %s: %w", g.name, err)
		}
		start := time.Now()
		resp, err := g.once(ctx, req, maxOutput)
		if err == nil {
			resp.Attempts = attempt
			g.logAttempt(ctx, slog.LevelInfo, attempt, time.Since(start), resp, nil)
			return resp, nil
		}
		if ctx.Err() != nil {
			// O chamador cancelou ou o prazo dele acabou: sem nova tentativa.
			return nil, fmt.Errorf("ai: %s: %w", g.name, ctx.Err())
		}
		var aerr *Error
		errors.As(err, &aerr)
		aerr.Attempts = attempt
		last := attempt >= g.cfg.MaxAttempts || !aerr.Retryable
		level := slog.LevelWarn
		if last {
			level = slog.LevelError
		}
		g.logAttempt(ctx, level, attempt, time.Since(start), nil, aerr)
		if last {
			return nil, aerr
		}
		if err := g.cfg.wait(ctx, g.backoff(attempt, aerr.RetryAfter)); err != nil {
			return nil, fmt.Errorf("ai: %s: %w", g.name, err)
		}
	}
}

// once faz uma tentativa com timeout próprio e devolve sempre *Error.
func (g *guarded) once(ctx context.Context, req Request, maxOutput int) (*Response, error) {
	actx, cancel := context.WithTimeout(ctx, g.cfg.Timeout)
	defer cancel()
	resp, err := g.attempt(actx, req, maxOutput)
	if err == nil {
		err = validateResponse(g.name, req, resp)
	}
	if err != nil {
		return nil, g.normalize(ctx, actx, err)
	}
	return resp, nil
}

// normalize converte qualquer erro de uma tentativa em *Error.
func (g *guarded) normalize(ctx, attemptCtx context.Context, err error) error {
	var aerr *Error
	switch {
	case errors.As(err, &aerr):
		return aerr
	case ctx.Err() != nil:
		return err
	case errors.Is(attemptCtx.Err(), context.DeadlineExceeded):
		return &Error{Kind: ErrTimeout, Provider: g.name, Retryable: true}
	}
	var uerr *url.Error
	var nerr net.Error
	if errors.As(err, &uerr) || errors.As(err, &nerr) {
		return &Error{Kind: ErrUnavailable, Provider: g.name, Retryable: true, Detail: "network error"}
	}
	// O SDK não conseguiu interpretar a resposta.
	return invalidResponse(g.name, "undecodable response")
}

// backoff é a espera antes da próxima tentativa: exponencial a partir de
// RetryBaseDelay, ou o Retry-After do provedor, limitado a RetryMaxDelay.
func (g *guarded) backoff(attempt int, retryAfter time.Duration) time.Duration {
	d := g.cfg.RetryBaseDelay << (attempt - 1)
	if retryAfter > d {
		d = retryAfter
	}
	if d > g.cfg.RetryMaxDelay || d <= 0 {
		d = g.cfg.RetryMaxDelay
	}
	return d
}

// wait espera d ou até o contexto acabar.
func (c Config) wait(ctx context.Context, d time.Duration) error {
	if c.sleep != nil {
		return c.sleep(ctx, d)
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-t.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// logAttempt registra só metadados: nunca texto da conversa, argumentos ou
// resultados de funções, instruções do sistema nem chaves.
func (g *guarded) logAttempt(ctx context.Context, level slog.Level, attempt int, took time.Duration, resp *Response, err *Error) {
	attrs := []slog.Attr{
		slog.String("provider", g.name),
		slog.String("model", g.cfg.Model),
		slog.Int("attempt", attempt),
		slog.Int64("duration_ms", took.Milliseconds()),
	}
	msg := "ai generate ok"
	if resp != nil {
		attrs = append(attrs,
			slog.String("stop_reason", string(resp.StopReason)),
			slog.Int("tool_calls", len(resp.ToolCalls)))
		if resp.Usage != nil {
			attrs = append(attrs,
				slog.Int("input_tokens", resp.Usage.InputTokens),
				slog.Int("output_tokens", resp.Usage.OutputTokens))
		}
	}
	if err != nil {
		msg = "ai generate failed"
		attrs = append(attrs,
			slog.String("error", err.Kind.Error()),
			slog.Int("status", err.Status),
			slog.Bool("retryable", err.Retryable))
	}
	g.cfg.Logger.LogAttrs(ctx, level, msg, attrs...)
}

// retryAfterSeconds lê um cabeçalho Retry-After em segundos.
func retryAfterSeconds(v string) time.Duration {
	if s, err := strconv.Atoi(v); err == nil && s > 0 {
		return time.Duration(s) * time.Second
	}
	return 0
}

// providerState é o envelope do dado opaco de Message.ProviderState.
type providerState struct {
	Provider string          `json:"provider"`
	Data     json.RawMessage `json:"data"`
}

func encodeState(provider string, data any) []byte {
	raw, err := json.Marshal(data)
	if err != nil {
		return nil
	}
	out, err := json.Marshal(providerState{Provider: provider, Data: raw})
	if err != nil {
		return nil
	}
	return out
}

// decodeState preenche into com o estado do provedor; false se não houver
// estado, se for de outro provedor ou se estiver ilegível (o histórico é
// então reconstruído só com os campos neutros).
func decodeState(provider string, raw []byte, into any) bool {
	if len(raw) == 0 {
		return false
	}
	var st providerState
	if json.Unmarshal(raw, &st) != nil || st.Provider != provider {
		return false
	}
	return json.Unmarshal(st.Data, into) == nil
}
