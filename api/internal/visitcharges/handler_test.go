//go:build integration

package visitcharges_test

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jardelkuhnen/odontoluna/api/internal/platform/logging"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/mail"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/testutil"
	"github.com/jardelkuhnen/odontoluna/api/internal/server"
)

type charge struct {
	ID             string  `json:"id"`
	PatientID      string  `json:"patient_id"`
	Kind           string  `json:"kind"`
	PlanID         *string `json:"plan_id"`
	ItemID         *string `json:"item_id"`
	ProcedureID    string  `json:"procedure_id"`
	ProcedureName  string  `json:"procedure_name"`
	SessionID      *string `json:"session_id"`
	AppointmentID  string  `json:"appointment_id"`
	AmountCents    int64   `json:"amount_cents"`
	DiscountCents  int64   `json:"discount_cents"`
	DiscountReason *string `json:"discount_reason"`
	ChargeDate     string  `json:"charge_date"`
	Status         string  `json:"status"`
	PaidCents      int64   `json:"paid_cents"`
	RefundedCents  int64   `json:"refunded_cents"`
	DueCents       int64   `json:"due_cents"`
	CancelReason   *string `json:"cancel_reason"`
}

type payment struct {
	ID            string  `json:"id"`
	QuoteID       *string `json:"quote_id"`
	VisitChargeID *string `json:"visit_charge_id"`
	Kind          string  `json:"kind"`
	AmountCents   int64   `json:"amount_cents"`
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

func (a api) must(method, path, body string, want int) *httptest.ResponseRecorder {
	a.t.Helper()
	w := a.do(method, path, body)
	require.Equal(a.t, want, w.Code, w.Body.String())
	return w
}

func (a api) createID(path, body string) string {
	a.t.Helper()
	return decode[struct{ ID string }](a.t, a.must("POST", path, body, http.StatusCreated)).ID
}

// clinic é uma clínica com paciente, plano de ortodontia ativo (manutenção a
// R$ 200,00 por visita) e uma consulta em atendimento.
type clinic struct {
	testutil.Tenant
	api     api
	patient string
	room    string
	plan    string
	maint   string // item de manutenção do plano
	hours   int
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
		maint := a.createID("/api/v1/procedures", fmt.Sprintf(
			`{"category_id":%q,"name":"Manutenção mensal","price_cents":20000,"duration_minutes":30}`, cat))
		body := fmt.Sprintf(`{"patient_id":%q,"dentist_id":%q,"title":"Aparelho","kind":"orthodontics","items":[{"procedure_id":%q,"item_type":"maintenance","interval_days":30}]}`,
			c.patient, c.Dentist.ID, maint)
		p := decode[struct {
			ID    string `json:"id"`
			Items []struct {
				ID string `json:"id"`
			} `json:"items"`
		}](t, a.must("POST", "/api/v1/treatment-plans", body, http.StatusCreated))
		c.plan, c.maint = p.ID, p.Items[0].ID
		a.must("POST", "/api/v1/treatment-plans/"+c.plan+"/confirm", "", http.StatusOK)
		// A manutenção é linha informativa: o orçamento do plano tem total zero e só precisa ser aceito.
		w := a.must("GET", "/api/v1/quotes?page_size=100", "", http.StatusOK)
		for _, q := range decode[[]struct {
			ID     string  `json:"id"`
			PlanID *string `json:"plan_id"`
		}](t, w) {
			if q.PlanID != nil && *q.PlanID == c.plan {
				a.must("POST", "/api/v1/quotes/"+q.ID+"/present", "", http.StatusOK)
				a.must("POST", "/api/v1/quotes/"+q.ID+"/accept", "", http.StatusOK)
			}
		}
		return c
	}
	return fixture{env: env, A: setup(env.A), B: setup(env.B)}
}

var base = time.Date(2030, 3, 4, 12, 0, 0, 0, time.UTC)

// appointment agenda uma consulta do paciente e a leva até o status pedido
// ("in_treatment", "completed", "cancelled" ou "" = agendada).
func (c *clinic) appointment(patient, status string) string {
	c.api.t.Helper()
	start := base.Add(time.Duration(c.hours) * time.Hour)
	c.hours++
	id := c.api.createID("/api/v1/appointments", fmt.Sprintf(
		`{"patient_id":%q,"dentist_id":%q,"room_id":%q,"starts_at":%q,"ends_at":%q}`,
		patient, c.Dentist.ID, c.room, start.Format(time.RFC3339), start.Add(30*time.Minute).Format(time.RFC3339)))
	c.setStatus(id, status)
	return id
}

