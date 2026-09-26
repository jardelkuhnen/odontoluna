package httpx

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestWriteJSON(t *testing.T) {
	t.Parallel()
	w := httptest.NewRecorder()

	WriteJSON(w, http.StatusCreated, map[string]string{"id": "abc"})

	assert.Equal(t, http.StatusCreated, w.Code)
	assert.Equal(t, "application/json; charset=utf-8", w.Header().Get("Content-Type"))
	assert.JSONEq(t, `{"data":{"id":"abc"}}`, w.Body.String())
}

func TestWriteList(t *testing.T) {
	t.Parallel()
	p := Pagination{Page: 2, PageSize: 20}

	tests := []struct {
		name string
		data any
		want string
	}{
		{"com itens", []string{"a", "b"}, `{"data":["a","b"],"meta":{"page":2,"page_size":20,"total":22}}`},
		{"fatia nil vira lista vazia", []string(nil), `{"data":[],"meta":{"page":2,"page_size":20,"total":22}}`},
		{"nil vira lista vazia", nil, `{"data":[],"meta":{"page":2,"page_size":20,"total":22}}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			w := httptest.NewRecorder()

			WriteList(w, tt.data, p, 22)

			assert.Equal(t, http.StatusOK, w.Code)
			assert.JSONEq(t, tt.want, w.Body.String())
		})
	}
}

func TestWriteError(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name       string
		err        error
		wantStatus int
		wantBody   string
	}{
		{
			"não encontrado", ErrNotFound, http.StatusNotFound,
			`{"error":{"code":"not_found","message":"Registro não encontrado"}}`,
		},
		{
			"não encontrado do domínio", NotFound("Paciente não encontrado"), http.StatusNotFound,
			`{"error":{"code":"not_found","message":"Paciente não encontrado"}}`,
		},
		{
			"conflito", Conflict("Consulta já cancelada"), http.StatusConflict,
			`{"error":{"code":"conflict","message":"Consulta já cancelada"}}`,
		},
		{
			"validação", ValidationError(map[string]string{"cpf": "CPF inválido"}), http.StatusUnprocessableEntity,
			`{"error":{"code":"validation_error","message":"Dados inválidos","fields":{"cpf":"CPF inválido"}}}`,
		},
		{
			"não processável com motivo", Unprocessable("token_expired", "Link expirado"), http.StatusUnprocessableEntity,
			`{"error":{"code":"token_expired","message":"Link expirado"}}`,
		},
		{
			"não autenticado", ErrUnauthorized, http.StatusUnauthorized,
			`{"error":{"code":"unauthorized","message":"Não autenticado"}}`,
		},
		{
			"não autenticado com motivo", Unauthorized("user_inactive", "Usuário desativado"), http.StatusUnauthorized,
			`{"error":{"code":"user_inactive","message":"Usuário desativado"}}`,
		},
		{
			"sem permissão", ErrForbidden, http.StatusForbidden,
			`{"error":{"code":"forbidden","message":"Sem permissão para esta ação"}}`,
		},
		{
			"erro embrulhado", fmt.Errorf("buscar paciente: %w", ErrNotFound), http.StatusNotFound,
			`{"error":{"code":"not_found","message":"Registro não encontrado"}}`,
		},
		{
			"erro desconhecido vira 500 sem expor a mensagem", errors.New("pq: senha do banco errada"), http.StatusInternalServerError,
			`{"error":{"code":"internal_error","message":"Erro interno. Tente novamente."}}`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			w := httptest.NewRecorder()

			WriteError(w, tt.err)

			assert.Equal(t, tt.wantStatus, w.Code)
			assert.Equal(t, "application/json; charset=utf-8", w.Header().Get("Content-Type"))
			assert.JSONEq(t, tt.wantBody, w.Body.String())
		})
	}
}

func TestErrorMessage(t *testing.T) {
	t.Parallel()
	assert.Equal(t, "conflict: Consulta já cancelada", Conflict("Consulta já cancelada").Error())
}
