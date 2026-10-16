// Package httpx reúne o que todo handler usa: envelopes de resposta, erros,
// leitura e validação do corpo e paginação (AGENTS.md §8).
package httpx

import "net/http"

// Error é um erro com resposta HTTP conhecida. Services devolvem *Error (ou
// erros de domínio criados com NotFound/Conflict) e o handler repassa a
// WriteError, que escreve {"error": {...}}.
type Error struct {
	Status  int               `json:"-"`
	Code    string            `json:"code"`
	Message string            `json:"message"`
	Fields  map[string]string `json:"fields,omitempty"`
}

func (e *Error) Error() string { return e.Code + ": " + e.Message }

// Erros comuns. Comparar com errors.Is (identidade do ponteiro).
var (
	ErrNotFound         = NotFound("Registro não encontrado")
	ErrConflict         = Conflict("A operação conflita com o estado atual")
	ErrUnauthorized     = Unauthorized("unauthorized", "Não autenticado")
	ErrForbidden        = &Error{Status: http.StatusForbidden, Code: "forbidden", Message: "Sem permissão para esta ação"}
	ErrBadRequest       = &Error{Status: http.StatusBadRequest, Code: "bad_request", Message: "Requisição malformada"}
	ErrMethodNotAllowed = &Error{Status: http.StatusMethodNotAllowed, Code: "method_not_allowed", Message: "Método não permitido"}
	ErrInternal         = &Error{Status: http.StatusInternalServerError, Code: "internal_error", Message: "Erro interno. Tente novamente."}
)

// NotFound cria um erro 404 com mensagem própria do domínio
// (ex.: var ErrPatientNotFound = httpx.NotFound("Paciente não encontrado")).
func NotFound(message string) *Error {
	return &Error{Status: http.StatusNotFound, Code: "not_found", Message: message}
}

// Conflict cria um erro 409 com mensagem própria do domínio.
func Conflict(message string) *Error {
	return &Error{Status: http.StatusConflict, Code: "conflict", Message: message}
}

// Unauthorized cria um erro 401 com código próprio, para o cliente saber o
// motivo (ex.: "email_not_verified").
func Unauthorized(code, message string) *Error {
	return &Error{Status: http.StatusUnauthorized, Code: code, Message: message}
}

// Unprocessable cria um erro 422 com código próprio, para pedido bem
// formado que não pode ser atendido (ex.: "token_expired").
func Unprocessable(code, message string) *Error {
	return &Error{Status: http.StatusUnprocessableEntity, Code: code, Message: message}
}

// ValidationError cria um erro 422 com a mensagem de cada campo, chaveado
// pelo nome JSON (ex.: {"cpf": "CPF inválido"}).
func ValidationError(fields map[string]string) *Error {
	return &Error{Status: http.StatusUnprocessableEntity, Code: "validation_error", Message: "Dados inválidos", Fields: fields}
}
