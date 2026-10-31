//go:build integration

package treatmentplans_test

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

type item struct {
	ID                string  `json:"id"`
	ProcedureID       string  `json:"procedure_id"`
	DentistID         *string `json:"dentist_id"`
	ItemType          string  `json:"item_type"`
	Description       string  `json:"description"`
	Tooth             *string `json:"tooth"`
	Position          int     `json:"position"`
	Done              bool    `json:"done"`
	Sessions          *int    `json:"sessions"`
	UnitPriceCents    *int64  `json:"unit_price_cents"`
	DiscountCents     *int64  `json:"discount_cents"`
	TotalCents        *int64  `json:"total_cents"`
	IntervalDays      *int    `json:"interval_days"`
	CurrentPriceCents *int64  `json:"current_price_cents"`
	Prices            []struct {
		PriceCents int64  `json:"price_cents"`
		StartsOn   string `json:"starts_on"`
	} `json:"prices"`
}

type plan struct {
	ID          string  `json:"id"`
	Number      int     `json:"number"`
	PatientID   string  `json:"patient_id"`
	PatientName string  `json:"patient_name"`
	DentistID   string  `json:"dentist_id"`
	Title       string  `json:"title"`
	Kind        string  `json:"kind"`
	Notes       *string `json:"notes"`
	Status      string  `json:"status"`
	CloseReason *string `json:"close_reason"`
	Items       []item  `json:"items"`
}

type quoteItem struct {
	PlanItemID    *string `json:"plan_item_id"`
	Informational bool    `json:"informational"`
	Description   string  `json:"description"`
	Quantity      int     `json:"quantity"`
	TotalCents    int64   `json:"total_cents"`
}

type quote struct {
	ID            string      `json:"id"`
	PlanID        *string     `json:"plan_id"`
	Status        string      `json:"status"`
	SubtotalCents int64       `json:"subtotal_cents"`
	TotalCents    int64       `json:"total_cents"`
	Items         []quoteItem `json:"items"`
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

func (a api) createID(path, body string) string {
	a.t.Helper()
	w := a.do("POST", path, body)
	require.Equal(a.t, http.StatusCreated, w.Code, w.Body.String())
	return decode[struct{ ID string }](a.t, w).ID
}

func (a api) plan(method, path, body string, want int) plan {
	a.t.Helper()
	w := a.do(method, path, body)
	require.Equal(a.t, want, w.Code, w.Body.String())
	return decode[plan](a.t, w)
}

func (a api) getPlan(id string) plan { return a.plan("GET", "/api/v1/treatment-plans/"+id, "", 200) }

func (a api) act(id, action, body string) *httptest.ResponseRecorder {
	return a.do("POST", "/api/v1/treatment-plans/"+id+"/"+action, body)
}

func (a api) mustAct(id, action, body string) plan {
	a.t.Helper()
	w := a.act(id, action, body)
	require.Equal(a.t, http.StatusOK, w.Code, w.Body.String())
	return decode[plan](a.t, w)
}

func (a api) quote(id string) quote {
	a.t.Helper()
	w := a.do("GET", "/api/v1/quotes/"+id, "")
	require.Equal(a.t, http.StatusOK, w.Code, w.Body.String())
	return decode[quote](a.t, w)
}

func (a api) quoteAct(id, action, body string) {
	a.t.Helper()
	w := a.do("POST", "/api/v1/quotes/"+id+"/"+action, body)
	require.Equal(a.t, http.StatusOK, w.Code, w.Body.String())
}

// planQuotes devolve os orçamentos (com itens) gerados do plano, do mais
// novo ao mais antigo.
func (a api) planQuotes(planID string) []quote {
	a.t.Helper()
	w := a.do("GET", "/api/v1/quotes?page_size=100", "")
	require.Equal(a.t, http.StatusOK, w.Code, w.Body.String())
	var out []quote
	for _, q := range decode[[]quote](a.t, w) {
		if q.PlanID != nil && *q.PlanID == planID {
			out = append(out, a.quote(q.ID))
		}
	}
	return out
}

// clinic é uma clínica com um paciente e um catálogo de ortodontia.
type clinic struct {
	testutil.Tenant
	api     api
	patient string
	doc     string // documentação, R$ 300,00
	install string // instalação, R$ 1.500,00
	removal string // remoção, R$ 200,00
	maint   string // manutenção mensal, R$ 200,00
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
		cat := a.createID("/api/v1/procedure-categories", `{"name":"Ortodontia"}`)
		proc := func(name string, price int) string {
			return a.createID("/api/v1/procedures", fmt.Sprintf(
				`{"category_id":%q,"name":%q,"price_cents":%d,"duration_minutes":30}`, cat, name, price))
		}
		c.doc, c.install, c.removal = proc("Documentação", 30000), proc("Instalação", 150000), proc("Remoção", 20000)
		c.maint = proc("Manutenção mensal", 20000)
		return c
	}
	return fixture{env: env, A: setup(env.A), B: setup(env.B)}
}