func (c clinic) setStatus(id, status string) {
	c.api.t.Helper()
	steps := map[string][]string{
		"in_treatment": {"confirmed", "checked_in", "in_treatment"},
		"completed":    {"confirmed", "checked_in", "in_treatment", "completed"},
		"cancelled":    {"cancelled"},
		"no_show":      {"no_show"},
	}[status]
	for _, st := range steps {
		c.api.must("POST", "/api/v1/appointments/"+id+"/status", fmt.Sprintf(`{"status":%q}`, st), http.StatusOK)
	}
}

func (c clinic) complete(id string) {
	c.api.t.Helper()
	c.api.must("POST", "/api/v1/appointments/"+id+"/status", `{"status":"completed"}`, http.StatusOK)
}

func (c clinic) register(appointment string) *httptest.ResponseRecorder {
	return c.api.do("POST", "/api/v1/treatment-plans/"+c.plan+"/sessions",
		fmt.Sprintf(`{"item_id":%q,"appointment_id":%q}`, c.maint, appointment))
}

func (c clinic) mustRegister(appointment string) string {
	c.api.t.Helper()
	w := c.register(appointment)
	require.Equal(c.api.t, http.StatusCreated, w.Code, w.Body.String())
	return decode[struct{ ID string }](c.api.t, w).ID
}

func (c clinic) charges(query string) []charge {
	c.api.t.Helper()
	return decode[[]charge](c.api.t, c.api.must("GET", "/api/v1/visit-charges"+query, "", http.StatusOK))
}

// visit registra a sessão numa consulta em atendimento, conclui a consulta e
// devolve a cobrança gerada.
func (c *clinic) visit() (charge, string, string) {
	c.api.t.Helper()
	appt := c.appointment(c.patient, "in_treatment")
	session := c.mustRegister(appt)
	c.complete(appt)
	list := c.charges("?patient_id=" + c.patient)
	require.NotEmpty(c.api.t, list)
	for _, ch := range list {
		if ch.AppointmentID == appt {
			return ch, session, appt
		}
	}
	c.api.t.Fatalf("no charge for appointment %s", appt)
	return charge{}, "", ""
}

func (c clinic) pay(chargeID string, cents int64, method string) *httptest.ResponseRecorder {
	return c.api.do("POST", "/api/v1/payments", fmt.Sprintf(
		`{"visit_charge_id":%q,"method":%q,"amount_cents":%d,"paid_at":"2030-03-04"}`, chargeID, method, cents))
}

func (c clinic) get(id string) charge {
	c.api.t.Helper()
	return decode[charge](c.api.t, c.api.must("GET", "/api/v1/visit-charges/"+id, "", http.StatusOK))
}

func TestChargeIsCreatedWhenAppointmentIsCompleted(t *testing.T) {
	t.Parallel()
	c := newFixture(t).A
	appt := c.appointment(c.patient, "in_treatment")
	c.mustRegister(appt)
	assert.Empty(t, c.charges(""), "em atendimento ainda não há cobrança")

	c.complete(appt)
	list := c.charges("?patient_id=" + c.patient)
	require.Len(t, list, 1)
	ch := list[0]
	assert.EqualValues(t, 20000, ch.AmountCents)
	assert.EqualValues(t, 20000, ch.DueCents)
	assert.Equal(t, "open", ch.Status)
	assert.Equal(t, appt, ch.AppointmentID)
	require.NotNil(t, ch.PlanID)
	assert.Equal(t, c.plan, *ch.PlanID)
	assert.Equal(t, "maintenance", ch.Kind)
	assert.Equal(t, "Manutenção mensal", ch.ProcedureName)
	assert.NotNil(t, ch.SessionID)
	assert.NotEmpty(t, ch.ChargeDate)
	assert.Equal(t, ch, c.get(ch.ID))
}

func TestSessionOnCompletedAppointmentChargesAtOnce(t *testing.T) {
	t.Parallel()
	c := newFixture(t).A
	appt := c.appointment(c.patient, "completed")
	c.mustRegister(appt)
	list := c.charges("")
	require.Len(t, list, 1)
	assert.EqualValues(t, 20000, list[0].AmountCents)
}

