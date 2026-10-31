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
	"time"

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
	SessionsDone      int     `json:"sessions_done"`
	LastSessionAt     *string `json:"last_session_at"`
	Prices            []struct {
		ID         string `json:"id"`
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
	room    string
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
		c.room = a.createID("/api/v1/rooms", `{"name":"Sala 1","color":"#3366ff"}`)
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

// base é o início da primeira consulta de cada clínica.
var base = time.Date(2030, 3, 4, 12, 0, 0, 0, time.UTC)

// appointment agenda 30 minutos para o paciente, hours horas depois de base, e
// leva a consulta até o estado informado ("" = fica agendada).
func (c clinic) appointment(patient string, hours int, status string) string {
	c.api.t.Helper()
	start := base.Add(time.Duration(hours) * time.Hour)
	id := c.api.createID("/api/v1/appointments", fmt.Sprintf(
		`{"patient_id":%q,"dentist_id":%q,"room_id":%q,"starts_at":%q,"ends_at":%q}`,
		patient, c.Dentist.ID, c.room, start.Format(time.RFC3339), start.Add(30*time.Minute).Format(time.RFC3339)))
	steps := map[string][]string{
		"in_treatment": {"confirmed", "checked_in", "in_treatment"},
		"completed":    {"confirmed", "checked_in", "in_treatment", "completed"},
		"cancelled":    {"cancelled"},
	}[status]
	for _, st := range steps {
		w := c.api.do("POST", "/api/v1/appointments/"+id+"/status", fmt.Sprintf(`{"status":%q}`, st))
		require.Equal(c.api.t, http.StatusOK, w.Code, w.Body.String())
	}
	return id
}

type session struct {
	ID            string `json:"id"`
	ItemID        string `json:"item_id"`
	AppointmentID string `json:"appointment_id"`
	PerformedBy   string `json:"performed_by"`
	PerformedAt   string `json:"performed_at"`
}

func sessionsPath(plan string) string { return "/api/v1/treatment-plans/" + plan + "/sessions" }

func (a api) register(planID, itemID, appointmentID string) *httptest.ResponseRecorder {
	return a.do("POST", sessionsPath(planID), fmt.Sprintf(`{"item_id":%q,"appointment_id":%q}`, itemID, appointmentID))
}

func (a api) mustRegister(planID, itemID, appointmentID string) session {
	a.t.Helper()
	w := a.register(planID, itemID, appointmentID)
	require.Equal(a.t, http.StatusCreated, w.Code, w.Body.String())
	return decode[session](a.t, w)
}

// activePlan cria o plano de ortodontia e o deixa ativo.
func (c clinic) activePlan() plan {
	p := c.orthodontics()
	c.activate(p)
	return c.api.getPlan(p.ID)
}

func TestFixedItemProgressAndUndo(t *testing.T) {
	t.Parallel()
	c := newFixture(t).A
	p := c.api.plan("POST", "/api/v1/treatment-plans", c.body("general", c.fixed(c.doc, 2)), 201)
	c.activate(p)
	itemID := p.Items[0].ID
	first, second, third := c.appointment(c.patient, 0, "in_treatment"), c.appointment(c.patient, 1, "completed"), c.appointment(c.patient, 2, "in_treatment")

	s1 := c.api.mustRegister(p.ID, itemID, first)
	assert.Equal(t, itemID, s1.ItemID)
	assert.Equal(t, first, s1.AppointmentID)
	assert.Equal(t, c.Admin.ID.String(), s1.PerformedBy)
	got := c.api.getPlan(p.ID).Items[0]
	assert.Equal(t, 1, got.SessionsDone)
	assert.False(t, got.Done)

	// A mesma consulta não repete o item.
	assert.Equal(t, http.StatusConflict, c.api.register(p.ID, itemID, first).Code)

	// Chegando às sessões previstas o item fica feito, e não aceita mais.
	s2 := c.api.mustRegister(p.ID, itemID, second)
	got = c.api.getPlan(p.ID).Items[0]
	assert.Equal(t, 2, got.SessionsDone)
	assert.True(t, got.Done)
	assert.Equal(t, http.StatusConflict, c.api.register(p.ID, itemID, third).Code)

	// Cada sessão gerou a linha do que foi feito na consulta, ligada ao item.
	rows := c.api.performed(second)
	require.Len(t, rows, 1)
	assert.Equal(t, itemID, *rows[0].PlanItemID)
	assert.Equal(t, p.Items[0].ProcedureID, rows[0].ProcedureID)
	assert.EqualValues(t, 1, rows[0].Quantity)

	// Desfazer volta o item a pendente e libera a vaga.
	w := c.api.do("DELETE", sessionsPath(p.ID)+"/"+s2.ID, "")
	require.Equal(t, http.StatusNoContent, w.Code, w.Body.String())
	got = c.api.getPlan(p.ID).Items[0]
	assert.Equal(t, 1, got.SessionsDone)
	assert.False(t, got.Done)
	assert.Empty(t, c.api.performed(second), "desfazer a sessão remove a linha da consulta")
	assert.Len(t, c.api.performed(first), 1, "a sessão que ficou mantém a sua")
	c.api.mustRegister(p.ID, itemID, third)
	assert.True(t, c.api.getPlan(p.ID).Items[0].Done)

	// Desfazer de novo a mesma sessão: não existe mais.
	assert.Equal(t, http.StatusNotFound, c.api.do("DELETE", sessionsPath(p.ID)+"/"+s2.ID, "").Code)
}

func TestMaintenanceProgress(t *testing.T) {
	t.Parallel()
	c := newFixture(t).A
	p := c.activePlan()
	maint := p.Items[3]
	require.Equal(t, "maintenance", maint.ItemType)

	var last string
	for i := range 6 {
		last = c.appointment(c.patient, i, "completed")
		c.api.mustRegister(p.ID, maint.ID, last)
	}

	got := c.api.getPlan(p.ID).Items[3]
	assert.Equal(t, 6, got.SessionsDone)
	assert.False(t, got.Done) // manutenção nunca fica feita
	require.NotNil(t, got.LastSessionAt)

	w := c.api.do("GET", sessionsPath(p.ID), "")
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	assert.Len(t, decode[[]session](t, w), 6)
	w = c.api.do("GET", sessionsPath(p.ID)+"?appointment_id="+last, "")
	list := decode[[]session](t, w)
	require.Len(t, list, 1)
	assert.Equal(t, last, list[0].AppointmentID)
	assert.Equal(t, http.StatusUnprocessableEntity, c.api.do("GET", sessionsPath(p.ID)+"?appointment_id=x", "").Code)
}

func TestSessionRules(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	c := f.A
	p := c.activePlan()
	itemID := p.Items[0].ID
	other := c.api.createID("/api/v1/patients", `{"full_name":"Outro Paciente"}`)
	otherPlan := c.api.plan("POST", "/api/v1/treatment-plans", c.body("general", c.fixed(c.doc, 1)), 201)

	tests := []struct {
		name        string
		plan, item  string
		appointment string
		status      int
		field       string
	}{
		{"appointment of another patient", p.ID, itemID, c.appointment(other, 0, "in_treatment"), 422, "appointment_id"},
		{"appointment of another clinic", p.ID, itemID, f.B.appointment(f.B.patient, 0, "in_treatment"), 422, "appointment_id"},
		{"appointment still scheduled", p.ID, itemID, c.appointment(c.patient, 1, ""), 422, "appointment_id"},
		{"appointment cancelled", p.ID, itemID, c.appointment(c.patient, 2, "cancelled"), 422, "appointment_id"},
		{"appointment does not exist", p.ID, itemID, "00000000-0000-0000-0000-000000000000", 422, "appointment_id"},
		{"item of another plan", p.ID, otherPlan.Items[0].ID, c.appointment(c.patient, 3, "in_treatment"), 404, ""},
		{"item of another clinic", p.ID, f.B.orthodontics().Items[0].ID, c.appointment(c.patient, 4, "in_treatment"), 404, ""},
		{"plan not active (draft)", otherPlan.ID, otherPlan.Items[0].ID, c.appointment(c.patient, 5, "in_treatment"), 409, ""},
		{"plan of another clinic", f.B.orthodontics().ID, itemID, c.appointment(c.patient, 6, "in_treatment"), 404, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := c.api.register(tt.plan, tt.item, tt.appointment)
			require.Equal(t, tt.status, w.Code, w.Body.String())
			if tt.field != "" {
				_, fields := errorCode(t, w)
				assert.Contains(t, fields, tt.field)
			}
		})
	}
	// Nenhuma das tentativas gravou sessão.
	w := c.api.do("GET", sessionsPath(p.ID), "")
	assert.Empty(t, decode[[]session](t, w))

	// Plano concluído ou encerrado não registra nem desfaz.
	ok := c.appointment(c.patient, 7, "in_treatment")
	s := c.api.mustRegister(p.ID, itemID, ok)
	c.api.mustAct(p.ID, "close", `{"reason":"cancelled"}`)
	assert.Equal(t, http.StatusConflict, c.api.register(p.ID, p.Items[1].ID, ok).Code)
	assert.Equal(t, http.StatusConflict, c.api.do("DELETE", sessionsPath(p.ID)+"/"+s.ID, "").Code)

	// Corpo inválido.
	assert.Equal(t, http.StatusUnprocessableEntity, c.api.do("POST", sessionsPath(p.ID), `{"item_id":"x","appointment_id":"y"}`).Code)
}

