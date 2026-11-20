package httpx

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"reflect"

	"github.com/newrelic/go-agent/v3/newrelic"
)

type dataEnvelope struct {
	Data any `json:"data"`
}

type listEnvelope struct {
	Data any      `json:"data"`
	Meta listMeta `json:"meta"`
}

type listMeta struct {
	Page     int   `json:"page"`
	PageSize int   `json:"page_size"`
	Total    int64 `json:"total"`
}

type errorEnvelope struct {
	Error *Error `json:"error"`
}

// WriteJSON escreve {"data": data} com o status informado.
func WriteJSON(w http.ResponseWriter, status int, data any) {
	write(w, status, dataEnvelope{Data: data})
}

// WriteList escreve {"data": [...], "meta": {...}} com status 200. Uma fatia
// nil sai como [] para o cliente nunca receber "data": null numa lista.
func WriteList(w http.ResponseWriter, data any, p Pagination, total int64) {
	if v := reflect.ValueOf(data); !v.IsValid() || (v.Kind() == reflect.Slice && v.IsNil()) {
		data = []any{}
	}
	write(w, http.StatusOK, listEnvelope{
		Data: data,
		Meta: listMeta{Page: p.Page, PageSize: p.PageSize, Total: total},
	})
}

// WriteError escreve {"error": {...}}. *Error vira sua resposta; qualquer
// outro erro é logado e vira 500 sem expor a mensagem interna.
//
// Todo erro que vira 5xx é reportado à transação do New Relic (a mesma do
// log, que sai com trace.id), exceto o ErrInternal passado direto: ele é a
// resposta genérica de quem já reportou a causa (logging.Recover). Erros 4xx
// são respostas esperadas e não são reportados.
func WriteError(w http.ResponseWriter, err error) {
	ctx := requestContext(w)
	var e *Error
	if !errors.As(err, &e) {
		slog.ErrorContext(ctx, "unhandled error", "err", err)
		e = ErrInternal
	}
	if e.Status >= http.StatusInternalServerError && !errors.Is(err, ErrInternal) {
		newrelic.FromContext(ctx).NoticeError(err)
	}
	write(w, e.Status, errorEnvelope{Error: e})
}

func write(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(body); err != nil {
		slog.ErrorContext(requestContext(w), "write response", "err", err)
	}
}