func (c clinic) fixed(procedure string, sessions int) string {
	return fmt.Sprintf(`{"procedure_id":%q,"item_type":"fixed","sessions":%d}`, procedure, sessions)
}

func (c clinic) maintenance(days int) string {
	return fmt.Sprintf(`{"procedure_id":%q,"item_type":"maintenance","interval_days":%d}`, c.maint, days)
}

func (c clinic) body(kind string, items ...string) string {
	return fmt.Sprintf(`{"patient_id":%q,"dentist_id":%q,"title":"Plano","kind":%q,"items":[%s]}`,
		c.patient, c.Dentist.ID, kind, strings.Join(items, ","))
}

// orthodontics cria o plano de ortodontia: documentação, instalação, remoção
// e manutenção mensal.
func (c clinic) orthodontics() plan {
	return c.api.plan("POST", "/api/v1/treatment-plans",
		c.body("orthodontics", c.fixed(c.doc, 1), c.fixed(c.install, 1), c.fixed(c.removal, 1), c.maintenance(30)), 201)
}

// activate confirma, apresenta e aceita o orçamento do plano.
func (c clinic) activate(p plan) quote {
	c.api.mustAct(p.ID, "confirm", "")
	q := c.api.planQuotes(p.ID)[0]
	c.api.quoteAct(q.ID, "present", "")
	c.api.quoteAct(q.ID, "accept", "")
	return c.api.quote(q.ID)
}

func TestCreateCopiesCatalogPriceAndStartsMaintenancePrice(t *testing.T) {
	t.Parallel()
	c := newFixture(t).A

	p := c.api.plan("POST", "/api/v1/treatment-plans", fmt.Sprintf(
		`{"patient_id":%q,"dentist_id":%q,"title":"  Aparelho  ","notes":" obs ","items":[
			{"procedure_id":%q,"item_type":"fixed","sessions":2,"discount_cents":500,"tooth":"16","description":" Coroa 16 "},
			%s]}`, c.patient, c.Dentist.ID, c.doc, c.maintenance(30)), 201)

	assert.Equal(t, 1, p.Number)
	assert.Equal(t, "draft", p.Status)
	assert.Equal(t, "general", p.Kind) // padrão
	assert.Equal(t, "Aparelho", p.Title)
	assert.Equal(t, "obs", *p.Notes)
	assert.Contains(t, p.PatientName, "Paciente")
	require.Len(t, p.Items, 2)

	fixed := p.Items[0]
	assert.Equal(t, "Coroa 16", fixed.Description)
	assert.Equal(t, "16", *fixed.Tooth)
	assert.Equal(t, 2, *fixed.Sessions)
	assert.EqualValues(t, 30000, *fixed.UnitPriceCents)
	assert.EqualValues(t, 59500, *fixed.TotalCents) // 2 × 300,00 − 5,00
	assert.Nil(t, fixed.IntervalDays)
	assert.Nil(t, fixed.CurrentPriceCents)

	m := p.Items[1]
	assert.Equal(t, "Manutenção mensal", m.Description)
	assert.Equal(t, 30, *m.IntervalDays)
	assert.EqualValues(t, 20000, *m.CurrentPriceCents)
	assert.Nil(t, m.Sessions)
	assert.Nil(t, m.TotalCents)
	require.Len(t, m.Prices, 1)
	assert.EqualValues(t, 20000, m.Prices[0].PriceCents)
	assert.Equal(t, 1, m.Position)

	// Sem orçamento até confirmar.
	assert.Empty(t, c.api.planQuotes(p.ID))
}

