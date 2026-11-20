// Package logging configura o slog em JSON e os middlewares de request id,
// log de acesso e recuperação de pânico.
package logging

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"runtime/debug"
	"time"

	"github.com/go-chi/chi/v5/middleware"
	"github.com/newrelic/go-agent/v3/newrelic"

	"github.com/jardelkuhnen/odontoluna/api/internal/platform/httpx"
)

// RequestIDHeader é lido da requisição (se vier de um proxy) e devolvido na
// resposta, para o cliente citar o id ao reportar um erro.
const RequestIDHeader = "X-Request-Id"

const maxRequestIDLen = 64

type ctxKey struct{}

// New cria o logger JSON.
func New(w io.Writer) *slog.Logger {
	return slog.New(slog.NewJSONHandler(w, nil))
}

// RequestID devolve o id da requisição guardado no contexto, ou "".
func RequestID(ctx context.Context) string {
	id, _ := ctx.Value(ctxKey{}).(string)
	return id
}

// RequestIDMiddleware reaproveita o X-Request-Id recebido (até 64 bytes) ou
// gera um novo, e o coloca no contexto e na resposta.
func RequestIDMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := r.Header.Get(RequestIDHeader)
		if id == "" || len(id) > maxRequestIDLen {
			id = newID()
		}
		w.Header().Set(RequestIDHeader, id)
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), ctxKey{}, id)))
	})
}

func newID() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b) // crypto/rand.Read nunca falha (Go 1.24+)
	return hex.EncodeToString(b)
}

// AccessLog registra uma linha por requisição; 5xx sai como erro.
func AccessLog(logger *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now()
			ww := middleware.NewWrapResponseWriter(w, r.ProtoMajor)
			next.ServeHTTP(ww, r)

			status := ww.Status()
			if status == 0 {
				status = http.StatusOK // handler não escreveu nada
			}
			level := slog.LevelInfo
			if status >= http.StatusInternalServerError {
				level = slog.LevelError
			}
			logger.LogAttrs(r.Context(), level, "http request",
				slog.String("request_id", RequestID(r.Context())),
				slog.String("method", r.Method),
				slog.String("path", r.URL.Path),
				slog.Int("status", status),
				slog.Int("bytes", ww.BytesWritten()),
				slog.Int64("duration_ms", time.Since(start).Milliseconds()),
			)
		})
	}
}

// Recover transforma um pânico no handler em 500 com envelope de erro e
// loga a pilha. http.ErrAbortHandler segue adiante, como no net/http.
func Recover(logger *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			defer func() {
				rec := recover()
				if rec == nil {
					return
				}
				if rec == http.ErrAbortHandler {
					panic(rec)
				}
				newrelic.FromContext(r.Context()).NoticeError(newrelic.Error{
					Message: fmt.Sprint("panic: ", rec),
					Class:   "panic",
					Stack:   newrelic.NewStackTrace(),
				})
				logger.ErrorContext(r.Context(), "panic",
					slog.String("request_id", RequestID(r.Context())),
					slog.Any("panic", rec),
					slog.String("stack", string(debug.Stack())),
				)
				httpx.WriteError(w, httpx.ErrInternal)
			}()
			next.ServeHTTP(w, r)
		})
	}
}
