//go:build integration

package receivables_test

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jardelkuhnen/odontoluna/api/internal/platform/logging"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/mail"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/testutil"
	"github.com/jardelkuhnen/odontoluna/api/internal/server"
)

type installment struct {
	ID          string  `json:"id"`
	Number      int     `json:"number"`
	DueDate     string  `json:"due_date"`
	AmountCents int64   `json:"amount_cents"`
	Method      *string `json:"method"`
	PaidCents   int64   `json:"paid_cents"`
	OpenCents   int64   `json:"open_cents"`
	Status      string  `json:"status"`
	Days        int     `json:"days"`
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

type apiError struct {
	Code    string            `json:"code"`
	Message string            `json:"message"`
	Fields  map[string]string `json:"fields"`
}

func decodeError(t *testing.T, w *httptest.ResponseRecorder) apiError {
	t.Helper()
	var env struct{ Error apiError }
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &env), w.Body.String())
	return env.Error
}

func (a api) createID(path, body string) string {
	a.t.Helper()
	w := a.do("POST", path, body)
	require.Equal(a.t, http.StatusCreated, w.Code, w.Body.String())
	return decode[struct{ ID string }](a.t, w).ID
}

// clinic é uma clínica com um paciente e um orçamento aceito de R$ 2.700,00.
type clinic struct {
	testutil.Tenant
	api      api
	pool     *pgxpool.Pool
	patient  string
	proc     string // Ortodontia, R$ 2.700,00
	accepted string
}

type fixture struct{ A, B clinic }

const quoteTotal = 270000

func newFixture(t *testing.T) fixture {
	t.Helper()
	env := testutil.TwoClinics(t)
	h := server.New(testutil.Config(), logging.New(io.Discard), env.Pool, &mail.FakeSender{})
	setup := func(tn testutil.Tenant) clinic {
		a := api{t: t, h: h, token: tn.Admin.Token}
		c := clinic{Tenant: tn, api: a, pool: env.Pool}
		c.patient = a.createID("/api/v1/patients", `{"full_name":"Paciente `+tn.Clinic.TradeName+`"}`)
		cat := a.createID("/api/v1/procedure-categories", `{"name":"Geral"}`)
		c.proc = a.createID("/api/v1/procedures", fmt.Sprintf(
			`{"category_id":%q,"name":"Ortodontia","price_cents":%d,"duration_minutes":60}`, cat, quoteTotal))
		c.accepted = c.newQuote(t, "accept")
		return c
	}
	return fixture{A: setup(env.A), B: setup(env.B)}
}

// newQuote cria um orçamento de R$ 2.700,00 e o leva até "draft", "present"
// ou "accept".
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

func today() time.Time { return time.Now().In(time.FixedZone("BRT", -3*3600)) }

func day(offset int) string { return today().AddDate(0, 0, offset).Format("2006-01-02") }

// sixBody são 6 parcelas de R$ 450,00, a primeira vencida há 3 dias e as
// demais de 30 em 30 dias a partir de hoje.
func sixBody() string {
	var parts []string
	for i := 1; i <= 6; i++ {
		due := day(30 * (i - 2))
		if i == 1 {
			due = day(-3)
		}
		parts = append(parts, fmt.Sprintf(`{"number":%d,"due_date":%q,"amount_cents":45000,"method":"boleto"}`, i, due))
	}
	return `{"installments":[` + strings.Join(parts, ",") + `]}`
}

func (c clinic) setSix(t *testing.T, quote string) {
	t.Helper()
	w := c.api.as(c.Reception).do("PUT", "/api/v1/quotes/"+quote+"/installments", sixBody())
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
}

func (c clinic) pay(t *testing.T, quote string, amount int) string {
	t.Helper()
	return c.api.createID("/api/v1/payments", fmt.Sprintf(
		`{"quote_id":%q,"method":"pix","amount_cents":%d,"paid_at":%q}`, quote, amount, day(0)))
}

func (c clinic) list(t *testing.T, quote string) []installment {
	t.Helper()
	w := c.api.as(c.Dentist).do("GET", "/api/v1/quotes/"+quote+"/installments", "")
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	return decode[[]installment](t, w)
}

func paidAndOpen(list []installment) (paid, open []int64) {
	for _, in := range list {
		paid = append(paid, in.PaidCents)
		open = append(open, in.OpenCents)
	}
	return paid, open
}

func TestInstallmentsEmpty(t *testing.T) {
	f := newFixture(t)

	w := f.A.api.as(f.A.Dentist).do("GET", "/api/v1/quotes/"+f.A.accepted+"/installments", "")

	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	assert.JSONEq(t, `{"data":[]}`, w.Body.String())
}

