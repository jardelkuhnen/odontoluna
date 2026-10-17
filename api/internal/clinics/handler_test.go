//go:build integration

package clinics_test

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jardelkuhnen/odontoluna/api/internal/platform/logging"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/mail"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/testutil"
	"github.com/jardelkuhnen/odontoluna/api/internal/server"
)

type clinic struct {
	ID             string  `json:"id"`
	LegalName      *string `json:"legal_name"`
	TradeName      string  `json:"trade_name"`
	DocumentType   string  `json:"document_type"`
	Document       string  `json:"document"`
	CROResponsible *string `json:"cro_responsible"`
	Email          *string `json:"email"`
	Phone          *string `json:"phone"`
	ZipCode        *string `json:"zip_code"`
	Street         *string `json:"street"`
	Number         *string `json:"number"`
	Complement     *string `json:"complement"`
	District       *string `json:"district"`
	City           *string `json:"city"`
	State          *string `json:"state"`
	Timezone       string  `json:"timezone"`
	CreatedAt      string  `json:"created_at"`
	UpdatedAt      string  `json:"updated_at"`
}

type api struct {
	t     *testing.T
	h     http.Handler
	token string
}

func newAPI(t *testing.T, env testutil.Clinics) api {
	return api{t: t, h: server.New(testutil.Config(), logging.New(io.Discard), env.Pool, &mail.FakeSender{}), token: env.A.Admin.Token}
}

func (a api) as(u testutil.User) api { a.token = u.Token; return a }

func (a api) do(method, body string) *httptest.ResponseRecorder {
	a.t.Helper()
	req := httptest.NewRequest(method, "/api/v1/clinic", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+a.token)
	w := httptest.NewRecorder()
	a.h.ServeHTTP(w, req)
	return w
}

func decode[T any](t *testing.T, w *httptest.ResponseRecorder) T {
	t.Helper()
	var env struct{ Data T }
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &env), w.Body.String())
	return env.Data
}

func (a api) get() clinic {
	a.t.Helper()
	w := a.do("GET", "")
	require.Equal(a.t, http.StatusOK, w.Code, w.Body.String())
	return decode[clinic](a.t, w)
}

func errorBody(t *testing.T, w *httptest.ResponseRecorder) (string, map[string]string) {
	t.Helper()
	var env struct {
		Error struct {
			Code   string
			Fields map[string]string
		}
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &env), w.Body.String())
	return env.Error.Code, env.Error.Fields
}

const fullBody = `{
	"legal_name": "Clínica Sorriso Ltda", "trade_name": " Sorriso ",
	"document_type": "cnpj", "document": "12.abc.345/01de-35",
	"cro_responsible": "CRO-SP 12345", "email": "Contato@Sorriso.com",
	"phone": "(11) 98765-4321", "zip_code": "01310-100", "street": "Av. Paulista",
	"number": "1000", "complement": "", "district": "Bela Vista", "city": "São Paulo",
	"state": "sp", "timezone": "America/Sao_Paulo"
}`

func TestGetAndUpdate(t *testing.T) {
	t.Parallel()
	env := testutil.TwoClinics(t)
	a := newAPI(t, env)

	got := a.get()
	assert.Equal(t, env.A.Clinic.ID.String(), got.ID)
	assert.Equal(t, env.A.Clinic.TradeName, got.TradeName)
	assert.Equal(t, "cnpj", got.DocumentType)
	assert.Equal(t, env.A.Clinic.Document, got.Document)
	assert.Nil(t, got.City, "campo não preenchido no cadastro vem null")
	assert.Equal(t, "America/Sao_Paulo", got.Timezone)

	w := a.do("PUT", fullBody)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	updated := decode[clinic](t, w)
	assert.Equal(t, clinic{
		ID: got.ID, LegalName: ptr("Clínica Sorriso Ltda"), TradeName: "Sorriso",
		DocumentType: "cnpj", Document: "12ABC34501DE35", CROResponsible: ptr("CRO-SP 12345"),
		Email: ptr("contato@sorriso.com"), Phone: ptr("5511987654321"), ZipCode: ptr("01310100"),
		Street: ptr("Av. Paulista"), Number: ptr("1000"), Complement: nil, District: ptr("Bela Vista"),
		City: ptr("São Paulo"), State: ptr("SP"), Timezone: "America/Sao_Paulo",
		CreatedAt: got.CreatedAt, UpdatedAt: updated.UpdatedAt,
	}, updated)
	assert.Equal(t, updated, a.get(), "GET devolve o que foi gravado")

	// PUT substitui tudo: campo omitido vira null.
	w = a.do("PUT", `{"trade_name":"Sorriso","document_type":"cpf","document":"529.982.247-25","timezone":"America/Manaus"}`)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	cleared := decode[clinic](t, w)
	assert.Equal(t, "cpf", cleared.DocumentType)
	assert.Equal(t, "52998224725", cleared.Document)
	assert.Nil(t, cleared.City)
	assert.Nil(t, cleared.Email)
	assert.Equal(t, "America/Manaus", cleared.Timezone)

	// Campo opcional vazio ou só com espaços vira null em vez de 422: o
	// formulário pode mandar o objeto inteiro com campos em branco.
	w = a.do("PUT", `{"trade_name":"Sorriso","document_type":"cpf","document":"52998224725","timezone":"America/Manaus",
		"legal_name":"","cro_responsible":" ","email":"","phone":"  ","zip_code":"","street":" ","number":"",
		"complement":"","district":"","city":" ","state":""}`)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	blank := decode[clinic](t, w)
	assert.Equal(t, clinic{
		ID: got.ID, TradeName: "Sorriso", DocumentType: "cpf", Document: "52998224725",
		Timezone: "America/Manaus", CreatedAt: got.CreatedAt, UpdatedAt: blank.UpdatedAt,
	}, blank)
}