func TestNoShowAppointmentCannotHaveSessionNorCharge(t *testing.T) {
	t.Parallel()
	c := newFixture(t).A
	appt := c.appointment(c.patient, "no_show")
	w := c.register(appt)
	assert.Equal(t, http.StatusUnprocessableEntity, w.Code, w.Body.String())
	assert.Empty(t, c.charges(""))
}

func TestOnlyMaintenanceGeneratesCharge(t *testing.T) {
	t.Parallel()
	c := newFixture(t).A
	// Plano de itens fixos: a sessão não gera cobrança de visita.
	cat := c.api.createID("/api/v1/procedure-categories", `{"name":"Geral"}`)
	proc := c.api.createID("/api/v1/procedures", fmt.Sprintf(`{"category_id":%q,"name":"Limpeza","price_cents":15000,"duration_minutes":30}`, cat))
	p := decode[struct {
		ID    string `json:"id"`
		Items []struct {
			ID string `json:"id"`
		} `json:"items"`
	}](t, c.api.must("POST", "/api/v1/treatment-plans", fmt.Sprintf(
		`{"patient_id":%q,"dentist_id":%q,"title":"Limpeza","kind":"general","items":[{"procedure_id":%q,"item_type":"fixed","sessions":2}]}`,
		c.patient, c.Dentist.ID, proc), http.StatusCreated))
	c.api.must("POST", "/api/v1/treatment-plans/"+p.ID+"/confirm", "", http.StatusOK)
	var quoteID string
	for _, q := range decode[[]struct {
		ID     string  `json:"id"`
		PlanID *string `json:"plan_id"`
	}](t, c.api.must("GET", "/api/v1/quotes?page_size=100", "", http.StatusOK)) {
		if q.PlanID != nil && *q.PlanID == p.ID {
			quoteID = q.ID
		}
	}
	c.api.must("POST", "/api/v1/quotes/"+quoteID+"/present", "", http.StatusOK)
	c.api.must("POST", "/api/v1/quotes/"+quoteID+"/accept", "", http.StatusOK)

	appt := c.appointment(c.patient, "in_treatment")
	c.api.must("POST", "/api/v1/treatment-plans/"+p.ID+"/sessions",
		fmt.Sprintf(`{"item_id":%q,"appointment_id":%q}`, p.Items[0].ID, appt), http.StatusCreated)
	c.complete(appt)
	assert.Empty(t, c.charges(""))
}

func TestUndoSessionWithoutPaymentCancelsCharge(t *testing.T) {
	t.Parallel()
	c := newFixture(t).A
	ch, session, _ := c.visit()
	c.api.must("DELETE", "/api/v1/treatment-plans/"+c.plan+"/sessions/"+session, "", http.StatusNoContent)

	got := c.get(ch.ID)
	assert.Equal(t, "cancelled", got.Status)
	assert.Zero(t, got.DueCents)
	require.NotNil(t, got.CancelReason)
	assert.Equal(t, 0, len(c.charges("?status=open")))
	assert.Len(t, c.charges("?status=cancelled"), 1)

	// Registrar de novo gera outra cobrança ativa, sem conflito com a cancelada.
	appt := c.appointment(c.patient, "completed")
	c.mustRegister(appt)
	assert.Len(t, c.charges("?status=open"), 1)

	// Cobrança cancelada não recebe pagamento.
	w := c.pay(ch.ID, 1000, "pix")
	assert.Equal(t, http.StatusUnprocessableEntity, w.Code)
	assert.Equal(t, "charge_cancelled", errorCode(t, w))
}

