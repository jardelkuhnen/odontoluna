//go:build integration

package procedures_test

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

type category struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Position int32  `json:"position"`
}

type procedure struct {
	ID              string  `json:"id"`
	CategoryID      string  `json:"category_id"`
	Code            *string `json:"code"`
	Name            string  `json:"name"`
	Description     *string `json:"description"`
	PriceCents      int64   `json:"price_cents"`
	DurationMinutes int32   `json:"duration_minutes"`
}

type meta struct {
	Page     int   `json:"page"`
	PageSize int   `json:"page_size"`
	Total    int64 `json:"total"`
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

func (a api) do(method, path, body string) *httptest.ResponseRecorder {
	a.t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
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

func (a api) createCategory(body string) category {
	a.t.Helper()
	w := a.do("POST", "/api/v1/procedure-categories", body)
	require.Equal(a.t, http.StatusCreated, w.Code, w.Body.String())
	return decode[category](a.t, w)
}

func (a api) categories() []string {
	a.t.Helper()
	w := a.do("GET", "/api/v1/procedure-categories", "")
	require.Equal(a.t, http.StatusOK, w.Code, w.Body.String())
	cs := decode[[]category](a.t, w)
	out := make([]string, len(cs))
	for i, c := range cs {
		out[i] = c.Name
	}
	return out
}

func (a api) create(body string) procedure {
	a.t.Helper()
	w := a.do("POST", "/api/v1/procedures", body)
	require.Equal(a.t, http.StatusCreated, w.Code, w.Body.String())
	return decode[procedure](a.t, w)
}

// list devolve os nomes da página e o meta.
func (a api) list(query string) ([]string, meta) {
	a.t.Helper()
	w := a.do("GET", "/api/v1/procedures"+query, "")
	require.Equal(a.t, http.StatusOK, w.Code, w.Body.String())
	var env struct {
		Data []procedure
		Meta meta
	}
	require.NoError(a.t, json.Unmarshal(w.Body.Bytes(), &env), w.Body.String())
	out := make([]string, len(env.Data))
	for i, p := range env.Data {
		out[i] = p.Name
	}
	return out, env.Meta
}

func (a api) names(query string) []string {
	a.t.Helper()
	n, _ := a.list(query)
	return n
}

func body(categoryID, name string, extra ...string) string {
	fields := []string{`"category_id":"` + categoryID + `"`, `"name":"` + name + `"`}
	has := func(k string) bool {
		for _, e := range extra {
			if strings.HasPrefix(e, `"`+k+`"`) {
				return true
			}
		}
		return false
	}
	if !has("price_cents") {
		fields = append(fields, `"price_cents":10000`)
	}
	if !has("duration_minutes") {
		fields = append(fields, `"duration_minutes":30`)
	}
	return "{" + strings.Join(append(fields, extra...), ",") + "}"
}

func TestCategoryCRUD(t *testing.T) {
	t.Parallel()
	env := testutil.TwoClinics(t)
	a := newAPI(t, env)

	assert.Empty(t, a.categories())
	endo := a.createCategory(`{"name":" Endodontia "}`)
	assert.Equal(t, "Endodontia", endo.Name)
	assert.Equal(t, int32(0), endo.Position)
	orto := a.createCategory(`{"name":"Ortodontia"}`)
	assert.Equal(t, int32(1), orto.Position, "sem posição, vai para o fim")
	dx := a.createCategory(`{"name":"Diagnóstico","position":0}`)
	assert.Equal(t, []string{"Diagnóstico", "Endodontia", "Ortodontia"}, a.categories(), "ordem: posição, depois nome")

	w := a.do("PUT", "/api/v1/procedure-categories/"+orto.ID, `{"name":"Ortodontia e alinhadores","position":0}`)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	assert.Equal(t, category{ID: orto.ID, Name: "Ortodontia e alinhadores", Position: 0}, decode[category](t, w))

	w = a.do("DELETE", "/api/v1/procedure-categories/"+dx.ID, "")
	assert.Equal(t, http.StatusNoContent, w.Code)
	assert.Empty(t, w.Body.String())
	assert.Equal(t, []string{"Endodontia", "Ortodontia e alinhadores"}, a.categories(), "arquivada some da lista")

	assert.Equal(t, http.StatusNotFound, a.do("DELETE", "/api/v1/procedure-categories/"+dx.ID, "").Code, "já arquivada")
	assert.Equal(t, http.StatusNotFound, a.do("PUT", "/api/v1/procedure-categories/"+dx.ID, `{"name":"x","position":0}`).Code)
	assert.Equal(t, http.StatusNotFound, a.do("PUT", "/api/v1/procedure-categories/nao-e-uuid", `{"name":"x","position":0}`).Code)
	assert.Equal(t, http.StatusNotFound, a.do("DELETE", "/api/v1/procedure-categories/nao-e-uuid", "").Code)

	// nome duplicado (sem diferenciar maiúsculas) é conflito; arquivada libera
	w = a.do("POST", "/api/v1/procedure-categories", `{"name":"ENDODONTIA"}`)
	assert.Equal(t, http.StatusConflict, w.Code)
	code, _ := errorBody(t, w)
	assert.Equal(t, "conflict", code)
	assert.Equal(t, http.StatusConflict, a.do("PUT", "/api/v1/procedure-categories/"+orto.ID, `{"name":"endodontia","position":0}`).Code)
	a.createCategory(`{"name":"Diagnóstico"}`)
	a.as(env.B.Admin).createCategory(`{"name":"Endodontia"}`) // outra clínica pode usar o nome
}

// Categoria com procedimento ativo não é arquivada (409); depois de
// arquivar os procedimentos, pode.
func TestCategoryInUse(t *testing.T) {
	t.Parallel()
	env := testutil.TwoClinics(t)
	a := newAPI(t, env)
	cat := a.createCategory(`{"name":"Cirurgia"}`)
	p := a.create(body(cat.ID, "Extração"))

	w := a.do("DELETE", "/api/v1/procedure-categories/"+cat.ID, "")
	assert.Equal(t, http.StatusConflict, w.Code, w.Body.String())
	assert.Equal(t, []string{"Cirurgia"}, a.categories())

	require.Equal(t, http.StatusNoContent, a.do("DELETE", "/api/v1/procedures/"+p.ID, "").Code)
	assert.Equal(t, http.StatusNoContent, a.do("DELETE", "/api/v1/procedure-categories/"+cat.ID, "").Code)
}

func TestProcedureCRUD(t *testing.T) {
	t.Parallel()
	env := testutil.TwoClinics(t)
	a := newAPI(t, env)
	dent := a.createCategory(`{"name":"Dentística","position":1}`)
	dx := a.createCategory(`{"name":"Diagnóstico","position":0}`)

	names, m := a.list("")
	assert.Empty(t, names)
	assert.Equal(t, meta{Page: 1, PageSize: 20, Total: 0}, m)

	resina := a.create(body(dent.ID, " Restauração em resina ",
		`"code":" rest-comp "`, `"description":"  Por face "`, `"price_cents":20000`, `"duration_minutes":45`))
	assert.Equal(t, procedure{
		ID: resina.ID, CategoryID: dent.ID, Code: ptr("REST-COMP"), Name: "Restauração em resina",
		Description: ptr("Por face"), PriceCents: 20000, DurationMinutes: 45,
	}, resina)
	gratis := a.create(body(dx.ID, "Avaliação", `"code":""`, `"price_cents":0`))
	assert.Nil(t, gratis.Code, "código vazio vira null")
	assert.Equal(t, int64(0), gratis.PriceCents, "preço zero é permitido")
	a.create(body(dent.ID, "Amálgama"))

	names, m = a.list("")
	assert.Equal(t, []string{"Avaliação", "Amálgama", "Restauração em resina"}, names, "ordem: posição da categoria, depois nome")
	assert.Equal(t, int64(3), m.Total)

	w := a.do("PUT", "/api/v1/procedures/"+gratis.ID, body(dent.ID, "Avaliação inicial", `"code":"dx-1"`, `"price_cents":15000`, `"duration_minutes":20`))
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	assert.Equal(t, procedure{
		ID: gratis.ID, CategoryID: dent.ID, Code: ptr("DX-1"), Name: "Avaliação inicial",
		PriceCents: 15000, DurationMinutes: 20,
	}, decode[procedure](t, w))

	w = a.do("DELETE", "/api/v1/procedures/"+resina.ID, "")
	assert.Equal(t, http.StatusNoContent, w.Code)
	assert.Empty(t, w.Body.String())
	assert.Equal(t, []string{"Amálgama", "Avaliação inicial"}, a.names(""), "arquivado some da lista")

	assert.Equal(t, http.StatusNotFound, a.do("DELETE", "/api/v1/procedures/"+resina.ID, "").Code, "já arquivado")
	assert.Equal(t, http.StatusNotFound, a.do("PUT", "/api/v1/procedures/"+resina.ID, body(dent.ID, "x")).Code)
	assert.Equal(t, http.StatusNotFound, a.do("PUT", "/api/v1/procedures/nao-e-uuid", body(dent.ID, "x")).Code)
	assert.Equal(t, http.StatusNotFound, a.do("DELETE", "/api/v1/procedures/nao-e-uuid", "").Code)
}

func TestProcedureDuplicateCode(t *testing.T) {
	t.Parallel()
	env := testutil.TwoClinics(t)
	a := newAPI(t, env)
	cat := a.createCategory(`{"name":"Cirurgia"}`)
	ext := a.create(body(cat.ID, "Extração", `"code":"EXT"`))
	outro := a.create(body(cat.ID, "Outro", `"code":"OUT"`))
	a.create(body(cat.ID, "Sem código 1"))
	a.create(body(cat.ID, "Sem código 2")) // vários sem código

	w := a.do("POST", "/api/v1/procedures", body(cat.ID, "Extração 2", `"code":"ext"`))
	assert.Equal(t, http.StatusConflict, w.Code, w.Body.String())
	assert.Equal(t, http.StatusConflict, a.do("PUT", "/api/v1/procedures/"+outro.ID, body(cat.ID, "Outro", `"code":"Ext"`)).Code)
	assert.Equal(t, http.StatusOK, a.do("PUT", "/api/v1/procedures/"+ext.ID, body(cat.ID, "Extração simples", `"code":"EXT"`)).Code, "manter o próprio código não conflita")

	require.Equal(t, http.StatusNoContent, a.do("DELETE", "/api/v1/procedures/"+ext.ID, "").Code)
	a.create(body(cat.ID, "Extração nova", `"code":"EXT"`)) // código livre depois de arquivar

	bCat := a.as(env.B.Admin).createCategory(`{"name":"Cirurgia"}`)
	a.as(env.B.Admin).create(body(bCat.ID, "Extração", `"code":"OUT"`)) // outra clínica pode usar o código
}

func TestProcedureSearchAndFilter(t *testing.T) {
	t.Parallel()
	env := testutil.TwoClinics(t)
	a := newAPI(t, env)
	prot := a.createCategory(`{"name":"Prótese"}`)
	endo := a.createCategory(`{"name":"Endodontia"}`)
	a.create(body(prot.ID, "Coroa de zircônia", `"code":"CROWN-ZIR"`))
	a.create(body(prot.ID, "Coroa metalocerâmica", `"code":"CROWN-MC"`))
	a.create(body(endo.ID, "Tratamento de canal em molar", `"code":"ENDO-MULTI"`))
	a.create(body(endo.ID, "Desconto 100%"))

	tests := []struct {
		query string
		want  []string
	}{
		{"?q=coroa", []string{"Coroa de zircônia", "Coroa metalocerâmica"}},
		{"?q=COROA%20ZIRCONIA", []string{"Coroa de zircônia"}}, // sem acento, termos na ordem
		{"?q=zirc%20coroa", nil},
		{"?q=crown-mc", []string{"Coroa metalocerâmica"}}, // pelo código
		{"?q=endo", []string{"Tratamento de canal em molar"}},
		{"?q=100%25", []string{"Desconto 100%"}}, // % é literal
		{"?q=%25", []string{"Desconto 100%"}},
		{"?category_id=" + endo.ID, []string{"Desconto 100%", "Tratamento de canal em molar"}},
		{"?category_id=" + prot.ID + "&q=metalo", []string{"Coroa metalocerâmica"}},
		{"?q=%20%20", []string{"Coroa de zircônia", "Coroa metalocerâmica", "Desconto 100%", "Tratamento de canal em molar"}},
	}
	for _, tt := range tests {
		names, m := a.list(tt.query)
		assert.Equal(t, tt.want, nilIfEmpty(names), tt.query)
		assert.Equal(t, int64(len(tt.want)), m.Total, tt.query)
	}

	names, m := a.list("?page=2&page_size=3")
	assert.Equal(t, []string{"Tratamento de canal em molar"}, names)
	assert.Equal(t, meta{Page: 2, PageSize: 3, Total: 4}, m)

	w := a.do("GET", "/api/v1/procedures?category_id=nao-e-uuid", "")
	assert.Equal(t, http.StatusUnprocessableEntity, w.Code)
	_, fields := errorBody(t, w)
	assert.Equal(t, "Identificador inválido", fields["category_id"])
	assert.Equal(t, http.StatusUnprocessableEntity, a.do("GET", "/api/v1/procedures?page_size=101", "").Code)
}

func nilIfEmpty(s []string) []string {
	if len(s) == 0 {
		return nil
	}
	return s
}

func ptr[T any](v T) *T { return &v }

func TestValidation(t *testing.T) {
	t.Parallel()
	env := testutil.TwoClinics(t)
	a := newAPI(t, env)
	cat := a.createCategory(`{"name":"Prevenção"}`)
	p := a.create(body(cat.ID, "Profilaxia"))
	archived := a.createCategory(`{"name":"Antiga"}`)
	require.Equal(t, http.StatusNoContent, a.do("DELETE", "/api/v1/procedure-categories/"+archived.ID, "").Code)
	bCat := a.as(env.B.Admin).createCategory(`{"name":"Da B"}`)

	const procs, cats = "/api/v1/procedures", "/api/v1/procedure-categories"
	tests := []struct {
		name, method, path, body, field, message string
	}{
		{"preço negativo", "POST", procs, body(cat.ID, "X", `"price_cents":-1`), "price_cents", "Deve ser no mínimo 0"},
		{"preço negativo no update", "PUT", procs + "/" + p.ID, body(cat.ID, "X", `"price_cents":-100`), "price_cents", "Deve ser no mínimo 0"},
		{"preço alto", "POST", procs, body(cat.ID, "X", `"price_cents":100000001`), "price_cents", "Deve ser no máximo 100000000"},
		{"sem preço", "POST", procs, `{"category_id":"` + cat.ID + `","name":"X","duration_minutes":30}`, "price_cents", "Campo obrigatório"},
		{"sem duração", "POST", procs, `{"category_id":"` + cat.ID + `","name":"X","price_cents":0}`, "duration_minutes", "Campo obrigatório"},
		{"duração curta", "POST", procs, body(cat.ID, "X", `"duration_minutes":4`), "duration_minutes", "Deve ser no mínimo 5"},
		{"duração longa", "POST", procs, body(cat.ID, "X", `"duration_minutes":481`), "duration_minutes", "Deve ser no máximo 480"},
		{"sem nome", "POST", procs, `{"category_id":"` + cat.ID + `","price_cents":0,"duration_minutes":30}`, "name", "Campo obrigatório"},
		{"nome em branco", "POST", procs, body(cat.ID, "  "), "name", "Campo obrigatório"},
		{"nome longo", "POST", procs, body(cat.ID, strings.Repeat("a", 121)), "name", "Deve ter no máximo 120 caracteres"},
		{"código longo", "POST", procs, body(cat.ID, "X", `"code":"`+strings.Repeat("A", 21)+`"`), "code", "Deve ter no máximo 20 caracteres"},
		{"descrição longa", "POST", procs, body(cat.ID, "X", `"description":"`+strings.Repeat("a", 1001)+`"`), "description", "Deve ter no máximo 1000 caracteres"},
		{"sem categoria", "POST", procs, `{"name":"X","price_cents":0,"duration_minutes":30}`, "category_id", "Campo obrigatório"},
		{"categoria não é uuid", "POST", procs, body("abc", "X"), "category_id", "Identificador inválido"},
		{"categoria inexistente", "POST", procs, body("00000000-0000-0000-0000-000000000000", "X"), "category_id", "Categoria não encontrada"},
		{"categoria arquivada", "POST", procs, body(archived.ID, "X"), "category_id", "Categoria não encontrada"},
		{"categoria de outra clínica", "POST", procs, body(bCat.ID, "X"), "category_id", "Categoria não encontrada"},
		{"mover para categoria de outra clínica", "PUT", procs + "/" + p.ID, body(bCat.ID, "X"), "category_id", "Categoria não encontrada"},
		{"categoria sem nome", "POST", cats, `{}`, "name", "Campo obrigatório"},
		{"categoria nome em branco", "POST", cats, `{"name":"  "}`, "name", "Campo obrigatório"},
		{"categoria nome longo", "POST", cats, `{"name":"` + strings.Repeat("a", 61) + `"}`, "name", "Deve ter no máximo 60 caracteres"},
		{"categoria posição negativa", "POST", cats, `{"name":"X","position":-1}`, "position", "Deve ser no mínimo 0"},
		{"categoria update sem posição", "PUT", cats + "/" + cat.ID, `{"name":"X"}`, "position", "Campo obrigatório"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := a.do(tt.method, tt.path, tt.body)
			assert.Equal(t, http.StatusUnprocessableEntity, w.Code, w.Body.String())
			code, fields := errorBody(t, w)
			assert.Equal(t, "validation_error", code)
			assert.Equal(t, tt.message, fields[tt.field], "fields: %v", fields)
		})
	}
	assert.Equal(t, []string{"Profilaxia"}, a.names(""), "nada foi criado nem alterado")
	assert.Equal(t, []string{"Da B"}, a.as(env.B.Admin).categories())
}

// Catálogo: leitura para todos; criar, alterar e arquivar só admin
// (AGENTS.md §7).
func TestRoles(t *testing.T) {
	t.Parallel()
	env := testutil.TwoClinics(t)
	a := newAPI(t, env)
	cat := a.createCategory(`{"name":"Prevenção"}`)
	p := a.create(body(cat.ID, "Profilaxia"))

	for _, u := range []testutil.User{env.A.Dentist, env.A.Reception} {
		other := a.as(u)
		assert.Equal(t, []string{"Prevenção"}, other.categories(), u.Role)
		assert.Equal(t, []string{"Profilaxia"}, other.names(""), u.Role)
		for _, tt := range []struct{ method, path, body string }{
			{"POST", "/api/v1/procedure-categories", `{"name":"Nova"}`},
			{"PUT", "/api/v1/procedure-categories/" + cat.ID, `{"name":"Nova","position":0}`},
			{"DELETE", "/api/v1/procedure-categories/" + cat.ID, ""},
			{"POST", "/api/v1/procedures", body(cat.ID, "Novo")},
			{"PUT", "/api/v1/procedures/" + p.ID, body(cat.ID, "Novo")},
			{"DELETE", "/api/v1/procedures/" + p.ID, ""},
		} {
			w := other.do(tt.method, tt.path, tt.body)
			assert.Equal(t, http.StatusForbidden, w.Code, "%s %s %s", u.Role, tt.method, tt.path)
		}
	}
	assert.Equal(t, []string{"Prevenção"}, a.categories(), "nada mudou")
	assert.Equal(t, []string{"Profilaxia"}, a.names(""), "nada mudou")

	anon := a
	anon.token = ""
	assert.Equal(t, http.StatusUnauthorized, anon.do("GET", "/api/v1/procedures", "").Code)
	assert.Equal(t, http.StatusUnauthorized, anon.do("GET", "/api/v1/procedure-categories", "").Code)
}

// Isolamento (AGENTS.md §6): a clínica B não lista, altera nem arquiva
// categorias e procedimentos da A.
func TestIsolation(t *testing.T) {
	t.Parallel()
	env := testutil.TwoClinics(t)
	a := newAPI(t, env)
	cat := a.createCategory(`{"name":"Da A"}`)
	p := a.create(body(cat.ID, "Procedimento da A", `"code":"A-1"`))
	b := a.as(env.B.Admin)

	assert.Empty(t, b.categories())
	assert.Empty(t, b.names(""))
	assert.Empty(t, b.names("?category_id="+cat.ID))
	assert.Empty(t, b.names("?q=A-1"))
	assert.Equal(t, http.StatusNotFound, b.do("PUT", "/api/v1/procedure-categories/"+cat.ID, `{"name":"Invasor","position":0}`).Code)
	assert.Equal(t, http.StatusNotFound, b.do("DELETE", "/api/v1/procedure-categories/"+cat.ID, "").Code)

	bCat := b.createCategory(`{"name":"Da B"}`)
	assert.Equal(t, int32(0), bCat.Position, "posição automática conta só as categorias da própria clínica")
	assert.Equal(t, http.StatusNotFound, b.do("PUT", "/api/v1/procedures/"+p.ID, body(bCat.ID, "Invasor")).Code)
	assert.Equal(t, http.StatusNotFound, b.do("DELETE", "/api/v1/procedures/"+p.ID, "").Code)
	b.create(body(bCat.ID, "Procedimento da B"))

	assert.Equal(t, []string{"Da A"}, a.categories(), "nada mudou na A")
	assert.Equal(t, []string{"Procedimento da A"}, a.names(""), "nada mudou na A")
}