func TestValidation(t *testing.T) {
	t.Parallel()
	env := testutil.TwoClinics(t)
	a := newAPI(t, env)
	before := a.get()
	base := `"trade_name":"X","document_type":"cnpj","document":"11.222.333/0001-81","timezone":"America/Sao_Paulo"`
	tests := []struct {
		name, body, field, message string
	}{
		{"sem nome fantasia", `{"document_type":"cnpj","document":"11222333000181","timezone":"America/Sao_Paulo"}`, "trade_name", "Campo obrigatório"},
		{"nome fantasia em branco", `{"trade_name":"  ","document_type":"cnpj","document":"11222333000181","timezone":"America/Sao_Paulo"}`, "trade_name", "Campo obrigatório"},
		{"nome fantasia longo", `{"trade_name":"` + strings.Repeat("a", 201) + `","document_type":"cnpj","document":"11222333000181","timezone":"America/Sao_Paulo"}`, "trade_name", "Deve ter no máximo 200 caracteres"},
		{"tipo de documento inválido", `{"trade_name":"X","document_type":"rg","document":"123","timezone":"America/Sao_Paulo"}`, "document_type", "Opção inválida"},
		{"sem documento", `{"trade_name":"X","document_type":"cnpj","timezone":"America/Sao_Paulo"}`, "document", "Campo obrigatório"},
		{"CNPJ inválido", `{"trade_name":"X","document_type":"cnpj","document":"11.222.333/0001-82","timezone":"America/Sao_Paulo"}`, "document", "CNPJ inválido"},
		{"CPF inválido", `{"trade_name":"X","document_type":"cpf","document":"529.982.247-26","timezone":"America/Sao_Paulo"}`, "document", "CPF inválido"},
		{"CPF com tipo CNPJ", `{"trade_name":"X","document_type":"cnpj","document":"529.982.247-25","timezone":"America/Sao_Paulo"}`, "document", "CNPJ inválido"},
		{"CEP inválido", `{` + base + `,"zip_code":"1234-567"}`, "zip_code", "CEP inválido"},
		{"UF inválida", `{` + base + `,"state":"XX"}`, "state", "UF inválida"},
		{"telefone inválido", `{` + base + `,"phone":"(00) 1234-5678"}`, "phone", "Telefone inválido"},
		{"e-mail inválido", `{` + base + `,"email":"contato"}`, "email", "E-mail inválido"},
		{"CEP longo", `{` + base + `,"zip_code":"` + strings.Repeat("1", 21) + `"}`, "zip_code", "Deve ter no máximo 20 caracteres"},
		{"sem fuso", `{"trade_name":"X","document_type":"cnpj","document":"11222333000181"}`, "timezone", "Campo obrigatório"},
		{"fuso fora do Brasil", `{"trade_name":"X","document_type":"cnpj","document":"11222333000181","timezone":"Europe/Madrid"}`, "timezone", "Fuso horário inválido"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := a.do("PUT", tt.body)
			assert.Equal(t, http.StatusUnprocessableEntity, w.Code, w.Body.String())
			code, fields := errorBody(t, w)
			assert.Equal(t, "validation_error", code)
			assert.Equal(t, tt.message, fields[tt.field], "fields: %v", fields)
		})
	}
	assert.Equal(t, http.StatusBadRequest, a.do("PUT", `{"trade_name":`).Code, "JSON malformado")
	assert.Equal(t, before, a.get(), "nada mudou")
}

// Leitura para todos; alteração só admin (AGENTS.md §7).
func TestRoles(t *testing.T) {
	t.Parallel()
	env := testutil.TwoClinics(t)
	a := newAPI(t, env)
	before := a.get()

	for _, u := range []testutil.User{env.A.Dentist, env.A.Reception} {
		other := a.as(u)
		assert.Equal(t, before, other.get(), u.Role)
		w := other.do("PUT", fullBody)
		assert.Equal(t, http.StatusForbidden, w.Code, u.Role)
	}
	assert.Equal(t, before, a.get(), "nada mudou")

	a.token = ""
	assert.Equal(t, http.StatusUnauthorized, a.do("GET", "").Code)
	assert.Equal(t, http.StatusUnauthorized, a.do("PUT", fullBody).Code)
}

// Isolamento (AGENTS.md §6): cada clínica só lê e altera a própria; o
// clinic_id vem do token, nunca do corpo.
func TestIsolation(t *testing.T) {
	t.Parallel()
	env := testutil.TwoClinics(t)
	a := newAPI(t, env)
	b := a.as(env.B.Admin)
	beforeA := a.get()

	gotB := b.get()
	assert.Equal(t, env.B.Clinic.ID.String(), gotB.ID)
	assert.Equal(t, env.B.Clinic.TradeName, gotB.TradeName)

	body := `{"id":"` + env.A.Clinic.ID.String() + `","trade_name":"Invasor","document_type":"cnpj","document":"11222333000181","timezone":"America/Sao_Paulo"}`
	w := b.do("PUT", body)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	assert.Equal(t, env.B.Clinic.ID.String(), decode[clinic](t, w).ID, "id do corpo é ignorado")
	assert.Equal(t, "Invasor", b.get().TradeName)

	assert.Equal(t, beforeA, a.get(), "nada mudou na A")
}
