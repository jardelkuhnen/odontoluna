package observability

import (
	"context"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/newrelic/go-agent/v3/newrelic"

	"github.com/jardelkuhnen/odontoluna/api/internal/platform/httpx"
)

// unmatched agrupa o que não casou com nenhuma rota (404 de varredura): sem
// isso cada caminho aleatório viraria uma transação própria no New Relic.
const unmatched = "unmatched"

// Middleware abre uma transação por requisição, a coloca no contexto
// (newrelic.FromContext) e, no fim, a renomeia pelo padrão da rota do chi
// ("GET /api/v1/patients/{id}"), não pelo caminho com UUID. Precisa ficar
// dentro do router (r.Use), onde o chi já preencheu o RouteContext.
//
// Os caminhos em ignored (healthcheck) não geram transação. Sem app, não faz
// nada. A transação também expõe o contexto no ResponseWriter, para o
// httpx.WriteError reportar o erro 5xx nela.
func Middleware(app *newrelic.Application, ignored ...string) func(http.Handler) http.Handler {
	skip := make(map[string]bool, len(ignored))
	for _, p := range ignored {
		skip[p] = true
	}
	return func(next http.Handler) http.Handler {
		if app == nil {
			return next
		}
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if skip[r.URL.Path] {
				next.ServeHTTP(w, r)
				return
			}
			txn := app.StartTransaction(txnName(r.Method, ""))
			defer func() {
				txn.SetName(txnName(r.Method, routePattern(r)))
				txn.End()
			}()
			txn.SetWebRequestHTTP(r)
			r = r.WithContext(newrelic.NewContext(r.Context(), txn))
			next.ServeHTTP(httpx.BindContext(txn.SetWebResponse(w), r.Context()), r)
		})
	}
}

func routePattern(r *http.Request) string {
	if rctx := chi.RouteContext(r.Context()); rctx != nil {
		return rctx.RoutePattern()
	}
	return ""
}

func txnName(method, pattern string) string {
	if pattern == "" {
		pattern = unmatched
	}
	return method + " " + pattern
}

// StartSegment mede um bloco de negócio crítico dentro da transação da
// requisição (ex.: "Appointments.Schedule"). Use com defer:
//
//	defer observability.StartSegment(ctx, "Quotes.Recalculate")()
//
// Sem transação no ctx, é um no-op. Não passe dado de paciente no nome.
func StartSegment(ctx context.Context, name string) func() {
	seg := newrelic.FromContext(ctx).StartSegment(name)
	return seg.End
}
