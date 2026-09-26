package httpx

import (
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-playground/validator/v10"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type address struct {
	City string `json:"city" validate:"required"`
}

type bindRequest struct {
	Name     string   `json:"name" validate:"required,min=2,max=5"`
	Email    string   `json:"email" validate:"omitempty,email"`
	Status   string   `json:"status" validate:"omitempty,oneof=active archived"`
	Code     string   `json:"code" validate:"omitempty,len=3"`
	Age      int      `json:"age" validate:"gte=0,lte=150"`
	Score    int      `json:"score" validate:"omitempty,gt=0,lt=10"`
	Tags     []string `json:"tags" validate:"max=2"`
	ID       string   `json:"id" validate:"omitempty,uuid"`
	Site     string   `json:"site" validate:"omitempty,url"`
	Birth    string   `json:"birth" validate:"omitempty,datetime=2006-01-02"`
	Hex      string   `json:"hex" validate:"omitempty,hexadecimal"`
	Address  address  `json:"address"`
	Internal string   `json:"-" validate:"omitempty,min=3"`
	NoTag    string   `validate:"omitempty,min=3"`
	CPF      string   `json:"cpf" validate:"omitempty,cpf"`
	CNPJ     string   `json:"cnpj" validate:"omitempty,cnpj"`
	CEP      string   `json:"cep" validate:"omitempty,cep"`
	UF       string   `json:"uf" validate:"omitempty,uf"`
	Phone    string   `json:"phone" validate:"omitempty,phone"`
	Color    string   `json:"color" validate:"omitempty,hexcolor"`
}

func bind(t *testing.T, body string) (bindRequest, error) {
	t.Helper()
	var req bindRequest
	err := Bind(httptest.NewRequest("POST", "/x", strings.NewReader(body)), &req)
	return req, err
}

func TestBindValid(t *testing.T) {
	t.Parallel()
	req, err := bind(t, `{"name":"Ana","email":"ana@x.com","age":30,"address":{"city":"SP"},"extra":1}`)

	require.NoError(t, err)
	assert.Equal(t, "Ana", req.Name)
	assert.Equal(t, 30, req.Age)
	assert.Equal(t, "SP", req.Address.City)
}

// As tags brasileiras aceitam o valor com ou sem máscara.
func TestBindBrazilianTagsAcceptMasks(t *testing.T) {
	t.Parallel()
	req, err := bind(t, `{"name":"Ana","address":{"city":"SP"},"cpf":"529.982.247-25",`+
		`"cnpj":"12.ABC.345/01DE-35","cep":"01310-100","uf":"sp","phone":"(11) 98765-4321"}`)

	require.NoError(t, err)
	assert.Equal(t, "529.982.247-25", req.CPF, "Bind não altera o valor; o service normaliza")
}

func TestBindMalformed(t *testing.T) {
	t.Parallel()
	tests := []struct{ name, body string }{
		{"vazio", ""},
		{"json inválido", `{"name":`},
		{"tipo errado", `{"name":"Ana","age":"trinta","address":{"city":"SP"}}`},
		{"dois objetos", `{"name":"Ana","address":{"city":"SP"}} {}`},
		{"acima de 1 MiB", `{"name":"` + strings.Repeat("a", maxBodyBytes) + `"}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			_, err := bind(t, tt.body)

			assert.ErrorIs(t, err, ErrBadRequest)
		})
	}
}

func TestBindValidationMessages(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, body, field, want string
	}{
		{"obrigatório", `{}`, "name", "Campo obrigatório"},
		{"texto curto", `{"name":"A"}`, "name", "Deve ter no mínimo 2 caracteres"},
		{"texto longo", `{"name":"Anabela"}`, "name", "Deve ter no máximo 5 caracteres"},
		{"tamanho exato", `{"code":"AB"}`, "code", "Deve ter exatamente 3 caracteres"},
		{"e-mail", `{"email":"x"}`, "email", "E-mail inválido"},
		{"opção", `{"status":"x"}`, "status", "Opção inválida"},
		{"número mínimo", `{"age":-1}`, "age", "Deve ser no mínimo 0"},
		{"número máximo", `{"age":151}`, "age", "Deve ser no máximo 150"},
		{"maior que", `{"score":-1}`, "score", "Deve ser maior que 0"},
		{"menor que", `{"score":10}`, "score", "Deve ser menor que 10"},
		{"lista longa", `{"tags":["a","b","c"]}`, "tags", "Deve ter no máximo 2 itens"},
		{"uuid", `{"id":"x"}`, "id", "Identificador inválido"},
		{"url", `{"site":"x"}`, "site", "URL inválida"},
		{"data", `{"birth":"31/12/2000"}`, "birth", "Data inválida"},
		{"tag sem mensagem própria", `{"hex":"xyz"}`, "hex", "Valor inválido"},
		{"campo aninhado", `{}`, "address.city", "Campo obrigatório"},
		{"cpf", `{"cpf":"111.111.111-11"}`, "cpf", "CPF inválido"},
		{"cnpj", `{"cnpj":"11.222.333/0001-82"}`, "cnpj", "CNPJ inválido"},
		{"cep", `{"cep":"0131-100"}`, "cep", "CEP inválido"},
		{"uf", `{"uf":"XX"}`, "uf", "UF inválida"},
		{"telefone", `{"phone":"(20) 98765-4321"}`, "phone", "Telefone inválido"},
		{"cor", `{"color":"azul"}`, "color", "Cor inválida"},
		{"campo sem nome json usa o nome Go", `{"NoTag":"a"}`, "NoTag", "Deve ter no mínimo 3 caracteres"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			_, err := bind(t, tt.body)

			var e *Error
			require.ErrorAs(t, err, &e)
			assert.Equal(t, 422, e.Status)
			assert.Equal(t, "validation_error", e.Code)
			assert.Equal(t, tt.want, e.Fields[tt.field], "fields: %v", e.Fields)
		})
	}
}

func TestBindNonStruct(t *testing.T) {
	t.Parallel()
	var n int
	err := Bind(httptest.NewRequest("POST", "/x", strings.NewReader("1")), &n)

	require.Error(t, err)
	var e *Error
	assert.NotErrorAs(t, err, &e, "erro de programação não pode virar resposta 4xx")
}

// Não paralelo: RegisterValidation altera o validador do pacote e só é
// chamado na inicialização.
func TestRegisterValidation(t *testing.T) {
	RegisterValidation("even_len", func(fl validator.FieldLevel) bool {
		return len(fl.Field().String())%2 == 0
	}, "Tamanho deve ser par")

	type req struct {
		V string `json:"v" validate:"even_len"`
	}
	var r req
	err := Bind(httptest.NewRequest("POST", "/x", strings.NewReader(`{"v":"abc"}`)), &r)

	var e *Error
	require.ErrorAs(t, err, &e)
	assert.Equal(t, map[string]string{"v": "Tamanho deve ser par"}, e.Fields)

	assert.Panics(t, func() { RegisterValidation("", nil, "") })
}
