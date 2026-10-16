//go:build integration

package patients_test

import (
	"encoding/json"
	"fmt"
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

type patient struct {
	ID         string  `json:"id"`
	FullName   string  `json:"full_name"`
	SocialName *string `json:"social_name"`
	CPF        *string `json:"cpf"`
	BirthDate  *string `json:"birth_date"`
	Sex        *string `json:"sex"`
	Phone      *string `json:"phone"`
	WhatsApp   *string `json:"whatsapp"`
	Email      *string `json:"email"`
	ZipCode    *string `json:"zip_code"`
	City       *string `json:"city"`
	State      *string `json:"state"`
	ArchivedAt *string `json:"archived_at"`
	CreatedAt  string  `json:"created_at"`
}

type list struct {
	Data []patient
	Meta struct {
		Page     int   `json:"page"`
		PageSize int   `json:"page_size"`
		Total    int64 `json:"total"`
	}
}

type api struct {
	t     *testing.T
	h     http.Handler
	token string
}

func newAPI(t *testing.T, env testutil.Clinics, u testutil.User) api {
	return api{t: t, h: server.New(testutil.Config(), logging.New(io.Discard), env.Pool, &mail.FakeSender{}), token: u.Token}
}

func (a api) as(u testutil.User) api { a.token = u.Token; return a }

func (a api) do(method, path, body string) *httptest.ResponseRecorder {
	a.t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if a.token != "" {
		req.Header.Set("Authorization", "Bearer "+a.token)
	}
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

func (a api) create(body string) patient {
	a.t.Helper()
	w := a.do("POST", "/api/v1/patients", body)
	require.Equal(a.t, http.StatusCreated, w.Code, w.Body.String())
	return decode[patient](a.t, w)
}

func (a api) list(query string) list {
	a.t.Helper()
	w := a.do("GET", "/api/v1/patients"+query, "")
	require.Equal(a.t, http.StatusOK, w.Code, w.Body.String())
	var l list
	require.NoError(a.t, json.Unmarshal(w.Body.Bytes(), &l))
	return l
}

func names(ps []patient) []string {
	out := make([]string, len(ps))
	for i, p := range ps {
		out[i] = p.FullName
	}
	return out
}

func errorBody(t *testing.T, w *httptest.ResponseRecorder) (code string, fields map[string]string) {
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

func TestCreateAndGet(t *testing.T) {
	t.Parallel()
	env := testutil.TwoClinics(t)
	a := newAPI(t, env, env.A.Reception)

	created := a.create(`{"full_name":" Maria da Silva ","social_name":"Mari","cpf":"529.982.247-25",
		"birth_date":"1990-05-17","sex":"female","phone":"(11) 98765-4321","whatsapp":"+55 11 98765-4321",
		"email":"Maria@Example.com","zip_code":"01310-100","city":"São Paulo","state":"sp"}`)

	assert.Equal(t, "Maria da Silva", created.FullName)
	assert.Equal(t, "Mari", *created.SocialName)
	assert.Equal(t, "52998224725", *created.CPF)
	assert.Equal(t, "1990-05-17", *created.BirthDate)
	assert.Equal(t, "female", *created.Sex)
	assert.Equal(t, "5511987654321", *created.Phone)
	assert.Equal(t, "5511987654321", *created.WhatsApp)
	assert.Equal(t, "maria@example.com", *created.Email)
	assert.Equal(t, "01310100", *created.ZipCode)
	assert.Equal(t, "SP", *created.State)
	assert.Nil(t, created.ArchivedAt)
	assert.True(t, strings.HasSuffix(created.CreatedAt, "Z"), "instante em UTC: %s", created.CreatedAt)

	w := a.do("GET", "/api/v1/patients/"+created.ID, "")
	require.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, created, decode[patient](t, w))
}

func TestCreateMinimal(t *testing.T) {
	t.Parallel()
	env := testutil.TwoClinics(t)
	p := newAPI(t, env, env.A.Dentist).create(`{"full_name":"Ana"}`)

	assert.Equal(t, "Ana", p.FullName)
	assert.Nil(t, p.CPF)
	assert.Nil(t, p.Phone)
	assert.Nil(t, p.BirthDate)
}

func TestCreateValidation(t *testing.T) {
	t.Parallel()
	env := testutil.TwoClinics(t)
	a := newAPI(t, env, env.A.Admin)
	tests := []struct {
		name, body, field, message string
	}{
		{"sem nome", `{}`, "full_name", "Campo obrigatório"},
		{"nome em branco", `{"full_name":"   "}`, "full_name", "Campo obrigatório"},
		{"cpf inválido", `{"full_name":"Ana","cpf":"111.111.111-11"}`, "cpf", "CPF inválido"},
		{"telefone inválido", `{"full_name":"Ana","phone":"123"}`, "phone", "Telefone inválido"},
		{"whatsapp inválido", `{"full_name":"Ana","whatsapp":"(20) 98765-4321"}`, "whatsapp", "Telefone inválido"},
		{"e-mail inválido", `{"full_name":"Ana","email":"x"}`, "email", "E-mail inválido"},
		{"data em outro formato", `{"full_name":"Ana","birth_date":"17/05/1990"}`, "birth_date", "Data inválida"},
		{"nascimento no futuro", `{"full_name":"Ana","birth_date":"2999-01-01"}`, "birth_date", "Data de nascimento inválida"},
		{"sexo fora da lista", `{"full_name":"Ana","sex":"x"}`, "sex", "Opção inválida"},
		{"cep inválido", `{"full_name":"Ana","zip_code":"123"}`, "zip_code", "CEP inválido"},
		{"uf inválida", `{"full_name":"Ana","state":"XX"}`, "state", "UF inválida"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := a.do("POST", "/api/v1/patients", tt.body)
			assert.Equal(t, http.StatusUnprocessableEntity, w.Code, w.Body.String())
			code, fields := errorBody(t, w)
			assert.Equal(t, "validation_error", code)
			assert.Equal(t, tt.message, fields[tt.field], "fields: %v", fields)
		})
	}
}

func TestDuplicateCPF(t *testing.T) {
	t.Parallel()
	env := testutil.TwoClinics(t)
	a := newAPI(t, env, env.A.Admin)
	first := a.create(`{"full_name":"Ana","cpf":"52998224725"}`)

	w := a.do("POST", "/api/v1/patients", `{"full_name":"Outra Ana","cpf":"529.982.247-25"}`)
	assert.Equal(t, http.StatusConflict, w.Code, "mesmo CPF com máscara")
	code, _ := errorBody(t, w)
	assert.Equal(t, "conflict", code)

	other := a.create(`{"full_name":"Bia"}`)
	w = a.do("PUT", "/api/v1/patients/"+other.ID, `{"full_name":"Bia","cpf":"529.982.247-25"}`)
	assert.Equal(t, http.StatusConflict, w.Code, "no update também")

	w = a.do("POST", "/api/v1/patients/"+first.ID+"/archive", "")
	require.Equal(t, http.StatusOK, w.Code)
	w = a.do("POST", "/api/v1/patients", `{"full_name":"Outra Ana","cpf":"52998224725"}`)
	assert.Equal(t, http.StatusConflict, w.Code, "paciente arquivado continua com o CPF")

	b := a.as(env.B.Admin).create(`{"full_name":"Ana na clínica B","cpf":"52998224725"}`)
	assert.Equal(t, "52998224725", *b.CPF, "o mesmo CPF em outra clínica é permitido")
}

func TestUpdate(t *testing.T) {
	t.Parallel()
	env := testutil.TwoClinics(t)
	a := newAPI(t, env, env.A.Dentist)
	p := a.create(`{"full_name":"Ana","phone":"11987654321","city":"Santos"}`)

	w := a.do("PUT", "/api/v1/patients/"+p.ID, `{"full_name":"Ana Souza","cpf":"52998224725"}`)

	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	got := decode[patient](t, w)
	assert.Equal(t, "Ana Souza", got.FullName)
	assert.Equal(t, "52998224725", *got.CPF)
	assert.Nil(t, got.Phone, "PUT substitui todos os campos")
	assert.Nil(t, got.City)

	w = a.do("PUT", "/api/v1/patients/"+p.ID, `{"full_name":""}`)
	assert.Equal(t, http.StatusUnprocessableEntity, w.Code)
}

func TestArchive(t *testing.T) {
	t.Parallel()
	env := testutil.TwoClinics(t)
	a := newAPI(t, env, env.A.Reception)
	ana := a.create(`{"full_name":"Ana"}`)
	a.create(`{"full_name":"Bia"}`)

	w := a.do("POST", "/api/v1/patients/"+ana.ID+"/archive", "")
	require.Equal(t, http.StatusOK, w.Code)
	archived := decode[patient](t, w)
	require.NotNil(t, archived.ArchivedAt)

	again := decode[patient](t, a.do("POST", "/api/v1/patients/"+ana.ID+"/archive", ""))
	assert.Equal(t, *archived.ArchivedAt, *again.ArchivedAt, "arquivar de novo mantém a data")

	assert.Equal(t, []string{"Bia"}, names(a.list("").Data), "a lista padrão esconde arquivados")
	assert.Equal(t, []string{"Ana"}, names(a.list("?archived=true").Data))
	assert.Equal(t, http.StatusOK, a.do("GET", "/api/v1/patients/"+ana.ID, "").Code, "arquivado continua acessível pelo id")

	w = a.do("POST", "/api/v1/patients/"+ana.ID+"/unarchive", "")
	require.Equal(t, http.StatusOK, w.Code)
	assert.Nil(t, decode[patient](t, w).ArchivedAt)
	assert.Equal(t, []string{"Ana", "Bia"}, names(a.list("").Data))

	w = a.do("GET", "/api/v1/patients?archived=talvez", "")
	assert.Equal(t, http.StatusUnprocessableEntity, w.Code)
}

func TestSearch(t *testing.T) {
	t.Parallel()
	env := testutil.TwoClinics(t)
	a := newAPI(t, env, env.A.Admin)
	a.create(`{"full_name":"João Conceição","cpf":"529.982.247-25"}`)
	a.create(`{"full_name":"Maria da Silva","phone":"(11) 98765-4321"}`)
	a.create(`{"full_name":"Pedro Álvares","social_name":"Pietra Álvares","whatsapp":"(21) 99888-7766"}`)
	a.create(`{"full_name":"100% Sorriso"}`)

	tests := []struct {
		q    string
		want []string
	}{
		{"joao", []string{"João Conceição"}},
		{"JOÃO", []string{"João Conceição"}},
		{"conceicao", []string{"João Conceição"}},
		{"maria silva", []string{"Maria da Silva"}},
		{"silva maria", []string{}}, // termos na ordem
		{"pietra", []string{"Pedro Álvares"}},
		{"alvares", []string{"Pedro Álvares"}},
		{"529.982.247-25", []string{"João Conceição"}},
		{"52998224725", []string{"João Conceição"}},
		{"529982", []string{"João Conceição"}},
		{"(11) 98765-4321", []string{"Maria da Silva"}},
		{"98765", []string{"Maria da Silva"}},
		{"99888-7766", []string{"Pedro Álvares"}},
		{"100%", []string{"100% Sorriso"}},
		{"%", []string{"100% Sorriso"}}, // % é literal, não curinga
		{"ninguém", []string{}},
	}
	for _, tt := range tests {
		t.Run(tt.q, func(t *testing.T) {
			l := a.list("?q=" + urlEscape(tt.q))
			assert.Equal(t, tt.want, names(l.Data))
			assert.Equal(t, int64(len(tt.want)), l.Meta.Total)
		})
	}
}

func urlEscape(s string) string {
	r := strings.NewReplacer("%", "%25", " ", "%20", "(", "%28", ")", "%29")
	return r.Replace(s)
}

func TestListPagination(t *testing.T) {
	t.Parallel()
	env := testutil.TwoClinics(t)
	a := newAPI(t, env, env.A.Admin)
	for _, n := range []string{"Érica", "Bruno", "Ana", "Carla", "Davi"} {
		a.create(fmt.Sprintf(`{"full_name":%q}`, n))
	}

	first := a.list("?page=1&page_size=2")
	assert.Equal(t, []string{"Ana", "Bruno"}, names(first.Data))
	assert.Equal(t, 1, first.Meta.Page)
	assert.Equal(t, 2, first.Meta.PageSize)
	assert.Equal(t, int64(5), first.Meta.Total)

	assert.Equal(t, []string{"Carla", "Davi"}, names(a.list("?page=2&page_size=2").Data))
	assert.Equal(t, []string{"Érica"}, names(a.list("?page=3&page_size=2").Data), "ordem sem acento: Érica depois de Davi")
	assert.Empty(t, a.list("?page=4&page_size=2").Data)

	w := a.do("GET", "/api/v1/patients?page_size=101", "")
	assert.Equal(t, http.StatusUnprocessableEntity, w.Code)
}

func TestListEmptyIsArray(t *testing.T) {
	t.Parallel()
	env := testutil.TwoClinics(t)
	w := newAPI(t, env, env.A.Admin).do("GET", "/api/v1/patients", "")

	require.Equal(t, http.StatusOK, w.Code)
	assert.JSONEq(t, `{"data":[],"meta":{"page":1,"page_size":20,"total":0}}`, w.Body.String())
}

// Isolamento (AGENTS.md §6): a clínica B não lê, altera, arquiva nem lista
// pacientes da A.
func TestIsolation(t *testing.T) {
	t.Parallel()
	env := testutil.TwoClinics(t)
	a := newAPI(t, env, env.A.Admin)
	p := a.create(`{"full_name":"Paciente da A","cpf":"52998224725","phone":"11987654321"}`)
	b := a.as(env.B.Admin)

	for _, tt := range []struct{ method, path, body string }{
		{"GET", "/api/v1/patients/" + p.ID, ""},
		{"PUT", "/api/v1/patients/" + p.ID, `{"full_name":"Invasor"}`},
		{"POST", "/api/v1/patients/" + p.ID + "/archive", ""},
		{"POST", "/api/v1/patients/" + p.ID + "/unarchive", ""},
	} {
		w := b.do(tt.method, tt.path, tt.body)
		assert.Equal(t, http.StatusNotFound, w.Code, "%s %s", tt.method, tt.path)
	}
	assert.Empty(t, b.list("").Data)
	assert.Empty(t, b.list("?q=paciente").Data)
	assert.Empty(t, b.list("?q=52998224725").Data)
	assert.Empty(t, b.list("?archived=true").Data)

	got := decode[patient](t, a.do("GET", "/api/v1/patients/"+p.ID, ""))
	assert.Equal(t, "Paciente da A", got.FullName, "nada mudou")
	assert.Nil(t, got.ArchivedAt)
}

func TestAllRolesAndAuth(t *testing.T) {
	t.Parallel()
	env := testutil.TwoClinics(t)
	a := newAPI(t, env, env.A.Admin)
	for _, u := range []testutil.User{env.A.Admin, env.A.Dentist, env.A.Reception} {
		p := a.as(u).create(`{"full_name":"Ana"}`)
		assert.Equal(t, http.StatusOK, a.as(u).do("GET", "/api/v1/patients/"+p.ID, "").Code, u.Role)
	}

	assert.Equal(t, http.StatusUnauthorized, a.as(testutil.User{}).do("GET", "/api/v1/patients", "").Code)
	assert.Equal(t, http.StatusNotFound, a.do("GET", "/api/v1/patients/nao-e-uuid", "").Code)
	assert.Equal(t, http.StatusNotFound, a.do("GET", "/api/v1/patients/"+env.A.Admin.ID.String(), "").Code)
}
