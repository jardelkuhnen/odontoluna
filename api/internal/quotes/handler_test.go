//go:build integration

package quotes_test

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jardelkuhnen/odontoluna/api/internal/platform/logging"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/mail"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/testutil"
	"github.com/jardelkuhnen/odontoluna/api/internal/server"
)

type item struct {
	ID             string  `json:"id"`
	ProcedureID    string  `json:"procedure_id"`
	Description    string  `json:"description"`
	Tooth          *string `json:"tooth"`
	Quantity       int     `json:"quantity"`
	UnitPriceCents int64   `json:"unit_price_cents"`
	DiscountCents  int64   `json:"discount_cents"`
	TotalCents     int64   `json:"total_cents"`
	Position       int     `json:"position"`
}

type quote struct {
	ID              string  `json:"id"`
	Number          int     `json:"number"`
	PatientID       string  `json:"patient_id"`
	PatientName     string  `json:"patient_name"`
	DentistID       string  `json:"dentist_id"`
	DentistName     *string `json:"dentist_name"`
	Status          string  `json:"status"`
	SubtotalCents   int64   `json:"subtotal_cents"`
	DiscountCents   int64   `json:"discount_cents"`
	TotalCents      int64   `json:"total_cents"`
	ValidUntil      *string `json:"valid_until"`
	Notes           *string `json:"notes"`
	PresentedAt     *string `json:"presented_at"`
	DecidedAt       *string `json:"decided_at"`
	RejectionReason *string `json:"rejection_reason"`
	Items           []item  `json:"items"`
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

func (a api) createID(path, body string) string {
	a.t.Helper()
	w := a.do("POST", path, body)
	require.Equal(a.t, http.StatusCreated, w.Code, w.Body.String())
	return decode[struct{ ID string }](a.t, w).ID
}

// clinic é uma clínica com um paciente e dois procedimentos (R$ 150,00 e
// R$ 33,33).
type clinic struct {
	testutil.Tenant
	api      api
	patient  string
	crown    string // R$ 150,00
	cleaning string // R$ 33,33
}

type fixture struct {
	env  testutil.Clinics
	A, B clinic
}

func newFixture(t *testing.T) fixture {
	t.Helper()
	env := testutil.TwoClinics(t)
	h := server.New(testutil.Config(), logging.New(io.Discard), env.Pool, &mail.FakeSender{})
	setup := func(tn testutil.Tenant) clinic {
		a := api{t: t, h: h, token: tn.Admin.Token}
		c := clinic{Tenant: tn, api: a}
		c.patient = a.createID("/api/v1/patients", `{"full_name":"Paciente `+tn.Clinic.TradeName+`"}`)
		cat := a.createID("/api/v1/procedure-categories", `{"name":"Geral"}`)
		proc := func(name string, price int) string {
			return a.createID("/api/v1/procedures", fmt.Sprintf(
				`{"category_id":%q,"name":%q,"price_cents":%d,"duration_minutes":30}`, cat, name, price))
		}
		c.crown = proc("Coroa", 15000)
		c.cleaning = proc("Limpeza", 3333)
		return c
	}
	return fixture{env: env, A: setup(env.A), B: setup(env.B)}
}

// body monta o corpo de POST/PUT com os itens informados (JSON já pronto).
func (c clinic) body(discount int, items ...string) string {
	return fmt.Sprintf(`{"patient_id":%q,"dentist_id":%q,"discount_cents":%d,"items":[%s]}`,
		c.patient, c.Dentist.ID, discount, strings.Join(items, ","))
}

func (c clinic) item(procedure string, qty, discount int) string {
	return fmt.Sprintf(`{"procedure_id":%q,"quantity":%d,"discount_cents":%d}`, procedure, qty, discount)
}

func (a api) create(body string) quote {
	a.t.Helper()
	w := a.do("POST", "/api/v1/quotes", body)
	require.Equal(a.t, http.StatusCreated, w.Code, w.Body.String())
	return decode[quote](a.t, w)
}

func (a api) get(id string) quote {
	a.t.Helper()
	w := a.do("GET", "/api/v1/quotes/"+id, "")
	require.Equal(a.t, http.StatusOK, w.Code, w.Body.String())
	return decode[quote](a.t, w)
}

func (a api) act(id, action, body string) *httptest.ResponseRecorder {
	return a.do("POST", "/api/v1/quotes/"+id+"/"+action, body)
}

func errorCode(t *testing.T, w *httptest.ResponseRecorder) (code string, fields map[string]string) {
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

func TestCreateComputesTotalsAndCopiesPrice(t *testing.T) {
	t.Parallel()
	c := newFixture(t).A

	q := c.api.create(c.body(1000, c.item(c.crown, 2, 500), c.item(c.cleaning, 3, 0)))

	assert.Equal(t, 1, q.Number)
	assert.Equal(t, "draft", q.Status)
	assert.Equal(t, c.patient, q.PatientID)
	assert.Contains(t, q.PatientName, "Paciente")
	assert.NotNil(t, q.DentistName)
	require.Len(t, q.Items, 2)
	assert.Equal(t, item{
		ID: q.Items[0].ID, ProcedureID: c.crown, Description: "Coroa", Quantity: 2,
		UnitPriceCents: 15000, DiscountCents: 500, TotalCents: 29500, Position: 0,
	}, q.Items[0])
	assert.EqualValues(t, 9999, q.Items[1].TotalCents)
	assert.EqualValues(t, 39499, q.SubtotalCents)
	assert.EqualValues(t, 1000, q.DiscountCents)
	assert.EqualValues(t, 38499, q.TotalCents)

	// Reajuste no catálogo não muda o orçamento já gravado.
	w := c.api.do("PUT", "/api/v1/procedures/"+c.crown, fmt.Sprintf(
		`{"category_id":%q,"name":"Coroa","price_cents":99900,"duration_minutes":30}`, c.categoryOf(t, c.crown)))
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	assert.EqualValues(t, 15000, c.api.get(q.ID).Items[0].UnitPriceCents)
}

func (c clinic) categoryOf(t *testing.T, procedure string) string {
	t.Helper()
	w := c.api.do("GET", "/api/v1/procedures", "")
	require.Equal(t, http.StatusOK, w.Code)
	for _, p := range decode[[]struct {
		ID         string `json:"id"`
		CategoryID string `json:"category_id"`
	}](t, w) {
		if p.ID == procedure {
			return p.CategoryID
		}
	}
	t.Fatalf("procedimento %s não listado", procedure)
	return ""
}

func TestClientTotalsAreIgnored(t *testing.T) {
	t.Parallel()
	c := newFixture(t).A
	body := fmt.Sprintf(`{"patient_id":%q,"dentist_id":%q,"subtotal_cents":1,"total_cents":1,
		"items":[{"procedure_id":%q,"quantity":1,"unit_price_cents":1,"total_cents":1}]}`,
		c.patient, c.Dentist.ID, c.crown)
	w := c.api.do("POST", "/api/v1/quotes", body)
	if w.Code == http.StatusCreated {
		q := decode[quote](t, w)
		assert.EqualValues(t, 15000, q.TotalCents)
		assert.EqualValues(t, 15000, q.Items[0].UnitPriceCents)
	} else {
		assert.Equal(t, http.StatusUnprocessableEntity, w.Code, w.Body.String())
	}
}

func TestCreateValidation(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	c := f.A
	tests := []struct {
		name   string
		body   string
		status int
		field  string
	}{
		{"desconto acima do subtotal", c.body(15001, c.item(c.crown, 1, 0)), 422, "discount_cents"},
		{"desconto do item acima do bruto", c.body(0, c.item(c.crown, 1, 15001)), 422, "items[0].discount_cents"},
		{"quantidade zero", c.body(0, c.item(c.crown, 0, 0)), 422, "items[0].quantity"},
		{"dente inválido", c.body(0, fmt.Sprintf(`{"procedure_id":%q,"quantity":1,"tooth":"19"}`, c.crown)), 422, "items[0].tooth"},
		{"procedimento de outra clínica", c.body(0, c.item(f.B.crown, 1, 0)), 422, "items[0].procedure_id"},
		{"paciente de outra clínica", strings.Replace(c.body(0), c.patient, f.B.patient, 1), 422, "patient_id"},
		{"dentista que é recepção", strings.Replace(c.body(0), c.Dentist.ID.String(), c.Reception.ID.String(), 1), 422, "dentist_id"},
		{"dentista de outra clínica", strings.Replace(c.body(0), c.Dentist.ID.String(), f.B.Dentist.ID.String(), 1), 422, "dentist_id"},
		{"validade com formato errado", strings.Replace(c.body(0), `"items"`, `"valid_until":"17/05/2030","items"`, 1), 422, "valid_until"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := c.api.do("POST", "/api/v1/quotes", tt.body)
			require.Equal(t, tt.status, w.Code, w.Body.String())
			code, fields := errorCode(t, w)
			assert.Equal(t, "validation_error", code)
			assert.Contains(t, fields, tt.field)
		})
	}
}

func TestNumberingPerClinic(t *testing.T) {
	t.Parallel()
	f := newFixture(t)

	assert.Equal(t, 1, f.A.api.create(f.A.body(0)).Number)
	assert.Equal(t, 2, f.A.api.create(f.A.body(0)).Number)
	assert.Equal(t, 1, f.B.api.create(f.B.body(0)).Number)
}

func TestNumberingConcurrent(t *testing.T) {
	t.Parallel()
	c := newFixture(t).A
	const n = 12

	numbers := make([]int, n)
	var wg sync.WaitGroup
	for i := range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			w := c.api.do("POST", "/api/v1/quotes", c.body(0, c.item(c.crown, 1, 0)))
			if w.Code == http.StatusCreated {
				numbers[i] = decode[quote](t, w).Number
			}
		}()
	}
	wg.Wait()

	assert.ElementsMatch(t, []int{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12}, numbers)
}