func TestConfirmGeneratesQuoteWithMaintenanceOutsideTotal(t *testing.T) {
	t.Parallel()
	c := newFixture(t).A
	p := c.orthodontics()

	c.api.mustAct(p.ID, "confirm", "")

	quotes := c.api.planQuotes(p.ID)
	require.Len(t, quotes, 1)
	q := quotes[0]
	assert.Equal(t, "draft", q.Status)
	// Documentação + instalação + remoção entram no total; a manutenção, não.
	assert.EqualValues(t, 200000, q.SubtotalCents)
	assert.EqualValues(t, 200000, q.TotalCents)
	require.Len(t, q.Items, 4)
	for i, it := range q.Items[:3] {
		assert.False(t, it.Informational, i)
		assert.Equal(t, p.Items[i].ID, *it.PlanItemID)
	}
	last := q.Items[3]
	assert.True(t, last.Informational)
	assert.Equal(t, "Manutenção mensal: R$ 200,00 por visita", last.Description)
	assert.Equal(t, p.Items[3].ID, *last.PlanItemID)
	assert.Equal(t, "draft", c.api.getPlan(p.ID).Status) // o plano só muda com o orçamento

	// Confirmar de novo não duplica o orçamento.
	w := c.api.act(p.ID, "confirm", "")
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	assert.Len(t, c.api.planQuotes(p.ID), 1)
}

func TestConfirmEmptyPlan(t *testing.T) {
	t.Parallel()
	c := newFixture(t).A
	p := c.api.plan("POST", "/api/v1/treatment-plans", c.body("general"), 201)

	w := c.api.act(p.ID, "confirm", "")

	assert.Equal(t, http.StatusUnprocessableEntity, w.Code)
	code, _ := errorCode(t, w)
	assert.Equal(t, "empty_plan", code)
}

func TestEditingDraftPlanRegeneratesDraftQuote(t *testing.T) {
	t.Parallel()
	c := newFixture(t).A
	p := c.api.plan("POST", "/api/v1/treatment-plans", c.body("general", c.fixed(c.doc, 1)), 201)
	c.api.mustAct(p.ID, "confirm", "")
	firstQuote := c.api.planQuotes(p.ID)[0]
	assert.EqualValues(t, 30000, firstQuote.TotalCents)

	// Novo item, edição de item e troca de dados refletem no orçamento.
	p = c.api.plan("POST", "/api/v1/treatment-plans/"+p.ID+"/items", c.fixed(c.install, 1), 201)
	require.Len(t, p.Items, 2)
	assert.EqualValues(t, 180000, c.api.planQuotes(p.ID)[0].TotalCents)

	p = c.api.plan("PUT", "/api/v1/treatment-plans/"+p.ID+"/items/"+p.Items[0].ID, c.fixed(c.doc, 3), 200)
	assert.EqualValues(t, 90000, *p.Items[0].TotalCents)
	assert.EqualValues(t, 240000, c.api.planQuotes(p.ID)[0].TotalCents)

	w := c.api.do("DELETE", "/api/v1/treatment-plans/"+p.ID+"/items/"+p.Items[1].ID, "")
	require.Equal(t, http.StatusNoContent, w.Code, w.Body.String())
	after := c.api.planQuotes(p.ID)
	require.Len(t, after, 1)
	assert.Equal(t, firstQuote.ID, after[0].ID) // o mesmo orçamento, regenerado
	assert.EqualValues(t, 90000, after[0].TotalCents)
	assert.Len(t, after[0].Items, 1)

	// Apagar o último item apaga o rascunho do orçamento.
	w = c.api.do("DELETE", "/api/v1/treatment-plans/"+p.ID+"/items/"+p.Items[0].ID, "")
	require.Equal(t, http.StatusNoContent, w.Code)
	assert.Empty(t, c.api.planQuotes(p.ID))

	// Plano sem orçamento: editar não cria um.
	c.api.plan("PUT", "/api/v1/treatment-plans/"+p.ID, c.body("orthodontics"), 200)
	assert.Empty(t, c.api.planQuotes(p.ID))
}

