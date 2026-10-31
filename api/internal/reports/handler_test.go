//go:build integration

package reports_test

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

	"github.com/jardelkuhnen/odontoluna/api/internal/platform/br"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/logging"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/mail"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/testutil"
	"github.com/jardelkuhnen/odontoluna/api/internal/server"
)

type totals struct {
	ReceivedCents int64 `json:"received_cents"`
	RefundedCents int64 `json:"refunded_cents"`
	NetCents      int64 `json:"net_cents"`
}

type methodTotals struct {
	Method string `json:"method"`
	totals
}

type report struct {
	From string `json:"from"`
	To   string `json:"to"`
	totals
	ByMethod []methodTotals `json:"by_method"`
	Days     []struct {
		Date string `json:"date"`
		totals
		ByMethod []methodTotals `json:"by_method"`
	} `json:"days"`
}

type clinic struct {
	testutil.Tenant
	h       http.Handler
	patient string
	proc    string
}

func (c clinic) do(token, method, path, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)
	w := httptest.NewRecorder()
	c.h.ServeHTTP(w, req)
	return w
}

func (c clinic) admin(t *testing.T, method, path, body string, want int) []byte {
	t.Helper()
	w := c.do(c.Admin.Token, method, path, body)
	require.Equal(t, want, w.Code, w.Body.String())
	return w.Body.Bytes()
}

func (c clinic) id(t *testing.T, path, body string) string {
	t.Helper()
	var env struct{ Data struct{ ID string } }
	require.NoError(t, json.Unmarshal(c.admin(t, "POST", path, body, http.StatusCreated), &env))
	return env.Data.ID
}

// acceptedQuote cria um orçamento aceito de R$ 1.000,00.
func (c clinic) acceptedQuote(t *testing.T) string {
	t.Helper()
	q := c.id(t, "/api/v1/quotes", fmt.Sprintf(
		`{"patient_id":%q,"dentist_id":%q,"discount_cents":0,"items":[{"procedure_id":%q,"quantity":1,"discount_cents":0}]}`,
		c.patient, c.Dentist.ID, c.proc))
	c.admin(t, "POST", "/api/v1/quotes/"+q+"/present", "", http.StatusOK)
	c.admin(t, "POST", "/api/v1/quotes/"+q+"/accept", "", http.StatusOK)
	return q
}

func (c clinic) pay(t *testing.T, quote, method, paidAt string, amount int) string {
	t.Helper()
	return c.id(t, "/api/v1/payments", fmt.Sprintf(
		`{"quote_id":%q,"method":%q,"amount_cents":%d,"paid_at":%q}`, quote, method, amount, paidAt))
}

func (c clinic) received(t *testing.T, token, query string, want int) *httptest.ResponseRecorder {
	t.Helper()
	w := c.do(token, "GET", "/api/v1/reports/received"+query, "")
	require.Equal(t, want, w.Code, w.Body.String())
	return w
}

func newClinics(t *testing.T) (a, b clinic) {
	t.Helper()
	env := testutil.TwoClinics(t)
	h := server.New(testutil.Config(), logging.New(io.Discard), env.Pool, &mail.FakeSender{})
	setup := func(tn testutil.Tenant) clinic {
		c := clinic{Tenant: tn, h: h}
		c.patient = c.id(t, "/api/v1/patients", `{"full_name":"Paciente"}`)
		cat := c.id(t, "/api/v1/procedure-categories", `{"name":"Geral"}`)
		c.proc = c.id(t, "/api/v1/procedures", fmt.Sprintf(
			`{"category_id":%q,"name":"Implante","price_cents":100000,"duration_minutes":60}`, cat))
		return c
	}
	return setup(env.A), setup(env.B)
}

func TestReceivedAggregatesPaymentsAndRefunds(t *testing.T) {
	t.Parallel()
	c, _ := newClinics(t)
	quote := c.acceptedQuote(t)

	c.pay(t, quote, "pix", "2026-01-10", 30000)
	cash := c.pay(t, quote, "cash", "2026-01-10", 20000)
	c.pay(t, quote, "pix", "2026-01-11", 10000)
	c.pay(t, quote, "pix", "2026-02-01", 5000) // fora do período

	today := time.Now().In(br.SaoPaulo).Format("2006-01-02")
	c.admin(t, "POST", "/api/v1/payments/"+cash+"/refund", `{"amount_cents":5000,"reason":"duplicidade"}`, http.StatusCreated)

	w := c.received(t, c.Admin.Token, "?from=2026-01-10&to=2026-01-11", http.StatusOK)
	var env struct{ Data report }
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &env))
	got := env.Data
	assert.Equal(t, totals{60000, 0, 60000}, got.totals)
	require.Len(t, got.Days, 2)
	assert.Equal(t, "2026-01-10", got.Days[0].Date)
	assert.Equal(t, totals{50000, 0, 50000}, got.Days[0].totals)
	assert.Equal(t, []methodTotals{{"cash", totals{20000, 0, 20000}}, {"pix", totals{30000, 0, 30000}}}, got.Days[0].ByMethod)
	assert.Equal(t, "2026-01-11", got.Days[1].Date)

	// O estorno conta no dia em que foi lançado (hoje, no fuso da clínica).
	w = c.received(t, c.Admin.Token, "?from="+today+"&to="+today, http.StatusOK)
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &env))
	assert.Equal(t, totals{0, 5000, -5000}, env.Data.totals)
	assert.Equal(t, []methodTotals{{"cash", totals{0, 5000, -5000}}}, env.Data.ByMethod)

	// Período sem lançamentos: listas vazias, não null.
	w = c.received(t, c.Admin.Token, "?from=2025-01-01&to=2025-01-02", http.StatusOK)
	assert.Contains(t, w.Body.String(), `"days":[]`)
	assert.Contains(t, w.Body.String(), `"by_method":[]`)
}

func TestReceivedValidation(t *testing.T) {
	t.Parallel()
	c, _ := newClinics(t)
	for _, q := range []string{"", "?from=2026-01-01", "?from=x&to=2026-01-01", "?from=2026-02-01&to=2026-01-01", "?from=2024-01-01&to=2026-01-01"} {
		c.received(t, c.Admin.Token, q, http.StatusUnprocessableEntity)
	}
}

func TestReceivedRoles(t *testing.T) {
	t.Parallel()
	c, _ := newClinics(t)
	q := "?from=2026-01-01&to=2026-01-02"
	c.received(t, c.Dentist.Token, q, http.StatusForbidden)
	c.received(t, c.Reception.Token, q, http.StatusForbidden)
	req := httptest.NewRequest("GET", "/api/v1/reports/received"+q, nil)
	w := httptest.NewRecorder()
	c.h.ServeHTTP(w, req)
	assert.Equal(t, http.StatusUnauthorized, w.Code)
}

func TestReceivedIsolation(t *testing.T) {
	t.Parallel()
	a, b := newClinics(t)
	a.pay(t, a.acceptedQuote(t), "pix", "2026-01-10", 30000)

	w := b.received(t, b.Admin.Token, "?from=2026-01-01&to=2026-01-31", http.StatusOK)
	var env struct{ Data report }
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &env))
	assert.Equal(t, totals{}, env.Data.totals)
	assert.Empty(t, env.Data.Days)
	assert.Empty(t, env.Data.ByMethod)
}