func TestLifecycle(t *testing.T) {
	t.Parallel()
	c := newFixture(t).A
	q := c.api.create(c.body(0, c.item(c.crown, 1, 0)))

	w := c.api.act(q.ID, "present", "")
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	got := decode[quote](t, w)
	assert.Equal(t, "presented", got.Status)
	assert.NotNil(t, got.PresentedAt)
	assert.Nil(t, got.DecidedAt)

	// Fora de rascunho não edita.
	w = c.api.do("PUT", "/api/v1/quotes/"+q.ID, c.body(0, c.item(c.crown, 2, 0)))
	assert.Equal(t, http.StatusConflict, w.Code, w.Body.String())

	// Recusa pede motivo; recusado volta a rascunho e apaga o motivo.
	assert.Equal(t, http.StatusUnprocessableEntity, c.api.act(q.ID, "reject", `{"reason":"  "}`).Code)
	assert.Equal(t, http.StatusUnprocessableEntity, c.api.act(q.ID, "reject", `{}`).Code)
	w = c.api.act(q.ID, "reject", `{"reason":" caro demais "}`)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	got = decode[quote](t, w)
	assert.Equal(t, "rejected", got.Status)
	assert.Equal(t, "caro demais", *got.RejectionReason)
	assert.NotNil(t, got.DecidedAt)
	assert.Equal(t, http.StatusConflict, c.api.act(q.ID, "accept", "").Code)

	w = c.api.act(q.ID, "reopen", "")
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	got = decode[quote](t, w)
	assert.Equal(t, "draft", got.Status)
	assert.Nil(t, got.PresentedAt)
	assert.Nil(t, got.DecidedAt)
	assert.Nil(t, got.RejectionReason)

	// Rascunho edita e substitui os itens.
	w = c.api.do("PUT", "/api/v1/quotes/"+q.ID, c.body(100, c.item(c.cleaning, 2, 0)))
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	got = decode[quote](t, w)
	require.Len(t, got.Items, 1)
	assert.Equal(t, c.cleaning, got.Items[0].ProcedureID)
	assert.EqualValues(t, 6566, got.Total())

	// Aceito é imutável.
	require.Equal(t, http.StatusOK, c.api.act(q.ID, "present", "").Code)
	w = c.api.act(q.ID, "accept", "")
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	got = decode[quote](t, w)
	assert.Equal(t, "accepted", got.Status)
	assert.NotNil(t, got.PresentedAt)
	assert.NotNil(t, got.DecidedAt)
	assert.Equal(t, http.StatusConflict, c.api.do("PUT", "/api/v1/quotes/"+q.ID, c.body(0)).Code)
	for _, action := range []string{"present", "accept", "reopen"} {
		assert.Equal(t, http.StatusConflict, c.api.act(q.ID, action, "").Code, action)
	}
	assert.Equal(t, http.StatusConflict, c.api.act(q.ID, "reject", `{"reason":"x"}`).Code)
	assert.Equal(t, "accepted", c.api.get(q.ID).Status)
}