func TestQuoteDecisionsMovePlan(t *testing.T) {
	t.Parallel()
	c := newFixture(t).A
	p := c.orthodontics()
	c.api.mustAct(p.ID, "confirm", "")
	q := c.api.planQuotes(p.ID)[0]

	// Apresentar → pendente; o plano deixa de ser editável.
	c.api.quoteAct(q.ID, "present", "")
	assert.Equal(t, "pending", c.api.getPlan(p.ID).Status)
	w := c.api.do("PUT", "/api/v1/treatment-plans/"+p.ID, c.body("general"))
	assert.Equal(t, http.StatusConflict, w.Code)
	w = c.api.do("POST", "/api/v1/treatment-plans/"+p.ID+"/items", c.fixed(c.doc, 1))
	assert.Equal(t, http.StatusConflict, w.Code)

	// Recusar → encerrado por recusa.
	c.api.quoteAct(q.ID, "reject", `{"reason":"Caro"}`)
	got := c.api.getPlan(p.ID)
	assert.Equal(t, "closed", got.Status)
	assert.Equal(t, "refused", *got.CloseReason)

	// Reabrir o orçamento recusado → plano em rascunho, sem motivo.
	c.api.quoteAct(q.ID, "reopen", "")
	got = c.api.getPlan(p.ID)
	assert.Equal(t, "draft", got.Status)
	assert.Nil(t, got.CloseReason)

	// Apresentar e reabrir o apresentado: pendente → rascunho.
	c.api.quoteAct(q.ID, "present", "")
	assert.Equal(t, "pending", c.api.getPlan(p.ID).Status)
	c.api.quoteAct(q.ID, "reopen", "")
	assert.Equal(t, "draft", c.api.getPlan(p.ID).Status)

	// Aceitar → ativo.
	c.api.quoteAct(q.ID, "present", "")
	c.api.quoteAct(q.ID, "accept", "")
	assert.Equal(t, "active", c.api.getPlan(p.ID).Status)
}

func TestQuoteGeneratedFromPlanIsNotEditable(t *testing.T) {
	t.Parallel()
	c := newFixture(t).A
	p := c.orthodontics()
	c.api.mustAct(p.ID, "confirm", "")
	q := c.api.planQuotes(p.ID)[0]

	w := c.api.do("PUT", "/api/v1/quotes/"+q.ID, fmt.Sprintf(
		`{"patient_id":%q,"dentist_id":%q,"items":[{"procedure_id":%q,"quantity":1}]}`, c.patient, c.Dentist.ID, c.doc))

	assert.Equal(t, http.StatusConflict, w.Code, w.Body.String())
	assert.Len(t, c.api.quote(q.ID).Items, 4)
}

