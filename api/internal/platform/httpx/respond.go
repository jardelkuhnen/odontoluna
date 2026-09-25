package httpx

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"reflect"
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
func WriteError(w http.ResponseWriter, err error) {
	var e *Error
	if !errors.As(err, &e) {
		slog.Error("unhandled error", "err", err)
		e = ErrInternal
	}
	write(w, e.Status, errorEnvelope{Error: e})
}

func write(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(body); err != nil {
		slog.Error("write response", "err", err)
	}
}