func TestUndoPaidSessionNeedsRefundFirst(t *testing.T) {
	t.Parallel()
	c := newFixture(t).A
	ch, session, _ := c.visit()
	paid := decode[payment](t, c.must201(c.pay(ch.ID, 20000, "pix")))
	assert.Equal(t, ch.ID, *paid.VisitChargeID)
	assert.Nil(t, paid.QuoteID)

	undo := "/api/v1/treatment-plans/" + c.plan + "/sessions/" + session
	w := c.api.do("DELETE", undo, "")
	assert.Equal(t, http.StatusConflict, w.Code, w.Body.String())
	assert.Equal(t, "paid", c.get(ch.ID).Status, "a cobrança não mudou")

	// Estorno parcial ainda deixa valor recebido.
	c.api.must("POST", "/api/v1/payments/"+paid.ID+"/refund", `{"amount_cents":5000,"reason":"Erro de valor"}`, http.StatusCreated)
	got := c.get(ch.ID)
	assert.Equal(t, "open", got.Status)
	assert.EqualValues(t, 5000, got.DueCents)
	assert.Equal(t, http.StatusConflict, c.api.do("DELETE", undo, "").Code)

	// Estorno do resto: o desfazer funciona e cancela a cobrança.
	c.api.must("POST", "/api/v1/payments/"+paid.ID+"/refund", `{"amount_cents":15000,"reason":"Visita desfeita"}`, http.StatusCreated)
	c.api.must("DELETE", undo, "", http.StatusNoContent)
	assert.Equal(t, "cancelled", c.get(ch.ID).Status)
}

func (c clinic) must201(w *httptest.ResponseRecorder) *httptest.ResponseRecorder {
	c.api.t.Helper()
	require.Equal(c.api.t, http.StatusCreated, w.Code, w.Body.String())
	return w
}

func TestPartialPaymentsAndBalance(t *testing.T) {
	t.Parallel()
	c := newFixture(t).A
	ch, _, _ := c.visit()

	c.must201(c.pay(ch.ID, 5000, "pix"))
	got := c.get(ch.ID)
	assert.Equal(t, "open", got.Status)
	assert.EqualValues(t, 5000, got.PaidCents)
	assert.EqualValues(t, 15000, got.DueCents)

	w := c.pay(ch.ID, 15001, "pix")
	assert.Equal(t, http.StatusUnprocessableEntity, w.Code)
	assert.Equal(t, "amount_exceeds_due", errorCode(t, w))

	c.must201(c.pay(ch.ID, 15000, "credit_card"))
	got = c.get(ch.ID)
	assert.Equal(t, "paid", got.Status)
	assert.Zero(t, got.DueCents)
	assert.Len(t, c.charges("?status=paid"), 1)

	w = c.pay(ch.ID, 1, "pix")
	assert.Equal(t, "amount_exceeds_due", errorCode(t, w))
}

func TestPaymentNeedsExactlyOneTarget(t *testing.T) {
	t.Parallel()
	c := newFixture(t).A
	ch, _, _ := c.visit()
	both := fmt.Sprintf(`{"quote_id":%q,"visit_charge_id":%q,"method":"pix","amount_cents":100,"paid_at":"2030-03-04"}`, ch.ID, ch.ID)
	assert.Equal(t, http.StatusUnprocessableEntity, c.api.do("POST", "/api/v1/payments", both).Code)
	none := `{"method":"pix","amount_cents":100,"paid_at":"2030-03-04"}`
	assert.Equal(t, http.StatusUnprocessableEntity, c.api.do("POST", "/api/v1/payments", none).Code)
	bad := `{"visit_charge_id":"nope","method":"pix","amount_cents":100,"paid_at":"2030-03-04"}`
	assert.Equal(t, http.StatusUnprocessableEntity, c.api.do("POST", "/api/v1/payments", bad).Code)
	assert.Equal(t, http.StatusNotFound, c.pay("00000000-0000-0000-0000-000000000000", 100, "pix").Code)
}

func TestDatabaseRejectsPaymentWithBothOrNoTarget(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	a := f.A
	ch, _, _ := a.visit()
	pool := f.env.Pool
	var quoteID string
	require.NoError(t, pool.QueryRow(t.Context(), "select id from quotes where clinic_id = $1 limit 1", a.Clinic.ID).Scan(&quoteID))
	const insert = `insert into payments (clinic_id, patient_id, quote_id, visit_charge_id, kind, method, amount_cents, paid_at, created_by)
		values ($1, $2, $3, $4, 'payment', 'pix', 100, current_date, $5)`
	for name, args := range map[string][]any{
		"both":    {a.Clinic.ID, a.patient, quoteID, ch.ID, a.Admin.ID},
		"neither": {a.Clinic.ID, a.patient, nil, nil, a.Admin.ID},
	} {
		_, err := pool.Exec(t.Context(), insert, args...)
		var pgErr *pgconn.PgError
		require.ErrorAs(t, err, &pgErr, name)
		assert.Equal(t, "23514", pgErr.Code, name)
	}
}