func TestAcceptedQuoteNeverChangesAndNewItemGeneratesComplementaryQuote(t *testing.T) {
	t.Parallel()
	c := newFixture(t).A
	p := c.orthodontics()
	accepted := c.activate(p)
	require.Equal(t, "accepted", accepted.Status)
	assert.EqualValues(t, 200000, accepted.TotalCents)

	// Item novo após o aceite: orçamento complementar só com o item novo.
	p = c.api.plan("POST", "/api/v1/treatment-plans/"+p.ID+"/items", c.fixed(c.doc, 2), 201)
	assert.Equal(t, "active", p.Status)
	quotes := c.api.planQuotes(p.ID)
	require.Len(t, quotes, 2)
	complementary := quotes[0] // o mais novo primeiro
	assert.Equal(t, "draft", complementary.Status)
	assert.EqualValues(t, 60000, complementary.TotalCents)
	require.Len(t, complementary.Items, 1)
	assert.Equal(t, p.Items[4].ID, *complementary.Items[0].PlanItemID)
	assert.False(t, complementary.Items[0].Informational)

	// O aceito continua igual.
	assert.Equal(t, accepted, c.api.quote(accepted.ID))

	// Mais um item: o mesmo complementar é regenerado, não surge outro.
	c.api.plan("POST", "/api/v1/treatment-plans/"+p.ID+"/items", c.fixed(c.removal, 1), 201)
	quotes = c.api.planQuotes(p.ID)
	require.Len(t, quotes, 2)
	assert.Equal(t, complementary.ID, quotes[0].ID)
	assert.EqualValues(t, 80000, quotes[0].TotalCents)

	// Apresentar e aceitar o complementar não tira o plano de ativo.
	c.api.quoteAct(complementary.ID, "present", "")
	assert.Equal(t, "active", c.api.getPlan(p.ID).Status)
	c.api.quoteAct(complementary.ID, "reject", `{"reason":"Depois"}`)
	assert.Equal(t, "active", c.api.getPlan(p.ID).Status)

	// Editar item de plano ativo não é permitido.
	w := c.api.do("PUT", "/api/v1/treatment-plans/"+p.ID+"/items/"+p.Items[0].ID, c.fixed(c.doc, 1))
	assert.Equal(t, http.StatusConflict, w.Code)
	w = c.api.do("DELETE", "/api/v1/treatment-plans/"+p.ID+"/items/"+p.Items[0].ID, "")
	assert.Equal(t, http.StatusConflict, w.Code)
}

func TestNewMaintenanceItemInActivePlanIsInformationalOnComplementaryQuote(t *testing.T) {
	t.Parallel()
	c := newFixture(t).A
	p := c.api.plan("POST", "/api/v1/treatment-plans", c.body("general", c.fixed(c.doc, 1)), 201)
	c.activate(p)

	p = c.api.plan("POST", "/api/v1/treatment-plans/"+p.ID+"/items", c.maintenance(15), 201)

	complementary := c.api.planQuotes(p.ID)[0]
	assert.Equal(t, "draft", complementary.Status)
	assert.EqualValues(t, 0, complementary.TotalCents)
	require.Len(t, complementary.Items, 1)
	assert.True(t, complementary.Items[0].Informational)
}

func TestCloseCompleteAndReopen(t *testing.T) {
	t.Parallel()
	c := newFixture(t).A

	// Rascunho encerrado e reaberto volta a rascunho.
	p := c.api.plan("POST", "/api/v1/treatment-plans", c.body("general", c.fixed(c.doc, 1)), 201)
	got := c.api.mustAct(p.ID, "close", `{"reason":"abandoned"}`)
	assert.Equal(t, "closed", got.Status)
	assert.Equal(t, "abandoned", *got.CloseReason)
	got = c.api.mustAct(p.ID, "reopen", "")
	assert.Equal(t, "draft", got.Status)
	assert.Nil(t, got.CloseReason)

	// Motivo obrigatório e válido.
	assert.Equal(t, http.StatusBadRequest, c.api.act(p.ID, "close", ``).Code)
	for _, body := range []string{`{}`, `{"reason":"xyz"}`} {
		w := c.api.act(p.ID, "close", body)
		assert.Equal(t, http.StatusUnprocessableEntity, w.Code, body)
	}
	// Reabrir plano que não está encerrado, concluir sem estar ativo.
	assert.Equal(t, http.StatusConflict, c.api.act(p.ID, "reopen", "").Code)
	assert.Equal(t, http.StatusConflict, c.api.act(p.ID, "complete", "").Code)

	// Plano ativo: concluir; concluído não encerra nem reabre.
	active := c.api.plan("POST", "/api/v1/treatment-plans", c.body("general", c.fixed(c.doc, 1)), 201)
	c.activate(active)
	got = c.api.mustAct(active.ID, "complete", "")
	assert.Equal(t, "completed", got.Status)
	assert.Equal(t, http.StatusConflict, c.api.act(active.ID, "close", `{"reason":"cancelled"}`).Code)
	assert.Equal(t, http.StatusConflict, c.api.act(active.ID, "reopen", "").Code)

	// Plano ativo encerrado e reaberto volta a ativo (já tem orçamento aceito).
	other := c.api.plan("POST", "/api/v1/treatment-plans", c.body("general", c.fixed(c.doc, 1)), 201)
	c.activate(other)
	c.api.mustAct(other.ID, "close", `{"reason":"cancelled"}`)
	assert.Equal(t, "active", c.api.mustAct(other.ID, "reopen", "").Status)
}

