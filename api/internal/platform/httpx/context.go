package httpx

import (
	"context"
	"net/http"
)

// contextWriter carrega o contexto da requisição no ResponseWriter. O
// WriteError não recebe *http.Request (228 chamadores), mas precisa do
// contexto para logar com trace.id e reportar o erro à transação do
// New Relic.
type contextWriter struct {
	http.ResponseWriter
	ctx context.Context
}

// BindContext devolve w carregando ctx, que o WriteError usa em logs e na
// observabilidade. Quem embrulha o resultado deve expor Unwrap(), como o
// chi e o net/http (http.ResponseController) fazem.
func BindContext(w http.ResponseWriter, ctx context.Context) http.ResponseWriter {
	return contextWriter{ResponseWriter: w, ctx: ctx}
}

func (c contextWriter) Unwrap() http.ResponseWriter { return c.ResponseWriter }

// requestContext procura o contexto guardado por BindContext em w ou nos
// writers que ele embrulha; sem ele, devolve context.Background().
func requestContext(w http.ResponseWriter) context.Context {
	for w != nil {
		switch v := w.(type) {
		case contextWriter:
			return v.ctx
		case interface{ Unwrap() http.ResponseWriter }:
			w = v.Unwrap()
		default:
			return context.Background()
		}
	}
	return context.Background()
}