func TestReplaceInstallments(t *testing.T) {
	f := newFixture(t)

	w := f.A.api.as(f.A.Reception).do("PUT", "/api/v1/quotes/"+f.A.accepted+"/installments", sixBody())

	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	got := decode[[]installment](t, w)
	require.Len(t, got, 6)
	assert.Equal(t, 1, got[0].Number)
	assert.Equal(t, int64(45000), got[0].AmountCents)
	require.NotNil(t, got[0].Method)
	assert.Equal(t, "boleto", *got[0].Method)
	assert.Equal(t, "overdue", got[0].Status)
	assert.Equal(t, 3, got[0].Days)
	assert.Equal(t, "due_today", got[1].Status)
	assert.Equal(t, "upcoming", got[2].Status)
	assert.Equal(t, 30, got[2].Days)
	assert.Equal(t, got, f.A.list(t, f.A.accepted), "o GET devolve o que o PUT devolveu")
}

func TestReplaceInstallmentsSubstitutesAll(t *testing.T) {
	f := newFixture(t)
	f.A.setSix(t, f.A.accepted)
	body := fmt.Sprintf(`{"installments":[{"number":1,"due_date":%q,"amount_cents":100000},{"number":2,"due_date":%q,"amount_cents":170000}]}`,
		day(5), day(35))

	w := f.A.api.as(f.A.Admin).do("PUT", "/api/v1/quotes/"+f.A.accepted+"/installments", body)

	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	got := f.A.list(t, f.A.accepted)
	require.Len(t, got, 2)
	assert.Equal(t, int64(100000), got[0].AmountCents)
	assert.Equal(t, int64(170000), got[1].AmountCents)
	assert.Nil(t, got[0].Method, "forma prevista é opcional")
}

// Critério de aceite: R$ 450 quitam a parcela 1; mais R$ 200 deixam a parcela
// 2 com R$ 250 em aberto; o estorno dos R$ 200 devolve a parcela 2 a R$ 450.
func TestInstallmentsPaidFromLedger(t *testing.T) {
	f := newFixture(t)
	c := f.A
	c.setSix(t, c.accepted)

	c.pay(t, c.accepted, 45000)
	got := c.list(t, c.accepted)
	paid, open := paidAndOpen(got)
	assert.Equal(t, []int64{45000, 0, 0, 0, 0, 0}, paid)
	assert.Equal(t, []int64{0, 45000, 45000, 45000, 45000, 45000}, open)
	assert.Equal(t, "paid", got[0].Status)
	assert.Equal(t, 0, got[0].Days)

	second := c.pay(t, c.accepted, 20000)
	paid, open = paidAndOpen(c.list(t, c.accepted))
	assert.Equal(t, []int64{45000, 20000, 0, 0, 0, 0}, paid)
	assert.Equal(t, []int64{0, 25000, 45000, 45000, 45000, 45000}, open)

	w := c.api.as(c.Reception).do("POST", "/api/v1/payments/"+second+"/refund", `{"amount_cents":20000,"reason":"Estorno de teste"}`)
	require.Equal(t, http.StatusCreated, w.Code, w.Body.String())
	paid, open = paidAndOpen(c.list(t, c.accepted))
	assert.Equal(t, []int64{45000, 0, 0, 0, 0, 0}, paid)
	assert.Equal(t, []int64{0, 45000, 45000, 45000, 45000, 45000}, open)
}

func TestInstallmentsRoles(t *testing.T) {
	f := newFixture(t)
	c := f.A
	url := "/api/v1/quotes/" + c.accepted + "/installments"

	tests := []struct {
		name       string
		user       testutil.User
		method     string
		body       string
		wantStatus int
	}{
		{"admin lê", c.Admin, "GET", "", 200},
		{"dentista lê", c.Dentist, "GET", "", 200},
		{"recepção lê", c.Reception, "GET", "", 200},
		{"admin define", c.Admin, "PUT", sixBody(), 200},
		{"recepção define", c.Reception, "PUT", sixBody(), 200},
		{"dentista não define", c.Dentist, "PUT", sixBody(), 403},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := c.api.as(tt.user).do(tt.method, url, tt.body)
			assert.Equal(t, tt.wantStatus, w.Code, w.Body.String())
		})
	}
}

func TestInstallmentsRequireAuthentication(t *testing.T) {
	f := newFixture(t)
	url := "/api/v1/quotes/" + f.A.accepted + "/installments"

	assert.Equal(t, http.StatusUnauthorized, api{t: t, h: f.A.api.h}.do("GET", url, "").Code)
	assert.Equal(t, http.StatusUnauthorized, api{t: t, h: f.A.api.h}.do("PUT", url, sixBody()).Code)
}

func TestReplaceInstallmentsOnlyAcceptedQuote(t *testing.T) {
	f := newFixture(t)
	for _, until := range []string{"draft", "present"} {
		t.Run(until, func(t *testing.T) {
			id := f.A.newQuote(t, until)

			w := f.A.api.as(f.A.Admin).do("PUT", "/api/v1/quotes/"+id+"/installments", sixBody())

			assert.Equal(t, http.StatusConflict, w.Code, w.Body.String())
			assert.Equal(t, "Só orçamento aceito tem parcelas", decodeError(t, w).Message)
		})
	}
}