func TestPatientCanHaveTwoActivePlans(t *testing.T) {
	t.Parallel()
	c := newFixture(t).A
	one := c.api.plan("POST", "/api/v1/treatment-plans", c.body("general", c.fixed(c.doc, 1)), 201)
	two := c.api.plan("POST", "/api/v1/treatment-plans", c.body("orthodontics", c.fixed(c.install, 1)), 201)
	assert.Equal(t, 2, two.Number)
	c.activate(one)
	c.activate(two)

	w := c.api.do("GET", "/api/v1/treatment-plans?status=active&patient_id="+c.patient, "")
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	assert.Len(t, decode[[]plan](t, w), 2)
}

func TestListFilters(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	c, otherPatient := f.A, f.B.patient
	draft := c.api.plan("POST", "/api/v1/treatment-plans", c.body("general", c.fixed(c.doc, 1)), 201)
	active := c.api.plan("POST", "/api/v1/treatment-plans", c.body("general", c.fixed(c.doc, 1)), 201)
	c.activate(active)

	ids := func(query string) []string {
		w := c.api.do("GET", "/api/v1/treatment-plans"+query, "")
		require.Equal(t, http.StatusOK, w.Code, w.Body.String())
		var out []string
		for _, p := range decode[[]plan](t, w) {
			assert.Empty(t, p.Items) // a lista não traz itens
			out = append(out, p.ID)
		}
		return out
	}
	assert.Equal(t, []string{active.ID, draft.ID}, ids("")) // número mais novo primeiro
	assert.Equal(t, []string{draft.ID}, ids("?status=draft"))
	assert.Equal(t, []string{active.ID}, ids("?status=active"))
	assert.Empty(t, ids("?status=closed"))
	assert.Len(t, ids("?patient_id="+c.patient), 2)
	assert.Empty(t, ids("?patient_id="+otherPatient))

	for _, q := range []string{"?status=nope", "?patient_id=nope"} {
		assert.Equal(t, http.StatusUnprocessableEntity, c.api.do("GET", "/api/v1/treatment-plans"+q, "").Code, q)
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
		{"title required", fmt.Sprintf(`{"patient_id":%q,"dentist_id":%q,"title":"  "}`, c.patient, c.Dentist.ID), 422, "title"},
		{"unknown kind", fmt.Sprintf(`{"patient_id":%q,"dentist_id":%q,"title":"x","kind":"y"}`, c.patient, c.Dentist.ID), 422, "kind"},
		{"patient of another clinic", fmt.Sprintf(`{"patient_id":%q,"dentist_id":%q,"title":"x"}`, f.B.patient, c.Dentist.ID), 422, "patient_id"},
		{"dentist of another clinic", fmt.Sprintf(`{"patient_id":%q,"dentist_id":%q,"title":"x"}`, c.patient, f.B.Dentist.ID), 422, "dentist_id"},
		{"dentist must have the dentist role", fmt.Sprintf(`{"patient_id":%q,"dentist_id":%q,"title":"x"}`, c.patient, c.Reception.ID), 422, "dentist_id"},
		{"item dentist of another clinic", c.body("general", fmt.Sprintf(`{"procedure_id":%q,"item_type":"fixed","sessions":1,"dentist_id":%q}`, c.doc, f.B.Dentist.ID)), 422, "items[0].dentist_id"},
		{"procedure of another clinic", c.body("general", f.B.fixed(f.B.doc, 1)), 422, "items[0].procedure_id"},
		{"sessions 0", c.body("general", c.fixed(c.doc, 0)), 422, "items[0].sessions"},
		{"sessions 61", c.body("general", c.fixed(c.doc, 61)), 422, "items[0].sessions"},
		{"invalid tooth", c.body("general", fmt.Sprintf(`{"procedure_id":%q,"item_type":"fixed","sessions":1,"tooth":"99"}`, c.doc)), 422, "items[0].tooth"},
		{"discount above gross", c.body("general", fmt.Sprintf(`{"procedure_id":%q,"item_type":"fixed","sessions":1,"discount_cents":30001}`, c.doc)), 422, "items[0].discount_cents"},
		{"maintenance without interval", c.body("general", fmt.Sprintf(`{"procedure_id":%q,"item_type":"maintenance"}`, c.maint)), 422, "items[0].interval_days"},
		{"maintenance with sessions", c.body("general", fmt.Sprintf(`{"procedure_id":%q,"item_type":"maintenance","interval_days":30,"sessions":2}`, c.maint)), 422, "items[0].item_type"},
		{"unknown item type", c.body("general", fmt.Sprintf(`{"procedure_id":%q,"item_type":"x","sessions":1}`, c.doc)), 422, "items[0].item_type"},
		{"malformed json", `{`, 400, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := c.api.do("POST", "/api/v1/treatment-plans", tt.body)
			require.Equal(t, tt.status, w.Code, w.Body.String())
			if tt.field != "" {
				_, fields := errorCode(t, w)
				assert.Contains(t, fields, tt.field)
			}
		})
	}
	// Nada foi gravado.
	w := c.api.do("GET", "/api/v1/treatment-plans", "")
	assert.Empty(t, decode[[]plan](t, w))
}

