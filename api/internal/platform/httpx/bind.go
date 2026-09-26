package httpx

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"reflect"
	"strings"

	"github.com/go-playground/validator/v10"

	"github.com/jardelkuhnen/odontoluna/api/internal/platform/br"
)

const maxBodyBytes = 1 << 20

var validate = newValidator()

// messages traz a mensagem pt-BR das tags sem parâmetro de tamanho.
var messages = map[string]string{
	"required": "Campo obrigatório",
	"email":    "E-mail inválido",
	"uuid":     "Identificador inválido",
	"oneof":    "Opção inválida",
	"url":      "URL inválida",
	"datetime": "Data inválida",
	"hexcolor": "Cor inválida",
	"cpf":      "CPF inválido",
	"cnpj":     "CNPJ inválido",
	"cep":      "CEP inválido",
	"uf":       "UF inválida",
	"phone":    "Telefone inválido",
}

// brTags valida o valor como digitado (com ou sem máscara); o service
// guarda a forma normalizada com a mesma função de br.
var brTags = map[string]func(string) (string, bool){
	"cpf":   br.NormalizeCPF,
	"cnpj":  br.NormalizeCNPJ,
	"cep":   br.NormalizeCEP,
	"uf":    br.NormalizeUF,
	"phone": br.NormalizePhone,
}

func newValidator() *validator.Validate {
	v := validator.New(validator.WithRequiredStructEnabled())
	// Campos do erro com o nome JSON, que é o que o cliente conhece.
	v.RegisterTagNameFunc(func(f reflect.StructField) string {
		name, _, _ := strings.Cut(f.Tag.Get("json"), ",")
		if name == "-" {
			return ""
		}
		return name
	})
	for tag, normalize := range brTags {
		if err := v.RegisterValidation(tag, func(fl validator.FieldLevel) bool {
			_, ok := normalize(fl.Field().String())
			return ok
		}); err != nil {
			panic(err)
		}
	}
	return v
}

// RegisterValidation adiciona uma tag de validação com sua mensagem pt-BR.
// As tags brasileiras (cpf, cnpj, cep, uf, phone) já vêm registradas.
// Chamar só na inicialização, antes de atender requisições.
func RegisterValidation(tag string, fn validator.Func, message string) {
	if err := validate.RegisterValidation(tag, fn); err != nil {
		panic(fmt.Sprintf("httpx: register validation %q: %v", tag, err))
	}
	messages[tag] = message
}

// Bind lê o corpo JSON em dst (ponteiro para struct) e valida as tags
// `validate`. JSON malformado, vazio ou acima de 1 MiB vira ErrBadRequest
// (400); regra de validação quebrada vira ValidationError (422).
func Bind(r *http.Request, dst any) error {
	dec := json.NewDecoder(http.MaxBytesReader(nil, r.Body, maxBodyBytes))
	if err := dec.Decode(dst); err != nil {
		return ErrBadRequest
	}
	if err := dec.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return ErrBadRequest
	}

	err := validate.Struct(dst)
	var verrs validator.ValidationErrors
	if !errors.As(err, &verrs) {
		return err // nil, ou dst que não é struct (erro de programação: 500)
	}
	fields := make(map[string]string, len(verrs))
	for _, fe := range verrs {
		fields[fieldPath(fe)] = message(fe)
	}
	return ValidationError(fields)
}

// fieldPath tira o nome da struct raiz: "Req.clinic.trade_name" → "clinic.trade_name".
func fieldPath(fe validator.FieldError) string {
	_, path, _ := strings.Cut(fe.Namespace(), ".")
	return path
}

func message(fe validator.FieldError) string {
	if m, ok := messages[fe.Tag()]; ok {
		return m
	}
	switch fe.Tag() {
	case "min", "gte":
		return sized(fe, "no mínimo")
	case "max", "lte":
		return sized(fe, "no máximo")
	case "len":
		return sized(fe, "exatamente")
	case "gt":
		return "Deve ser maior que " + fe.Param()
	case "lt":
		return "Deve ser menor que " + fe.Param()
	}
	return "Valor inválido"
}

// sized monta a mensagem de tamanho conforme o tipo do campo:
// texto em caracteres, lista em itens, número pelo valor.
func sized(fe validator.FieldError, bound string) string {
	switch fe.Kind() {
	case reflect.String:
		return fmt.Sprintf("Deve ter %s %s caracteres", bound, fe.Param())
	case reflect.Slice, reflect.Array, reflect.Map:
		return fmt.Sprintf("Deve ter %s %s itens", bound, fe.Param())
	}
	return fmt.Sprintf("Deve ser %s %s", bound, fe.Param())
}
