//go:build integration

package inventory_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jardelkuhnen/odontoluna/api/internal/platform/logging"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/mail"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/testutil"
	"github.com/jardelkuhnen/odontoluna/api/internal/server"
)

type material struct {
	ID       string  `json:"id"`
	Name     string  `json:"name"`
	Unit     string  `json:"unit"`
	MinStock float64 `json:"min_stock"`
	Active   bool    `json:"active"`
	Balance  float64 `json:"balance"`
	BelowMin bool    `json:"below_min"`
}

type movement struct {
	ID            string  `json:"id"`
	Kind          string  `json:"kind"`
	Quantity      float64 `json:"quantity"`
	UnitCostCents *int64  `json:"unit_cost_cents"`
	Reason        *string `json:"reason"`
	AppointmentID *string `json:"appointment_id"`
}

type usage struct {
	MaterialID   string  `json:"material_id"`
	MaterialName string  `json:"material_name"`
	Unit         string  `json:"unit"`
	Quantity     float64 `json:"quantity"`
}

type api struct {
	t     *testing.T
	h     http.Handler
	token string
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

func errorOf(t *testing.T, w *httptest.ResponseRecorder) (code string, fields map[string]string) {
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

func (a api) createID(path, body string) string {
	a.t.Helper()
	w := a.do("POST", path, body)
	require.Equal(a.t, http.StatusCreated, w.Code, w.Body.String())
	return decode[struct{ ID string }](a.t, w).ID
}

// clinic é uma clínica com seu cliente HTTP (admin por padrão).
type clinic struct {
	testutil.Tenant
	api api
}

type fixture struct {
	env  testutil.Clinics
	A, B clinic
}

func newFixture(t *testing.T) fixture {
	t.Helper()
	env := testutil.TwoClinics(t)
	h := server.New(testutil.Config(), logging.New(io.Discard), env.Pool, &mail.FakeSender{})
	return fixture{
		env: env,
		A:   clinic{Tenant: env.A, api: api{t: t, h: h, token: env.A.Admin.Token}},
		B:   clinic{Tenant: env.B, api: api{t: t, h: h, token: env.B.Admin.Token}},
	}
}

// material cadastra um material e devolve o id.
func (c clinic) material(name string, min float64) string {
	c.api.t.Helper()
	return c.api.createID("/api/v1/materials", fmt.Sprintf(`{"name":%q,"unit":"un","min_stock":%v}`, name, min))
}

func (c clinic) receive(id string, qty float64) {
	c.api.t.Helper()
	w := c.api.do("POST", "/api/v1/materials/"+id+"/entries", fmt.Sprintf(`{"quantity":%v}`, qty))
	require.Equal(c.api.t, http.StatusCreated, w.Code, w.Body.String())
}

func (c clinic) get(id string) material {
	c.api.t.Helper()
	w := c.api.do("GET", "/api/v1/materials/"+id, "")
	require.Equal(c.api.t, http.StatusOK, w.Code, w.Body.String())
	return decode[material](c.api.t, w)
}

func TestMaterialCRUD(t *testing.T) {
	t.Parallel()
	c := newFixture(t).A

	w := c.api.do("POST", "/api/v1/materials", `{"name":"  Luvas ","unit":"pair","min_stock":10}`)
	require.Equal(t, http.StatusCreated, w.Code, w.Body.String())
	m := decode[material](t, w)
	assert.Equal(t, "Luvas", m.Name)
	assert.Equal(t, "pair", m.Unit)
	assert.True(t, m.Active)
	assert.Equal(t, 0.0, m.Balance)
	// Mínimo 10 e saldo 0: já está abaixo do mínimo.
	assert.True(t, m.BelowMin)

	// Nome repetido na clínica (sem diferenciar maiúsculas) é 409.
	w = c.api.do("POST", "/api/v1/materials", `{"name":"LUVAS","unit":"un"}`)
	require.Equal(t, http.StatusConflict, w.Code, w.Body.String())

	// Validação.
	w = c.api.do("POST", "/api/v1/materials", `{"name":"X","unit":"kg"}`)
	assert.Equal(t, http.StatusUnprocessableEntity, w.Code, w.Body.String())
	w = c.api.do("POST", "/api/v1/materials", `{"name":"X","unit":"un","min_stock":-1}`)
	assert.Equal(t, http.StatusUnprocessableEntity, w.Code, w.Body.String())

	// A recepção também cadastra e edita; desativar tira do alerta.
	w = c.api.as(c.Reception).do("PUT", "/api/v1/materials/"+m.ID, `{"name":"Luvas M","unit":"pair","min_stock":5,"active":false}`)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	m = decode[material](t, w)
	assert.Equal(t, "Luvas M", m.Name)
	assert.False(t, m.Active)
	assert.False(t, m.BelowMin)

	// Listagem com busca e filtro.
	other := c.material("Máscara", 0)
	w = c.api.do("GET", "/api/v1/materials?q=másc", "")
	require.Equal(t, http.StatusOK, w.Code)
	list := decode[[]material](t, w)
	require.Len(t, list, 1)
	assert.Equal(t, other, list[0].ID)

	// Mínimo 0 e saldo 0 não alerta.
	assert.False(t, list[0].BelowMin)
	w = c.api.do("GET", "/api/v1/materials?below_min=true", "")
	assert.Empty(t, decode[[]material](t, w))
}

func TestMaterialPermissions(t *testing.T) {
	t.Parallel()
	c := newFixture(t).A
	id := c.material("Luvas", 1)

	// Dentista só consulta.
	d := c.api.as(c.Dentist)
	assert.Equal(t, http.StatusOK, d.do("GET", "/api/v1/materials", "").Code)
	assert.Equal(t, http.StatusOK, d.do("GET", "/api/v1/materials/"+id, "").Code)
	assert.Equal(t, http.StatusOK, d.do("GET", "/api/v1/materials/"+id+"/movements", "").Code)
	for _, r := range [][3]string{
		{"POST", "/api/v1/materials", `{"name":"X","unit":"un"}`},
		{"PUT", "/api/v1/materials/" + id, `{"name":"X","unit":"un"}`},
		{"POST", "/api/v1/materials/" + id + "/entries", `{"quantity":1}`},
		{"POST", "/api/v1/materials/" + id + "/adjustments", `{"counted":1,"reason":"x"}`},
	} {
		assert.Equal(t, http.StatusForbidden, d.do(r[0], r[1], r[2]).Code, r[0]+" "+r[1])
	}

	// Sem token: 401.
	assert.Equal(t, http.StatusUnauthorized, api{t: t, h: c.api.h}.do("GET", "/api/v1/materials", "").Code)
}

func TestEntriesAdjustmentsAndAlert(t *testing.T) {
	t.Parallel()
	c := newFixture(t).A
	id := c.material("Luvas", 10)

	// Entrada com custo unitário.
	w := c.api.as(c.Reception).do("POST", "/api/v1/materials/"+id+"/entries", `{"quantity":8,"unit_cost_cents":150}`)
	require.Equal(t, http.StatusCreated, w.Code, w.Body.String())
	m := decode[material](t, w)
	assert.Equal(t, 8.0, m.Balance)
	assert.True(t, m.BelowMin)

	w = c.api.do("GET", "/api/v1/materials?below_min=true", "")
	require.Len(t, decode[[]material](t, w), 1)

	// Entrada acima do mínimo tira do alerta. No mínimo exato ainda alerta.
	c.receive(id, 2)
	assert.True(t, c.get(id).BelowMin)
	c.receive(id, 0.5)
	m = c.get(id)
	assert.Equal(t, 10.5, m.Balance)
	assert.False(t, m.BelowMin)
	w = c.api.do("GET", "/api/v1/materials?below_min=true", "")
	assert.Empty(t, decode[[]material](t, w))

	// Ajuste de inventário lança a diferença com motivo.
	w = c.api.do("POST", "/api/v1/materials/"+id+"/adjustments", `{"counted":3,"reason":" Contagem do mês "}`)
	require.Equal(t, http.StatusCreated, w.Code, w.Body.String())
	assert.Equal(t, 3.0, decode[material](t, w).Balance)

	// Motivo obrigatório; contagem igual ao saldo não lança nada.
	w = c.api.do("POST", "/api/v1/materials/"+id+"/adjustments", `{"counted":2,"reason":"  "}`)
	assert.Equal(t, http.StatusUnprocessableEntity, w.Code, w.Body.String())
	w = c.api.do("POST", "/api/v1/materials/"+id+"/adjustments", `{"counted":3,"reason":"igual"}`)
	require.Equal(t, http.StatusUnprocessableEntity, w.Code, w.Body.String())
	_, fields := errorOf(t, w)
	assert.Contains(t, fields, "counted")

	// Entrada inválida.
	w = c.api.do("POST", "/api/v1/materials/"+id+"/entries", `{"quantity":0}`)
	assert.Equal(t, http.StatusUnprocessableEntity, w.Code, w.Body.String())
	w = c.api.do("POST", "/api/v1/materials/"+id+"/entries", `{"quantity":1.2345}`)
	assert.Equal(t, http.StatusUnprocessableEntity, w.Code, w.Body.String())

	// Histórico: do mais recente ao mais antigo.
	w = c.api.do("GET", "/api/v1/materials/"+id+"/movements", "")
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	ms := decode[[]movement](t, w)
	require.Len(t, ms, 4)
	assert.Equal(t, "adjustment", ms[0].Kind)
	assert.Equal(t, -7.5, ms[0].Quantity)
	require.NotNil(t, ms[0].Reason)
	assert.Equal(t, "Contagem do mês", *ms[0].Reason)
	assert.Equal(t, "purchase", ms[3].Kind)
	require.NotNil(t, ms[3].UnitCostCents)
	assert.Equal(t, int64(150), *ms[3].UnitCostCents)
}

func TestMovementsAreAppendOnly(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	id := f.A.material("Luvas", 1)
	f.A.receive(id, 5)

	ctx := context.Background()
	for _, stmt := range []string{
		`update stock_movements set quantity = 99`,
		`delete from stock_movements`,
	} {
		_, err := f.env.Pool.Exec(ctx, stmt)
		var pgErr *pgconn.PgError
		require.ErrorAs(t, err, &pgErr, stmt)
		assert.Equal(t, "23001", pgErr.Code, stmt) // restrict_violation
	}
	assert.Equal(t, 5.0, f.A.get(id).Balance)
}

func TestProcedureSheet(t *testing.T) {
	t.Parallel()
	c := newFixture(t).A
	proc := c.procedure("Manutenção")
	elastic, gloves := c.material("Elástico", 0), c.material("Luvas", 0)
	path := "/api/v1/procedures/" + proc + "/materials"

	// Começa vazia; leitura para todos.
	w := c.api.as(c.Reception).do("GET", path, "")
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	assert.Empty(t, decode[[]usage](t, w))

	// Escrita só do admin.
	body := fmt.Sprintf(`{"items":[{"material_id":%q,"quantity":2},{"material_id":%q,"quantity":1},{"material_id":%q,"quantity":0.5}]}`, elastic, gloves, elastic)
	for _, u := range []testutil.User{c.Dentist, c.Reception} {
		assert.Equal(t, http.StatusForbidden, c.api.as(u).do("PUT", path, body).Code)
	}
	w = c.api.do("PUT", path, body)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	got := decode[[]usage](t, w)
	// Materiais repetidos somam; ordenado por nome.
	require.Len(t, got, 2)
	assert.Equal(t, usage{MaterialID: elastic, MaterialName: "Elástico", Unit: "un", Quantity: 2.5}, got[0])
	assert.Equal(t, "Luvas", got[1].MaterialName)

	// PUT troca a ficha inteira; vazia limpa.
	w = c.api.do("PUT", path, `{"items":[]}`)
	require.Equal(t, http.StatusOK, w.Code)
	assert.Empty(t, decode[[]usage](t, w))

	// Material inexistente e quantidade inválida são 422; procedimento inexistente, 404.
	w = c.api.do("PUT", path, `{"items":[{"material_id":"00000000-0000-0000-0000-000000000001","quantity":1}]}`)
	assert.Equal(t, http.StatusUnprocessableEntity, w.Code, w.Body.String())
	w = c.api.do("PUT", path, fmt.Sprintf(`{"items":[{"material_id":%q,"quantity":1.2345}]}`, gloves))
	assert.Equal(t, http.StatusUnprocessableEntity, w.Code, w.Body.String())
	w = c.api.do("GET", "/api/v1/procedures/00000000-0000-0000-0000-000000000001/materials", "")
	assert.Equal(t, http.StatusNotFound, w.Code)
}

// procedure cria um procedimento no catálogo da clínica.
func (c clinic) procedure(name string) string {
	c.api.t.Helper()
	cat := c.api.createID("/api/v1/procedure-categories", fmt.Sprintf(`{"name":"Cat %s"}`, name))
	return c.api.createID("/api/v1/procedures", fmt.Sprintf(
		`{"category_id":%q,"name":%q,"price_cents":10000,"duration_minutes":30}`, cat, name))
}

// Isolamento (AGENTS.md §6): a clínica B não vê nem altera os dados da A.
func TestInventoryIsolation(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	a, b := f.A, f.B
	id := a.material("Luvas", 10)
	a.receive(id, 3)
	proc := a.procedure("Limpeza")
	require.Equal(t, http.StatusOK, a.api.do("PUT", "/api/v1/procedures/"+proc+"/materials",
		fmt.Sprintf(`{"items":[{"material_id":%q,"quantity":1}]}`, id)).Code)

	// Listagens da B vêm vazias.
	w := b.api.do("GET", "/api/v1/materials", "")
	require.Equal(t, http.StatusOK, w.Code)
	assert.Empty(t, decode[[]material](t, w))
	w = b.api.do("GET", "/api/v1/materials?below_min=true", "")
	assert.Empty(t, decode[[]material](t, w))

	// Por id: 404 em tudo.
	for _, r := range [][3]string{
		{"GET", "/api/v1/materials/" + id, ""},
		{"PUT", "/api/v1/materials/" + id, `{"name":"X","unit":"un"}`},
		{"GET", "/api/v1/materials/" + id + "/movements", ""},
		{"POST", "/api/v1/materials/" + id + "/entries", `{"quantity":1}`},
		{"POST", "/api/v1/materials/" + id + "/adjustments", `{"counted":1,"reason":"x"}`},
		{"GET", "/api/v1/procedures/" + proc + "/materials", ""},
		{"PUT", "/api/v1/procedures/" + proc + "/materials", `{"items":[]}`},
	} {
		assert.Equal(t, http.StatusNotFound, b.api.do(r[0], r[1], r[2]).Code, r[0]+" "+r[1])
	}

	// A ficha da B não aceita material da A (422), e nada mudou na A.
	procB := b.procedure("Limpeza")
	w = b.api.do("PUT", "/api/v1/procedures/"+procB+"/materials", fmt.Sprintf(`{"items":[{"material_id":%q,"quantity":1}]}`, id))
	assert.Equal(t, http.StatusUnprocessableEntity, w.Code, w.Body.String())
	assert.Equal(t, 3.0, a.get(id).Balance)
	assert.Equal(t, "Luvas", a.get(id).Name)

	// O mesmo nome vale nas duas clínicas.
	b.material("Luvas", 1)
}

// Quantidades aceitam até três casas decimais (ml, g); a quarta é 422.
func TestQuantitiesAcceptThreeDecimals(t *testing.T) {
	t.Parallel()
	c := newFixture(t).A
	id := c.material("Resina", 0.125)
	c.receive(id, 10.125)
	assert.Equal(t, 10.125, c.get(id).Balance)

	// Ajuste lança a diferença exata.
	w := c.api.do("POST", "/api/v1/materials/"+id+"/adjustments", `{"counted":9.875,"reason":"contagem"}`)
	require.Equal(t, http.StatusCreated, w.Code, w.Body.String())
	assert.Equal(t, 9.875, decode[material](t, w).Balance)
	w = c.api.do("GET", "/api/v1/materials/"+id+"/movements", "")
	assert.Equal(t, -0.25, decode[[]movement](t, w)[0].Quantity)

	w = c.api.do("POST", "/api/v1/materials/"+id+"/entries", `{"quantity":0.0005}`)
	assert.Equal(t, http.StatusUnprocessableEntity, w.Code, w.Body.String())
	w = c.api.do("POST", "/api/v1/materials", `{"name":"X","unit":"ml","min_stock":0.0001}`)
	assert.Equal(t, http.StatusUnprocessableEntity, w.Code, w.Body.String())
}