func TestItemDentistIsOptional(t *testing.T) {
	t.Parallel()
	c := newFixture(t).A
	p := c.api.plan("POST", "/api/v1/treatment-plans", c.body("general",
		fmt.Sprintf(`{"procedure_id":%q,"item_type":"fixed","sessions":1,"dentist_id":%q}`, c.doc, c.Dentist.ID), c.fixed(c.removal, 1)), 201)
	assert.Equal(t, c.Dentist.ID.String(), *p.Items[0].DentistID)
	assert.Nil(t, p.Items[1].DentistID)
}

func TestItemTypeCannotChange(t *testing.T) {
	t.Parallel()
	c := newFixture(t).A
	p := c.api.plan("POST", "/api/v1/treatment-plans", c.body("general", c.fixed(c.doc, 1)), 201)

	w := c.api.do("PUT", "/api/v1/treatment-plans/"+p.ID+"/items/"+p.Items[0].ID, c.maintenance(30))

	assert.Equal(t, http.StatusUnprocessableEntity, w.Code, w.Body.String())
}

func TestNumberingPerClinic(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	for i := 1; i <= 2; i++ {
		assert.Equal(t, i, f.A.api.plan("POST", "/api/v1/treatment-plans", f.A.body("general"), 201).Number)
	}
	assert.Equal(t, 1, f.B.api.plan("POST", "/api/v1/treatment-plans", f.B.body("general"), 201).Number)
}

func TestRoles(t *testing.T) {
	t.Parallel()
	c := newFixture(t).A
	p := c.api.plan("POST", "/api/v1/treatment-plans", c.body("general", c.fixed(c.doc, 1)), 201)
	base := "/api/v1/treatment-plans/" + p.ID

	writes := []struct{ method, path, body string }{
		{"POST", "/api/v1/treatment-plans", c.body("general")},
		{"PUT", base, c.body("general")},
		{"POST", base + "/confirm", ""},
		{"POST", base + "/complete", ""},
		{"POST", base + "/close", `{"reason":"cancelled"}`},
		{"POST", base + "/reopen", ""},
		{"POST", base + "/items", c.fixed(c.doc, 1)},
		{"PUT", base + "/items/" + p.Items[0].ID, c.fixed(c.doc, 1)},
		{"DELETE", base + "/items/" + p.Items[0].ID, ""},
	}
	for _, role := range []struct {
		name string
		user testutil.User
	}{{"reception", c.Reception}} {
		for _, w := range writes {
			t.Run(role.name+" "+w.method+" "+w.path, func(t *testing.T) {
				got := c.api.as(role.user).do(w.method, w.path, w.body)
				assert.Equal(t, http.StatusForbidden, got.Code, got.Body.String())
			})
		}
	}
	// Todos os papéis leem; sem token, 401.
	for _, u := range []testutil.User{c.Admin, c.Dentist, c.Reception} {
		assert.Equal(t, http.StatusOK, c.api.as(u).do("GET", base, "").Code)
		assert.Equal(t, http.StatusOK, c.api.as(u).do("GET", "/api/v1/treatment-plans", "").Code)
	}
	assert.Equal(t, http.StatusUnauthorized, api{t: t, h: c.api.h}.do("GET", base, "").Code)
	// Admin e dentista escrevem.
	assert.Equal(t, http.StatusOK, c.api.as(c.Dentist).do("PUT", base, c.body("general")).Code)
	assert.Equal(t, http.StatusOK, c.api.as(c.Admin).do("PUT", base, c.body("general")).Code)
}

