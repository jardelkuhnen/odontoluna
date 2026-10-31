//go:build integration

package payments_test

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

type payment struct {
	ID           string  `json:"id"`
	PatientID    string  `json:"patient_id"`
	QuoteID      string  `json:"quote_id"`
	Kind         string  `json:"kind"`
	Method       string  `json:"method"`
	Installments *int    `json:"installments"`
	AmountCents  int64   `json:"amount_cents"`
	PaidAt       string  `json:"paid_at"`
	RefundOfID   *string `json:"refund_of_id"`
	Reason       *string `json:"reason"`
}

type balance struct {
	TotalCents    int64 `json:"total_cents"`
	PaidCents     int64 `json:"paid_cents"`
	RefundedCents int64 `json:"refunded_cents"`
	DueCents      int64 `json:"due_cents"`
}

type statement struct {
	Payments []payment `json:"payments"`
	Quotes   []struct {
		QuoteID string `json:"quote_id"`
		Number  int    `json:"number"`
		balance
	} `json:"quotes"`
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

func errorCode(t *testing.T, w *httptest.ResponseRecorder) string {
	t.Helper()
	var env struct{ Error struct{ Code string } }
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &env), w.Body.String())
	return env.Error.Code
}

func (a api) createID(path, body string) string {
	a.t.Helper()
	w := a.do("POST", path, body)
	require.Equal(a.t, http.StatusCreated, w.Code, w.Body.String())
	return decode[struct{ ID string }](a.t, w).ID
}

// clinic é uma clínica com um paciente e um orçamento aceito de R$ 1.000,00.
type clinic struct {
	testutil.Tenant
	api      api
	patient  string
	proc     string // Implante, R$ 1.000,00
	accepted string // total 100000
}

type fixture struct {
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
		c.proc = a.createID("/api/v1/procedures", fmt.Sprintf(
			`{"category_id":%q,"name":"Implante","price_cents":100000,"duration_minutes":60}`, cat))
		c.accepted = c.newQuote(t, "accept")
		return c
	}
	return fixture{A: setup(env.A), B: setup(env.B)}
}

// newQuote cria um orçamento de R$ 1.000,00 e o leva até o estado final
// pedido: "draft", "present" (apresentado) ou "accept" (aceito).
func (c clinic) newQuote(t *testing.T, until string) string {
	t.Helper()
	id := c.api.createID("/api/v1/quotes", fmt.Sprintf(
		`{"patient_id":%q,"dentist_id":%q,"discount_cents":0,"items":[{"procedure_id":%q,"quantity":1,"discount_cents":0}]}`,
		c.patient, c.Dentist.ID, c.proc))
	for _, step := range []string{"present", "accept"} {
		if until == "draft" {
			break
		}
		w := c.api.do("POST", "/api/v1/quotes/"+id+"/"+step, "")
		require.Equal(t, http.StatusOK, w.Code, w.Body.String())
		if step == until {
			break
		}
	}
	return id
}

func (c clinic) payBody(quote, method string, amount int) string {
	return fmt.Sprintf(`{"quote_id":%q,"method":%q,"amount_cents":%d,"paid_at":"2026-10-30"}`, quote, method, amount)
}

func (c clinic) pay(t *testing.T, quote string, amount int) payment {
	t.Helper()
	w := c.api.do("POST", "/api/v1/payments", c.payBody(quote, "pix", amount))
	require.Equal(t, http.StatusCreated, w.Code, w.Body.String())
	return decode[payment](t, w)
}

func (c clinic) refund(id string, amount int) *httptest.ResponseRecorder {
	return c.api.do("POST", "/api/v1/payments/"+id+"/refund", fmt.Sprintf(`{"amount_cents":%d,"reason":"duplicidade"}`, amount))
}

func (c clinic) balance(t *testing.T, quote string) balance {
	t.Helper()
	w := c.api.do("GET", "/api/v1/quotes/"+quote+"/balance", "")
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	return decode[balance](t, w)
}

func TestPayAndBalance(t *testing.T) {
	t.Parallel()
	c := newFixture(t).A

	assert.Equal(t, balance{TotalCents: 100000, DueCents: 100000}, c.balance(t, c.accepted))

	p := c.pay(t, c.accepted, 30000)
	assert.Equal(t, "payment", p.Kind)
	assert.Equal(t, "pix", p.Method)
	assert.Equal(t, "2026-10-30", p.PaidAt)
	assert.Equal(t, c.patient, p.PatientID)
	assert.Nil(t, p.RefundOfID)
	assert.Nil(t, p.Installments)
	assert.Equal(t, balance{100000, 30000, 0, 70000}, c.balance(t, c.accepted))

	c.pay(t, c.accepted, 70000)
	assert.Equal(t, balance{100000, 100000, 0, 0}, c.balance(t, c.accepted))
}