func TestReceptionRegistersAndUndoesSessionButCannotEditPlan(t *testing.T) {
	t.Parallel()
	c := newFixture(t).A
	p := c.activePlan()
	reception := c.api.as(c.Reception)
	appt := c.appointment(c.patient, 0, "in_treatment")

	s := reception.mustRegister(p.ID, p.Items[0].ID, appt)
	assert.Equal(t, c.Reception.ID.String(), s.PerformedBy)
	assert.Equal(t, http.StatusOK, reception.do("GET", sessionsPath(p.ID), "").Code)
	assert.Equal(t, http.StatusNoContent, reception.do("DELETE", sessionsPath(p.ID)+"/"+s.ID, "").Code)

	base := "/api/v1/treatment-plans/" + p.ID
	for _, w := range []struct{ method, path, body string }{
		{"PUT", base, c.body("general")},
		{"POST", base + "/items", c.fixed(c.doc, 1)},
		{"POST", base + "/items/" + p.Items[3].ID + "/maintenance-prices", `{"price_cents":22000,"starts_on":"2099-01-01"}`},
		{"DELETE", base + "/items/" + p.Items[3].ID + "/maintenance-prices/" + p.Items[3].Prices[0].ID, ""},
		{"POST", base + "/close", `{"reason":"cancelled"}`},
	} {
		got := reception.do(w.method, w.path, w.body)
		assert.Equal(t, http.StatusForbidden, got.Code, w.method+" "+w.path)
	}
	// Sem token, 401.
	assert.Equal(t, http.StatusUnauthorized, api{t: t, h: c.api.h}.register(p.ID, p.Items[0].ID, appt).Code)
	// O dentista também registra.
	assert.Equal(t, http.StatusCreated, c.api.as(c.Dentist).register(p.ID, p.Items[0].ID, appt).Code)
}