func TestDiscountAndCourtesy(t *testing.T) {
	t.Parallel()
	c := newFixture(t).A
	ch, _, _ := c.visit()
	path := "/api/v1/visit-charges/" + ch.ID + "/discount"
	reception := c.api.as(c.Reception)

	// Motivo obrigatório; desconto não passa do valor.
	assert.Equal(t, http.StatusUnprocessableEntity, reception.do("POST", path, `{"discount_cents":5000,"reason":"  "}`).Code)
	assert.Equal(t, http.StatusUnprocessableEntity, reception.do("POST", path, `{"discount_cents":5000}`).Code)
	w := reception.do("POST", path, `{"discount_cents":20001,"reason":"Cortesia"}`)
	assert.Equal(t, http.StatusUnprocessableEntity, w.Code)
	assert.Equal(t, "discount_exceeds_amount", errorCode(t, w))
	assert.Equal(t, http.StatusUnprocessableEntity, reception.do("POST", path, `{"discount_cents":-1,"reason":"Cortesia"}`).Code)

	// Desconto parcial reduz o saldo.
	got := decode[charge](t, reception.must("POST", path, `{"discount_cents":5000,"reason":"Paciente fiel"}`, http.StatusOK))
	assert.EqualValues(t, 20000, got.AmountCents, "o valor congelado não muda")
	assert.EqualValues(t, 5000, got.DiscountCents)
	assert.EqualValues(t, 15000, got.DueCents)
	assert.Equal(t, "Paciente fiel", *got.DiscountReason)
	assert.Equal(t, "open", got.Status)

	// Pagar o valor com desconto quita.
	c.must201(c.pay(ch.ID, 15000, "pix"))
	assert.Equal(t, "paid", c.get(ch.ID).Status)

	// Desconto que deixaria o recebido acima do devido é recusado.
	w = reception.do("POST", path, `{"discount_cents":6000,"reason":"Mais desconto"}`)
	assert.Equal(t, http.StatusUnprocessableEntity, w.Code)
	assert.Equal(t, "discount_below_paid", errorCode(t, w))
}

func TestFullDiscountIsCourtesyAndLeavesReceivables(t *testing.T) {
	t.Parallel()
	c := newFixture(t).A
	ch, _, _ := c.visit()
	got := decode[charge](t, c.api.must("POST", "/api/v1/visit-charges/"+ch.ID+"/discount",
		`{"discount_cents":20000,"reason":"Cortesia da dentista"}`, http.StatusOK))
	assert.Equal(t, "courtesy", got.Status)
	assert.Zero(t, got.DueCents)
	assert.Len(t, c.charges("?status=courtesy"), 1)
	assert.Empty(t, c.charges("?status=open"))

	w := c.pay(ch.ID, 1, "pix")
	assert.Equal(t, "amount_exceeds_due", errorCode(t, w))

	// Voltar o desconto a zero também exige motivo e reabre a cobrança.
	got = decode[charge](t, c.api.must("POST", "/api/v1/visit-charges/"+ch.ID+"/discount",
		`{"discount_cents":0,"reason":"Lançado por engano"}`, http.StatusOK))
	assert.Equal(t, "open", got.Status)
	assert.EqualValues(t, 20000, got.DueCents)
}

func TestDiscountOnCancelledChargeIsRejected(t *testing.T) {
	t.Parallel()
	c := newFixture(t).A
	ch, session, _ := c.visit()
	c.api.must("DELETE", "/api/v1/treatment-plans/"+c.plan+"/sessions/"+session, "", http.StatusNoContent)
	w := c.api.do("POST", "/api/v1/visit-charges/"+ch.ID+"/discount", `{"discount_cents":100,"reason":"x"}`)
	assert.Equal(t, http.StatusUnprocessableEntity, w.Code)
	assert.Equal(t, "charge_cancelled", errorCode(t, w))
}

func TestStatementIncludesVisitCharges(t *testing.T) {
	t.Parallel()
	c := newFixture(t).A
	ch, _, _ := c.visit()
	c.must201(c.pay(ch.ID, 8000, "pix"))
	w := c.api.must("GET", "/api/v1/patients/"+c.patient+"/statement", "", http.StatusOK)
	st := decode[struct {
		Payments     []payment `json:"payments"`
		VisitCharges []charge  `json:"visit_charges"`
	}](t, w)
	require.Len(t, st.Payments, 1)
	assert.Equal(t, ch.ID, *st.Payments[0].VisitChargeID)
	require.Len(t, st.VisitCharges, 1)
	assert.EqualValues(t, 12000, st.VisitCharges[0].DueCents)
}