func TestPayCreditCardInstallments(t *testing.T) {
	t.Parallel()
	c := newFixture(t).A

	w := c.api.do("POST", "/api/v1/payments", fmt.Sprintf(
		`{"quote_id":%q,"method":"credit_card","installments":6,"amount_cents":60000,"paid_at":"2026-10-30"}`, c.accepted))
	require.Equal(t, http.StatusCreated, w.Code, w.Body.String())
	got := decode[payment](t, w)
	require.NotNil(t, got.Installments)
	assert.Equal(t, 6, *got.Installments)

	w = c.api.do("POST", "/api/v1/payments", fmt.Sprintf(
		`{"quote_id":%q,"method":"pix","installments":2,"amount_cents":100,"paid_at":"2026-10-30"}`, c.accepted))
	assert.Equal(t, http.StatusUnprocessableEntity, w.Code, w.Body.String())
	assert.Equal(t, "validation_error", errorCode(t, w))
}

func TestPayRules(t *testing.T) {
	t.Parallel()
	c := newFixture(t).A
	draft := c.newQuote(t, "draft")
	presented := c.newQuote(t, "present")

	tests := []struct {
		name       string
		body       string
		wantStatus int
		wantCode   string
	}{
		{"acima do saldo", c.payBody(c.accepted, "pix", 100001), 422, "amount_exceeds_due"},
		{"orçamento em rascunho", c.payBody(draft, "pix", 100), 409, "conflict"},
		{"orçamento apresentado", c.payBody(presented, "pix", 100), 409, "conflict"},
		{"orçamento inexistente", c.payBody("00000000-0000-4000-8000-000000000000", "pix", 100), 404, "not_found"},
		{"valor zero", c.payBody(c.accepted, "pix", 0), 422, "validation_error"},
		{"valor negativo", c.payBody(c.accepted, "pix", -5), 422, "validation_error"},
		{"forma inválida", c.payBody(c.accepted, "cheque", 100), 422, "validation_error"},
		{"data inválida", fmt.Sprintf(`{"quote_id":%q,"method":"pix","amount_cents":100,"paid_at":"30/10/2026"}`, c.accepted), 422, "validation_error"},
		{"sem corpo", `{}`, 422, "validation_error"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := c.api.do("POST", "/api/v1/payments", tt.body)
			assert.Equal(t, tt.wantStatus, w.Code, w.Body.String())
			assert.Equal(t, tt.wantCode, errorCode(t, w))
		})
	}
	assert.Equal(t, balance{TotalCents: 100000, DueCents: 100000}, c.balance(t, c.accepted), "nada foi gravado")
}

func TestMultiplePartialRefunds(t *testing.T) {
	t.Parallel()
	c := newFixture(t).A
	p := c.pay(t, c.accepted, 60000)

	w := c.refund(p.ID, 10000)
	require.Equal(t, http.StatusCreated, w.Code, w.Body.String())
	r := decode[payment](t, w)
	assert.Equal(t, "refund", r.Kind)
	assert.Equal(t, "pix", r.Method, "herda a forma de pagamento")
	assert.Equal(t, p.ID, *r.RefundOfID)
	assert.Equal(t, "duplicidade", *r.Reason)
	assert.EqualValues(t, 10000, r.AmountCents)
	assert.Equal(t, balance{100000, 60000, 10000, 50000}, c.balance(t, c.accepted))

	require.Equal(t, http.StatusCreated, c.refund(p.ID, 20000).Code)
	require.Equal(t, http.StatusCreated, c.refund(p.ID, 30000).Code, "completa o valor pago")
	assert.Equal(t, balance{100000, 60000, 60000, 100000}, c.balance(t, c.accepted))

	w = c.refund(p.ID, 1)
	assert.Equal(t, http.StatusUnprocessableEntity, w.Code, w.Body.String())
	assert.Equal(t, "amount_exceeds_paid", errorCode(t, w))
}