func TestMaintenancePriceAdjustment(t *testing.T) {
	t.Parallel()
	c := newFixture(t).A
	p := c.activePlan()
	m := p.Items[3]
	accepted := c.api.planQuotes(p.ID)[0]
	require.Equal(t, "accepted", accepted.Status)
	path := "/api/v1/treatment-plans/" + p.ID + "/items/" + m.ID + "/maintenance-prices"

	// Reajuste futuro: entra no histórico, o preço vigente de hoje não muda.
	got := c.api.plan("POST", path, `{"price_cents":22000,"starts_on":"2099-01-01"}`, 201)
	item := got.Items[3]
	assert.EqualValues(t, 20000, *item.CurrentPriceCents)
	require.Len(t, item.Prices, 2)
	assert.EqualValues(t, 22000, item.Prices[1].PriceCents)
	assert.Equal(t, "2099-01-01", item.Prices[1].StartsOn)

	// O orçamento aceito não muda e nenhum orçamento novo nasce.
	assert.Equal(t, []quote{accepted}, c.api.planQuotes(p.ID))

	// Reajuste que começa hoje vale já.
	today := time.Now().In(time.FixedZone("BRT", -3*3600)).Format("2006-01-02")
	w := c.api.do("POST", path, fmt.Sprintf(`{"price_cents":21000,"starts_on":%q}`, today))
	assert.Equal(t, http.StatusConflict, w.Code, "a data de hoje já tem o preço inicial")
	tomorrow := time.Now().Add(48 * time.Hour).Format("2006-01-02")
	c.api.plan("POST", path, fmt.Sprintf(`{"price_cents":21000,"starts_on":%q}`, tomorrow), 201)

	// Mesma data de início: conflito.
	assert.Equal(t, http.StatusConflict, c.api.do("POST", path, `{"price_cents":23000,"starts_on":"2099-01-01"}`).Code)

	// Validação: passado, preço zero, data malformada, item fixo.
	for name, body := range map[string]string{
		"past date":     `{"price_cents":22000,"starts_on":"2020-01-01"}`,
		"zero price":    `{"price_cents":0,"starts_on":"2099-02-01"}`,
		"price too big": `{"price_cents":100000001,"starts_on":"2099-02-01"}`,
		"bad date":      `{"price_cents":22000,"starts_on":"01/01/2099"}`,
		"missing date":  `{"price_cents":22000}`,
	} {
		assert.Equal(t, http.StatusUnprocessableEntity, c.api.do("POST", path, body).Code, name)
	}
	fixedPath := "/api/v1/treatment-plans/" + p.ID + "/items/" + p.Items[0].ID + "/maintenance-prices"
	w = c.api.do("POST", fixedPath, `{"price_cents":22000,"starts_on":"2099-03-01"}`)
	assert.Equal(t, http.StatusUnprocessableEntity, w.Code)
	code, _ := errorCode(t, w)
	assert.Equal(t, "not_maintenance", code)

	// Só apaga reajuste com data futura: o preço inicial (hoje) fica.
	require.Len(t, c.api.getPlan(p.ID).Items[3].Prices, 3)
	var future string
	for _, pr := range decodePrices(t, c, p.ID) {
		if pr.StartsOn == "2099-01-01" {
			future = pr.ID
		}
		if pr.StartsOn == today {
			assert.Equal(t, http.StatusConflict, c.api.do("DELETE", path+"/"+pr.ID, "").Code, "preço de hoje não se apaga")
		}
	}
	require.NotEmpty(t, future)
	w = c.api.do("DELETE", path+"/"+future, "")
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	assert.Len(t, decode[plan](t, w).Items[3].Prices, 2)
	assert.Equal(t, http.StatusNotFound, c.api.do("DELETE", path+"/"+future, "").Code)
	assert.Equal(t, http.StatusNotFound, c.api.do("DELETE", path+"/nope", "").Code)

	// Plano encerrado não aceita reajuste.
	c.api.mustAct(p.ID, "close", `{"reason":"abandoned"}`)
	assert.Equal(t, http.StatusConflict, c.api.do("POST", path, `{"price_cents":22000,"starts_on":"2099-05-01"}`).Code)
}