func TestReplaceInstallmentsValidation(t *testing.T) {
	f := newFixture(t)
	c := f.A
	d1, d2 := day(10), day(40)
	tests := []struct {
		name      string
		body      string
		wantField string
		wantMsg   string
	}{
		{"soma diferente do total", fmt.Sprintf(`{"installments":[{"number":1,"due_date":%q,"amount_cents":100000}]}`, d1),
			"installments", "A soma das parcelas deve ser igual ao total do orçamento"},
		{"sem parcelas", `{"installments":[]}`, "installments", "Informe ao menos uma parcela"},
		{"lista ausente", `{}`, "installments", "Campo obrigatório"},
		{"número fora de sequência", fmt.Sprintf(`{"installments":[{"number":2,"due_date":%q,"amount_cents":270000}]}`, d1),
			"installments[0].number", "Deve ser 1"},
		{"vencimento ausente", `{"installments":[{"number":1,"amount_cents":270000}]}`,
			"installments[0].due_date", "Campo obrigatório"},
		{"vencimento com formato inválido", `{"installments":[{"number":1,"due_date":"05/12/2026","amount_cents":270000}]}`,
			"installments[0].due_date", "Data inválida"},
		{"vencimento fora de ordem", fmt.Sprintf(`{"installments":[{"number":1,"due_date":%q,"amount_cents":135000},{"number":2,"due_date":%q,"amount_cents":135000}]}`, d2, d1),
			"installments[1].due_date", "Não pode ser anterior ao vencimento da parcela anterior"},
		{"valor zero", fmt.Sprintf(`{"installments":[{"number":1,"due_date":%q,"amount_cents":270000},{"number":2,"due_date":%q,"amount_cents":0}]}`, d1, d2),
			"installments[1].amount_cents", "Deve ser maior que zero"},
		{"forma de pagamento inválida", fmt.Sprintf(`{"installments":[{"number":1,"due_date":%q,"amount_cents":270000,"method":"cheque"}]}`, d1),
			"installments[0].method", "Opção inválida"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := c.api.as(c.Reception).do("PUT", "/api/v1/quotes/"+c.accepted+"/installments", tt.body)

			require.Equal(t, http.StatusUnprocessableEntity, w.Code, w.Body.String())
			e := decodeError(t, w)
			assert.Equal(t, "validation_error", e.Code)
			assert.Equal(t, tt.wantMsg, e.Fields[tt.wantField])
		})
	}
	assert.Empty(t, c.list(t, c.accepted), "pedido inválido não grava nada")
}

func TestReplaceInstallmentsInvalidDoesNotLoseOldOnes(t *testing.T) {
	f := newFixture(t)
	f.A.setSix(t, f.A.accepted)

	w := f.A.api.as(f.A.Admin).do("PUT", "/api/v1/quotes/"+f.A.accepted+"/installments", `{"installments":[]}`)

	require.Equal(t, http.StatusUnprocessableEntity, w.Code)
	assert.Len(t, f.A.list(t, f.A.accepted), 6)
}

func TestInstallmentsBadAndUnknownQuoteID(t *testing.T) {
	f := newFixture(t)
	for _, id := range []string{"nao-e-uuid", "00000000-0000-0000-0000-000000000000"} {
		for _, method := range []string{"GET", "PUT"} {
			t.Run(method+" "+id, func(t *testing.T) {
				w := f.A.api.as(f.A.Admin).do(method, "/api/v1/quotes/"+id+"/installments", sixBody())
				assert.Equal(t, http.StatusNotFound, w.Code, w.Body.String())
			})
		}
	}
}

// Isolamento (AGENTS.md §6): a clínica B não lê nem troca as parcelas da A.
func TestInstallmentsTenantIsolation(t *testing.T) {
	f := newFixture(t)
	f.A.setSix(t, f.A.accepted)
	url := "/api/v1/quotes/" + f.A.accepted + "/installments"

	t.Run("B não lê", func(t *testing.T) {
		w := f.B.api.as(f.B.Admin).do("GET", url, "")
		assert.Equal(t, http.StatusNotFound, w.Code, w.Body.String())
	})
	t.Run("B não troca", func(t *testing.T) {
		w := f.B.api.as(f.B.Admin).do("PUT", url, sixBody())
		assert.Equal(t, http.StatusNotFound, w.Code, w.Body.String())
	})
	t.Run("as parcelas da A seguem intactas", func(t *testing.T) {
		got := f.A.list(t, f.A.accepted)
		require.Len(t, got, 6)
		assert.Equal(t, int64(45000), got[0].AmountCents)
	})
	t.Run("B tem as suas, separadas", func(t *testing.T) {
		f.B.setSix(t, f.B.accepted)
		f.B.pay(t, f.B.accepted, 45000)
		paidA, _ := paidAndOpen(f.A.list(t, f.A.accepted))
		paidB, _ := paidAndOpen(f.B.list(t, f.B.accepted))
		assert.Equal(t, []int64{0, 0, 0, 0, 0, 0}, paidA, "pagamento da B não conta para a A")
		assert.Equal(t, []int64{45000, 0, 0, 0, 0, 0}, paidB)
	})
}