func TestRefundRules(t *testing.T) {
	t.Parallel()
	c := newFixture(t).A
	p := c.pay(t, c.accepted, 5000)
	other := c.pay(t, c.accepted, 5000)
	r := decode[payment](t, c.refund(p.ID, 1000))

	tests := []struct {
		name       string
		path, body string
		wantStatus int
		wantCode   string
	}{
		{"acima do pago", p.ID, `{"amount_cents":4001,"reason":"x"}`, 422, "amount_exceeds_paid"},
		{"sem motivo", p.ID, `{"amount_cents":100}`, 422, "validation_error"},
		{"motivo em branco", p.ID, `{"amount_cents":100,"reason":"   "}`, 422, "validation_error"},
		{"valor zero", p.ID, `{"amount_cents":0,"reason":"x"}`, 422, "validation_error"},
		{"estorno de estorno", r.ID, `{"amount_cents":100,"reason":"x"}`, 409, "conflict"},
		{"pagamento inexistente", "00000000-0000-4000-8000-000000000000", `{"amount_cents":100,"reason":"x"}`, 404, "not_found"},
		{"id malformado", "abc", `{"amount_cents":100,"reason":"x"}`, 404, "not_found"},
		{"limite é por pagamento", other.ID, `{"amount_cents":5000,"reason":"x"}`, 201, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := c.api.do("POST", "/api/v1/payments/"+tt.path+"/refund", tt.body)
			assert.Equal(t, tt.wantStatus, w.Code, w.Body.String())
			if tt.wantCode != "" {
				assert.Equal(t, tt.wantCode, errorCode(t, w))
			}
		})
	}
}

func TestRefundRestoresDueSoPaymentFitsAgain(t *testing.T) {
	t.Parallel()
	c := newFixture(t).A
	p := c.pay(t, c.accepted, 100000)
	w := c.api.do("POST", "/api/v1/payments", c.payBody(c.accepted, "pix", 1))
	require.Equal(t, http.StatusUnprocessableEntity, w.Code)

	require.Equal(t, http.StatusCreated, c.refund(p.ID, 40000).Code)
	c.pay(t, c.accepted, 40000)
	assert.Equal(t, balance{100000, 140000, 40000, 0}, c.balance(t, c.accepted))
}

func TestConcurrentPaymentsNeverExceedTotal(t *testing.T) {
	t.Parallel()
	c := newFixture(t).A

	const workers = 8 // cada um pede R$ 300,00; só 3 cabem nos R$ 1.000,00
	codes := make([]int, workers)
	var wg sync.WaitGroup
	for i := range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			codes[i] = c.api.do("POST", "/api/v1/payments", c.payBody(c.accepted, "pix", 30000)).Code
		}()
	}
	wg.Wait()

	created := 0
	for _, code := range codes {
		if code == http.StatusCreated {
			created++
		} else {
			assert.Equal(t, http.StatusUnprocessableEntity, code)
		}
	}
	assert.Equal(t, 3, created)
	assert.Equal(t, balance{100000, 90000, 0, 10000}, c.balance(t, c.accepted))
}

func TestConcurrentRefundsNeverExceedPaid(t *testing.T) {
	t.Parallel()
	c := newFixture(t).A
	p := c.pay(t, c.accepted, 50000)

	const workers = 8 // cada um estorna R$ 200,00; só 2 cabem nos R$ 500,00 (4 × 200 > 500)
	codes := make([]int, workers)
	var wg sync.WaitGroup
	for i := range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			codes[i] = c.refund(p.ID, 20000).Code
		}()
	}
	wg.Wait()

	created := 0
	for _, code := range codes {
		if code == http.StatusCreated {
			created++
		}
	}
	assert.Equal(t, 2, created)
	assert.Equal(t, balance{100000, 50000, 40000, 90000}, c.balance(t, c.accepted))
}

func TestStatement(t *testing.T) {
	t.Parallel()
	c := newFixture(t).A
	second := c.newQuote(t, "accept")
	c.newQuote(t, "present") // não aceito: fora do extrato
	p := c.pay(t, c.accepted, 40000)
	require.Equal(t, http.StatusCreated, c.refund(p.ID, 10000).Code)
	c.pay(t, second, 25000)

	w := c.api.do("GET", "/api/v1/patients/"+c.patient+"/statement", "")
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	s := decode[statement](t, w)

	require.Len(t, s.Payments, 3)
	kinds := map[string]int{}
	for _, e := range s.Payments {
		kinds[e.Kind]++
	}
	assert.Equal(t, map[string]int{"payment": 2, "refund": 1}, kinds)
	require.Len(t, s.Quotes, 2)
	assert.Equal(t, c.accepted, s.Quotes[1].QuoteID) // número mais novo primeiro
	assert.Equal(t, balance{100000, 40000, 10000, 70000}, s.Quotes[1].balance)
	assert.Equal(t, second, s.Quotes[0].QuoteID)
	assert.Equal(t, balance{100000, 25000, 0, 75000}, s.Quotes[0].balance)

	w = c.api.do("GET", "/api/v1/patients/"+c.patient+"/statement", "")
	require.Equal(t, http.StatusOK, w.Code)
}

func TestStatementEmpty(t *testing.T) {
	t.Parallel()
	c := newFixture(t).A
	patient := c.api.createID("/api/v1/patients", `{"full_name":"Sem Pagamentos"}`)

	w := c.api.do("GET", "/api/v1/patients/"+patient+"/statement", "")
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	assert.JSONEq(t, `{"data":{"payments":[],"quotes":[],"visit_charges":[]}}`, w.Body.String())
}