type priceRow struct {
	ID       string `json:"id"`
	StartsOn string `json:"starts_on"`
}

// decodePrices lê o histórico com os ids, que o tipo item dos testes não traz.
func decodePrices(t *testing.T, c clinic, planID string) []priceRow {
	t.Helper()
	w := c.api.do("GET", "/api/v1/treatment-plans/"+planID, "")
	var env struct {
		Data struct {
			Items []struct {
				ItemType string     `json:"item_type"`
				Prices   []priceRow `json:"prices"`
			} `json:"items"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &env))
	for _, it := range env.Data.Items {
		if it.ItemType == "maintenance" {
			return it.Prices
		}
	}
	return nil
}

func TestSessionAndPriceTenantIsolation(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.A.activePlan()
	appt := f.A.appointment(f.A.patient, 0, "in_treatment")
	s := f.A.api.mustRegister(p.ID, p.Items[0].ID, appt)
	base := "/api/v1/treatment-plans/" + p.ID
	b := f.B.api

	for _, tt := range []struct{ method, path, body string }{
		{"GET", sessionsPath(p.ID), ""},
		{"POST", sessionsPath(p.ID), fmt.Sprintf(`{"item_id":%q,"appointment_id":%q}`, p.Items[1].ID, appt)},
		{"DELETE", sessionsPath(p.ID) + "/" + s.ID, ""},
		{"POST", base + "/items/" + p.Items[3].ID + "/maintenance-prices", `{"price_cents":22000,"starts_on":"2099-01-01"}`},
		{"DELETE", base + "/items/" + p.Items[3].ID + "/maintenance-prices/" + p.Items[3].Prices[0].ID, ""},
	} {
		w := b.do(tt.method, tt.path, tt.body)
		assert.Equal(t, http.StatusNotFound, w.Code, tt.method+" "+tt.path+": "+w.Body.String())
	}
	// A sessão e o histórico da A continuam intactos.
	got := f.A.api.getPlan(p.ID)
	assert.Equal(t, 1, got.Items[0].SessionsDone)
	assert.Len(t, got.Items[3].Prices, 1)
	// A recepção da B também não alcança a A.
	assert.Equal(t, http.StatusNotFound, b.as(f.B.Reception).do("DELETE", sessionsPath(p.ID)+"/"+s.ID, "").Code)
}

type performedRow struct {
	ProcedureID string  `json:"procedure_id"`
	PlanItemID  *string `json:"plan_item_id"`
	Quantity    float64 `json:"quantity"`
}

func (a api) performed(appointment string) []performedRow {
	a.t.Helper()
	w := a.do("GET", "/api/v1/appointments/"+appointment+"/procedures", "")
	require.Equal(a.t, http.StatusOK, w.Code, w.Body.String())
	return decode[[]performedRow](a.t, w)
}

func TestManualProceduresSurviveSessionsAndViceVersa(t *testing.T) {
	t.Parallel()
	c := newFixture(t).A
	p := c.activePlan()
	appt := c.appointment(c.patient, 0, "in_treatment")
	s := c.api.mustRegister(p.ID, p.Items[0].ID, appt)

	// O PUT da consulta troca só as linhas manuais; a da sessão fica.
	w := c.api.do("PUT", "/api/v1/appointments/"+appt+"/procedures", fmt.Sprintf(`{"items":[{"procedure_id":%q,"quantity":2}]}`, c.doc))
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	rows := c.api.performed(appt)
	require.Len(t, rows, 2)
	var withItem int
	for _, r := range rows {
		if r.PlanItemID != nil {
			withItem++
		}
	}
	assert.Equal(t, 1, withItem)
	require.Equal(t, http.StatusOK, c.api.do("PUT", "/api/v1/appointments/"+appt+"/procedures", `{"items":[]}`).Code)
	assert.Len(t, c.api.performed(appt), 1, "limpar as manuais não apaga a da sessão")

	// Desfazer a sessão remove só a linha dela.
	require.Equal(t, http.StatusNoContent, c.api.do("DELETE", sessionsPath(p.ID)+"/"+s.ID, "").Code)
	assert.Empty(t, c.api.performed(appt))
}

func TestFailedSessionLeavesNoProcedureRow(t *testing.T) {
	t.Parallel()
	c := newFixture(t).A
	p := c.activePlan()
	scheduled := c.appointment(c.patient, 0, "")

	w := c.api.register(p.ID, p.Items[0].ID, scheduled)

	require.Equal(t, http.StatusUnprocessableEntity, w.Code)
	assert.Empty(t, c.api.performed(scheduled))
}