func (q quote) Total() int64 { return q.TotalCents }

func TestPresentEmptyQuote(t *testing.T) {
	t.Parallel()
	c := newFixture(t).A
	q := c.api.create(c.body(0))

	w := c.api.act(q.ID, "present", "")
	assert.Equal(t, http.StatusUnprocessableEntity, w.Code, w.Body.String())
	code, _ := errorCode(t, w)
	assert.Equal(t, "empty_quote", code)
	assert.Equal(t, "draft", c.api.get(q.ID).Status)
}

func TestListFilters(t *testing.T) {
	t.Parallel()
	c := newFixture(t).A
	other := c.api.createID("/api/v1/patients", `{"full_name":"Outro Paciente"}`)
	q1 := c.api.create(c.body(0, c.item(c.crown, 1, 0)))
	q2 := c.api.create(c.body(0, c.item(c.crown, 1, 0)))
	require.Equal(t, http.StatusOK, c.api.act(q2.ID, "present", "").Code)
	c.api.create(strings.Replace(c.body(0), c.patient, other, 1))

	list := func(query string) (ids []string, total int) {
		w := c.api.do("GET", "/api/v1/quotes"+query, "")
		require.Equal(t, http.StatusOK, w.Code, w.Body.String())
		var env struct {
			Data []quote
			Meta struct{ Total int }
		}
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &env))
		for _, q := range env.Data {
			assert.Empty(t, q.Items, "a lista não traz itens")
			ids = append(ids, q.ID)
		}
		return ids, env.Meta.Total
	}

	ids, total := list("")
	assert.Equal(t, 3, total)
	assert.Equal(t, 3, len(ids))

	ids, _ = list("?patient_id=" + c.patient)
	assert.Equal(t, []string{q2.ID, q1.ID}, ids, "mais novo primeiro")

	ids, total = list("?patient_id=" + c.patient + "&status=presented")
	assert.Equal(t, []string{q2.ID}, ids)
	assert.Equal(t, 1, total)

	ids, _ = list("?status=accepted")
	assert.Empty(t, ids)

	ids, total = list("?page=2&page_size=2")
	assert.Equal(t, 1, len(ids))
	assert.Equal(t, 3, total)

	assert.Equal(t, http.StatusUnprocessableEntity, c.api.do("GET", "/api/v1/quotes?status=paid", "").Code)
	assert.Equal(t, http.StatusUnprocessableEntity, c.api.do("GET", "/api/v1/quotes?patient_id=x", "").Code)
}