func TestRoles(t *testing.T) {
	t.Parallel()
	c := newFixture(t).A
	ch, _, _ := c.visit()
	for name, u := range map[string]testutil.User{"admin": c.Admin, "dentist": c.Dentist, "reception": c.Reception} {
		a := c.api.as(u)
		assert.Equal(t, http.StatusOK, a.do("GET", "/api/v1/visit-charges", "").Code, name+" lê a lista")
		assert.Equal(t, http.StatusOK, a.do("GET", "/api/v1/visit-charges/"+ch.ID, "").Code, name+" lê a cobrança")
	}
	dentist := c.api.as(c.Dentist)
	assert.Equal(t, http.StatusForbidden, dentist.do("POST", "/api/v1/visit-charges/"+ch.ID+"/discount", `{"discount_cents":100,"reason":"x"}`).Code)
	body := fmt.Sprintf(`{"visit_charge_id":%q,"method":"pix","amount_cents":100,"paid_at":"2030-03-04"}`, ch.ID)
	assert.Equal(t, http.StatusForbidden, dentist.do("POST", "/api/v1/payments", body).Code)
	assert.Equal(t, http.StatusCreated, c.api.as(c.Reception).do("POST", "/api/v1/payments", body).Code)
	anon := c.api.as(testutil.User{})
	assert.Equal(t, http.StatusUnauthorized, anon.do("GET", "/api/v1/visit-charges", "").Code)
}

func TestListFilters(t *testing.T) {
	t.Parallel()
	c := newFixture(t).A
	first, _, _ := c.visit()
	second, _, _ := c.visit()
	c.must201(c.pay(first.ID, 20000, "pix"))

	assert.Len(t, c.charges(""), 2)
	assert.Len(t, c.charges("?status=paid"), 1)
	assert.Equal(t, second.ID, c.charges("?status=open")[0].ID)
	assert.Len(t, c.charges("?patient_id="+c.patient+"&plan_id="+c.plan), 2)
	assert.Empty(t, c.charges("?patient_id=00000000-0000-0000-0000-000000000000"))
	for _, q := range []string{"?status=nope", "?patient_id=nope", "?plan_id=nope"} {
		assert.Equal(t, http.StatusUnprocessableEntity, c.api.do("GET", "/api/v1/visit-charges"+q, "").Code, q)
	}
	assert.Equal(t, http.StatusNotFound, c.api.do("GET", "/api/v1/visit-charges/nope", "").Code)
}

func TestTenantIsolation(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	a, b := f.A, f.B
	ch, session, _ := a.visit()

	assert.Empty(t, b.charges(""), "a clínica B não lista cobranças da A")
	assert.Empty(t, b.charges("?patient_id="+a.patient))
	assert.Equal(t, http.StatusNotFound, b.api.do("GET", "/api/v1/visit-charges/"+ch.ID, "").Code)
	assert.Equal(t, http.StatusNotFound, b.api.do("POST", "/api/v1/visit-charges/"+ch.ID+"/discount", `{"discount_cents":100,"reason":"x"}`).Code)
	assert.Equal(t, http.StatusNotFound, b.pay(ch.ID, 100, "pix").Code)
	assert.Equal(t, http.StatusNotFound, b.api.do("GET", "/api/v1/patients/"+a.patient+"/statement", "").Code)
	assert.Equal(t, http.StatusNotFound, b.api.do("DELETE", "/api/v1/treatment-plans/"+b.plan+"/sessions/"+session, "").Code)

	// Nada mudou na cobrança da A.
	assert.Equal(t, ch, a.get(ch.ID))

	// O estorno de pagamento da A também não é alcançável pela B.
	paid := decode[payment](t, a.must201(a.pay(ch.ID, 100, "pix")))
	assert.Equal(t, http.StatusNotFound, b.api.do("POST", "/api/v1/payments/"+paid.ID+"/refund", `{"amount_cents":100,"reason":"x"}`).Code)
}

func mustUUID(t *testing.T, s string) uuid.UUID {
	t.Helper()
	id, err := uuid.Parse(s)
	require.NoError(t, err)
	return id
}