func TestRoles(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	c := f.A
	p := c.pay(t, c.accepted, 1000)

	tests := []struct {
		name       string
		user       testutil.User
		method     string
		path, body string
		want       int
	}{
		{"admin paga", c.Admin, "POST", "/api/v1/payments", c.payBody(c.accepted, "cash", 100), 201},
		{"recepção paga", c.Reception, "POST", "/api/v1/payments", c.payBody(c.accepted, "cash", 100), 201},
		{"dentista não paga", c.Dentist, "POST", "/api/v1/payments", c.payBody(c.accepted, "cash", 100), 403},
		{"recepção estorna", c.Reception, "POST", "/api/v1/payments/" + p.ID + "/refund", `{"amount_cents":100,"reason":"x"}`, 201},
		{"admin estorna", c.Admin, "POST", "/api/v1/payments/" + p.ID + "/refund", `{"amount_cents":100,"reason":"x"}`, 201},
		{"dentista não estorna", c.Dentist, "POST", "/api/v1/payments/" + p.ID + "/refund", `{"amount_cents":100,"reason":"x"}`, 403},
		{"dentista lê saldo", c.Dentist, "GET", "/api/v1/quotes/" + c.accepted + "/balance", "", 200},
		{"recepção lê saldo", c.Reception, "GET", "/api/v1/quotes/" + c.accepted + "/balance", "", 200},
		{"dentista lê extrato", c.Dentist, "GET", "/api/v1/patients/" + c.patient + "/statement", "", 200},
		{"recepção lê extrato", c.Reception, "GET", "/api/v1/patients/" + c.patient + "/statement", "", 200},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := c.api.as(tt.user).do(tt.method, tt.path, tt.body)
			assert.Equal(t, tt.want, w.Code, w.Body.String())
		})
	}

	t.Run("sem token", func(t *testing.T) {
		w := c.api.as(testutil.User{}).do("GET", "/api/v1/quotes/"+c.accepted+"/balance", "")
		assert.Equal(t, http.StatusUnauthorized, w.Code)
	})
}

func TestTenantIsolation(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	a, b := f.A, f.B
	p := a.pay(t, a.accepted, 10000)

	// B não paga, estorna, lê saldo nem extrato da A.
	w := b.api.do("POST", "/api/v1/payments", a.payBody(a.accepted, "pix", 100))
	assert.Equal(t, http.StatusNotFound, w.Code, w.Body.String())
	assert.Equal(t, http.StatusNotFound, b.refund(p.ID, 100).Code)
	assert.Equal(t, http.StatusNotFound, b.api.do("GET", "/api/v1/quotes/"+a.accepted+"/balance", "").Code)
	assert.Equal(t, http.StatusNotFound, b.api.do("GET", "/api/v1/patients/"+a.patient+"/statement", "").Code)

	// O extrato de B só tem o que é de B.
	b.pay(t, b.accepted, 777)
	s := decode[statement](t, b.api.do("GET", "/api/v1/patients/"+b.patient+"/statement", ""))
	require.Len(t, s.Payments, 1)
	assert.EqualValues(t, 777, s.Payments[0].AmountCents)
	require.Len(t, s.Quotes, 1)
	assert.Equal(t, b.accepted, s.Quotes[0].QuoteID)

	// A não foi alterada.
	assert.Equal(t, balance{100000, 10000, 0, 90000}, a.balance(t, a.accepted))
}

func TestLedgerIsAppendOnly(t *testing.T) {
	t.Parallel()
	env := testutil.TwoClinics(t)
	h := server.New(testutil.Config(), logging.New(io.Discard), env.Pool, &mail.FakeSender{})
	a := api{t: t, h: h, token: env.A.Admin.Token}
	c := clinic{Tenant: env.A, api: a}
	c.patient = a.createID("/api/v1/patients", `{"full_name":"Paciente"}`)
	cat := a.createID("/api/v1/procedure-categories", `{"name":"Geral"}`)
	c.proc = a.createID("/api/v1/procedures", fmt.Sprintf(
		`{"category_id":%q,"name":"Implante","price_cents":100000,"duration_minutes":60}`, cat))
	c.accepted = c.newQuote(t, "accept")
	p := c.pay(t, c.accepted, 1000)

	ctx := t.Context()
	_, err := env.Pool.Exec(ctx, `update payments set amount_cents = 1 where id = $1`, p.ID)
	require.Error(t, err)
	_, err = env.Pool.Exec(ctx, `delete from payments where id = $1`, p.ID)
	require.Error(t, err)
	assert.EqualValues(t, 1000, c.balance(t, c.accepted).PaidCents)
}