func TestRoles(t *testing.T) {
	t.Parallel()
	c := newFixture(t).A
	q := c.api.create(c.body(0, c.item(c.crown, 1, 0)))
	body := c.body(0, c.item(c.crown, 1, 0))

	tests := []struct {
		name   string
		user   testutil.User
		method string
		path   string
		body   string
		want   int
	}{
		{"recepção lista", c.Reception, "GET", "/api/v1/quotes", "", 200},
		{"recepção lê", c.Reception, "GET", "/api/v1/quotes/" + q.ID, "", 200},
		{"recepção não cria", c.Reception, "POST", "/api/v1/quotes", body, 403},
		{"recepção não edita", c.Reception, "PUT", "/api/v1/quotes/" + q.ID, body, 403},
		{"recepção não apresenta", c.Reception, "POST", "/api/v1/quotes/" + q.ID + "/present", "", 403},
		{"recepção não aceita", c.Reception, "POST", "/api/v1/quotes/" + q.ID + "/accept", "", 403},
		{"recepção não recusa", c.Reception, "POST", "/api/v1/quotes/" + q.ID + "/reject", `{"reason":"x"}`, 403},
		{"recepção não reabre", c.Reception, "POST", "/api/v1/quotes/" + q.ID + "/reopen", "", 403},
		{"dentista cria", c.Dentist, "POST", "/api/v1/quotes", body, 201},
		{"dentista edita", c.Dentist, "PUT", "/api/v1/quotes/" + q.ID, body, 200},
		{"dentista apresenta", c.Dentist, "POST", "/api/v1/quotes/" + q.ID + "/present", "", 200},
		{"admin cria", c.Admin, "POST", "/api/v1/quotes", body, 201},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := c.api.as(tt.user).do(tt.method, tt.path, tt.body)
			assert.Equal(t, tt.want, w.Code, w.Body.String())
		})
	}
	assert.Equal(t, http.StatusUnauthorized, api{t: t, h: c.api.h}.do("GET", "/api/v1/quotes", "").Code)
}

func TestTenantIsolation(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	q := f.A.api.create(f.A.body(0, f.A.item(f.A.crown, 1, 0)))
	b := f.B.api
	path := "/api/v1/quotes/" + q.ID

	assert.Equal(t, http.StatusNotFound, b.do("GET", path, "").Code)
	assert.Equal(t, http.StatusNotFound, b.do("PUT", path, f.B.body(0)).Code)
	for _, action := range []string{"present", "accept", "reopen"} {
		assert.Equal(t, http.StatusNotFound, b.act(q.ID, action, "").Code, action)
	}
	assert.Equal(t, http.StatusNotFound, b.act(q.ID, "reject", `{"reason":"x"}`).Code)

	for _, query := range []string{"", "?patient_id=" + f.A.patient, "?status=draft"} {
		w := b.do("GET", "/api/v1/quotes"+query, "")
		require.Equal(t, http.StatusOK, w.Code)
		assert.Empty(t, decode[[]quote](t, w), query)
	}

	// A intacta depois das tentativas da B.
	got := f.A.api.get(q.ID)
	assert.Equal(t, "draft", got.Status)
	assert.Len(t, got.Items, 1)

	assert.Equal(t, http.StatusNotFound, f.A.api.do("GET", "/api/v1/quotes/not-a-uuid", "").Code)
}