func TestTenantIsolation(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.A.orthodontics()
	f.A.api.mustAct(p.ID, "confirm", "")
	base := "/api/v1/treatment-plans/" + p.ID
	b := f.B.api

	for _, tt := range []struct{ method, path, body string }{
		{"GET", base, ""},
		{"PUT", base, f.B.body("general")},
		{"POST", base + "/confirm", ""},
		{"POST", base + "/complete", ""},
		{"POST", base + "/close", `{"reason":"cancelled"}`},
		{"POST", base + "/reopen", ""},
		{"POST", base + "/items", f.B.fixed(f.B.doc, 1)},
		{"PUT", base + "/items/" + p.Items[0].ID, f.B.fixed(f.B.doc, 1)},
		{"DELETE", base + "/items/" + p.Items[0].ID, ""},
		{"GET", base + "x", ""},
	} {
		w := b.do(tt.method, tt.path, tt.body)
		assert.Equal(t, http.StatusNotFound, w.Code, tt.method+" "+tt.path+": "+w.Body.String())
	}

	// A listagem da B não vê o plano da A, nem filtrando pelo paciente da A.
	for _, q := range []string{"", "?patient_id=" + f.A.patient} {
		w := b.do("GET", "/api/v1/treatment-plans"+q, "")
		require.Equal(t, http.StatusOK, w.Code)
		assert.Empty(t, decode[[]plan](t, w), q)
	}
	// A B não cria plano para paciente nem com dentista da A.
	w := b.do("POST", "/api/v1/treatment-plans", fmt.Sprintf(`{"patient_id":%q,"dentist_id":%q,"title":"x"}`, f.A.patient, f.B.Dentist.ID))
	assert.Equal(t, http.StatusUnprocessableEntity, w.Code)

	// Nada mudou na A.
	got := f.A.api.getPlan(p.ID)
	assert.Equal(t, "draft", got.Status)
	assert.Len(t, got.Items, 4)
	assert.Len(t, f.A.api.planQuotes(p.ID), 1)
}

func TestInvalidIDIsNotFound(t *testing.T) {
	t.Parallel()
	c := newFixture(t).A
	p := c.api.plan("POST", "/api/v1/treatment-plans", c.body("general", c.fixed(c.doc, 1)), 201)
	zero := "00000000-0000-0000-0000-000000000000"
	for _, path := range []string{
		"/api/v1/treatment-plans/" + p.ID + "/items/nope",
		"/api/v1/treatment-plans/" + p.ID + "/items/" + zero,
	} {
		assert.Equal(t, http.StatusNotFound, c.api.do("DELETE", path, "").Code, path)
	}
	assert.Equal(t, http.StatusNotFound, c.api.do("GET", "/api/v1/treatment-plans/nope", "").Code)
	assert.Equal(t, http.StatusNotFound, c.api.do("POST", "/api/v1/treatment-plans/nope/confirm", "").Code)
	assert.Equal(t, http.StatusNotFound, c.api.do("PUT", "/api/v1/treatment-plans/"+p.ID+"/items/"+zero, c.fixed(c.doc, 1)).Code)
}
