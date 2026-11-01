//go:build integration

package visitcharges_test

import (
	"context"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// procedure cria um procedimento do catálogo com o preço informado.
func (c clinic) procedure(name string, priceCents int64) string {
	c.api.t.Helper()
	cat := c.api.createID("/api/v1/procedure-categories", fmt.Sprintf(`{"name":"Cat %s"}`, name))
	return c.api.createID("/api/v1/procedures", fmt.Sprintf(
		`{"category_id":%q,"name":%q,"price_cents":%d,"duration_minutes":30}`, cat, name, priceCents))
}

// record lança os procedimentos feitos na consulta: pares procedimento/quantidade.
func (c clinic) record(appt string, lines ...any) {
	c.api.t.Helper()
	items := ""
	for i := 0; i < len(lines); i += 2 {
		if i > 0 {
			items += ","
		}
		items += fmt.Sprintf(`{"procedure_id":%q,"quantity":%v}`, lines[i], lines[i+1])
	}
	c.api.must("PUT", "/api/v1/appointments/"+appt+"/procedures", `{"items":[`+items+`]}`, http.StatusOK)
}

// quoteWith cria um orçamento do paciente com o procedimento e o leva até status.
func (c clinic) quoteWith(procedure string, accept bool) {
	c.api.t.Helper()
	id := c.api.createID("/api/v1/quotes", fmt.Sprintf(
		`{"patient_id":%q,"dentist_id":%q,"items":[{"procedure_id":%q,"quantity":1,"discount_cents":0}]}`,
		c.patient, c.Dentist.ID, procedure))
	c.api.must("POST", "/api/v1/quotes/"+id+"/present", "", http.StatusOK)
	if accept {
		c.api.must("POST", "/api/v1/quotes/"+id+"/accept", "", http.StatusOK)
	}
}

// quoteQty cria e aceita um orçamento do paciente com quantity unidades do procedimento.
func (c clinic) quoteQty(procedure string, quantity int) (number int) {
	c.api.t.Helper()
	q := decode[struct {
		ID     string `json:"id"`
		Number int    `json:"number"`
	}](c.api.t, c.api.must("POST", "/api/v1/quotes", fmt.Sprintf(
		`{"patient_id":%q,"dentist_id":%q,"items":[{"procedure_id":%q,"quantity":%d,"discount_cents":0}]}`,
		c.patient, c.Dentist.ID, procedure, quantity), http.StatusCreated))
	c.api.must("POST", "/api/v1/quotes/"+q.ID+"/present", "", http.StatusOK)
	c.api.must("POST", "/api/v1/quotes/"+q.ID+"/accept", "", http.StatusOK)
	return q.Number
}

type previewLine struct {
	ProcedureName string  `json:"procedure_name"`
	Quantity      float64 `json:"quantity"`
	Covered       string  `json:"covered"`
	QuoteNumber   *int    `json:"quote_number"`
	AmountCents   int64   `json:"amount_cents"`
}

func (c clinic) preview(appt string) []previewLine {
	c.api.t.Helper()
	return decode[[]previewLine](c.api.t, c.api.must("GET", "/api/v1/visit-charges/preview?appointment_id="+appt, "", http.StatusOK))
}

// chargedFor soma o valor das cobranças ativas de procedimento da consulta.
func (c clinic) chargedFor(appt string) (total int64) {
	for _, ch := range c.standalone() {
		if ch.AppointmentID == appt && ch.Status != "cancelled" {
			total += ch.AmountCents
		}
	}
	return total
}

func (c clinic) standalone() []charge {
	c.api.t.Helper()
	var out []charge
	for _, ch := range c.charges("?patient_id=" + c.patient) {
		if ch.Kind == "procedure" {
			out = append(out, ch)
		}
	}
	return out
}

func TestStandaloneChargeCreatedOnComplete(t *testing.T) {
	t.Parallel()
	c := newFixture(t).A
	limpeza := c.procedure("Limpeza", 15000)
	resina := c.procedure("Resina", 10050)
	gratis := c.procedure("Orientação", 0)
	appt := c.appointment(c.patient, "in_treatment")
	c.record(appt, limpeza, 1, resina, 2, gratis, 1)
	assert.Empty(t, c.standalone(), "em atendimento ainda não há cobrança")

	c.complete(appt)
	list := c.standalone()
	require.Len(t, list, 2, "procedimento sem preço no catálogo não gera cobrança")
	byName := map[string]charge{}
	for _, ch := range list {
		byName[ch.ProcedureName] = ch
		assert.Nil(t, ch.PlanID)
		assert.Nil(t, ch.ItemID)
		assert.Nil(t, ch.SessionID)
		assert.Equal(t, appt, ch.AppointmentID)
		assert.Equal(t, "open", ch.Status)
		assert.Equal(t, ch.AmountCents, ch.DueCents)
	}
	assert.EqualValues(t, 15000, byName["Limpeza"].AmountCents)
	assert.EqualValues(t, 20100, byName["Resina"].AmountCents, "preço × quantidade")

	// Reajuste do catálogo depois não altera o valor congelado.
	cat := c.api.createID("/api/v1/procedure-categories", `{"name":"Outra"}`)
	c.api.must("PUT", "/api/v1/procedures/"+limpeza, fmt.Sprintf(
		`{"category_id":%q,"name":"Limpeza","price_cents":99900,"duration_minutes":30}`, cat), http.StatusOK)
	assert.EqualValues(t, 15000, c.get(byName["Limpeza"].ID).AmountCents)
}

func TestStandaloneChargeSkipsQuotedAndMaintenance(t *testing.T) {
	t.Parallel()
	c := newFixture(t).A
	aparelho := c.procedure("Instalação do aparelho", 80000)
	rascunho := c.procedure("Clareamento", 50000)
	avulso := c.procedure("Retorno", 12000)
	c.quoteWith(aparelho, true)  // aceito: cobre o procedimento
	c.quoteWith(rascunho, false) // apresentado, não aceito: não cobre

	appt := c.appointment(c.patient, "in_treatment")
	c.mustRegister(appt) // sessão de manutenção do plano
	c.record(appt, aparelho, 1, rascunho, 1, avulso, 1)
	c.complete(appt)

	got := map[string]charge{}
	for _, ch := range c.charges("?patient_id=" + c.patient) {
		got[ch.ProcedureName] = ch
	}
	require.Len(t, got, 3, "manutenção + os dois procedimentos fora de orçamento aceito")
	assert.Equal(t, "maintenance", got["Manutenção mensal"].Kind)
	assert.EqualValues(t, 20000, got["Manutenção mensal"].AmountCents)
	assert.Equal(t, "procedure", got["Clareamento"].Kind)
	assert.Equal(t, "procedure", got["Retorno"].Kind)
	assert.NotContains(t, got, "Instalação do aparelho")
}

func TestStandaloneChargeCoverageIsPerPatient(t *testing.T) {
	t.Parallel()
	c := newFixture(t).A
	proc := c.procedure("Canal", 30000)
	c.quoteWith(proc, true)
	other := c.api.createID("/api/v1/patients", `{"full_name":"Outro Paciente"}`)
	appt := c.appointment(other, "in_treatment")
	c.record(appt, proc, 1)
	c.complete(appt)
	list := c.charges("?patient_id=" + other)
	require.Len(t, list, 1, "o orçamento aceito é de outro paciente")
	assert.Equal(t, "Canal", list[0].ProcedureName)
}

func TestStandaloneChargePaymentDiscountAndCourtesy(t *testing.T) {
	t.Parallel()
	c := newFixture(t).A
	proc := c.procedure("Avaliação", 20000)
	appt := c.appointment(c.patient, "in_treatment")
	c.record(appt, proc, 1)
	c.complete(appt)
	ch := c.standalone()[0]

	c.api.as(c.Reception).must("POST", "/api/v1/visit-charges/"+ch.ID+"/discount", `{"discount_cents":5000,"reason":"Primeira consulta"}`, http.StatusOK)
	assert.EqualValues(t, 15000, c.get(ch.ID).DueCents)
	reception := c
	reception.api = c.api.as(c.Reception)
	paid := decode[payment](t, c.must201(reception.pay(ch.ID, 15000, "pix")))
	assert.Equal(t, "paid", c.get(ch.ID).Status)
	assert.NotEmpty(t, paid.ID)

	// Cortesia: desconto de 100% em outra cobrança.
	appt2 := c.appointment(c.patient, "in_treatment")
	c.record(appt2, proc, 1)
	c.complete(appt2)
	var second charge
	for _, x := range c.standalone() {
		if x.AppointmentID == appt2 {
			second = x
		}
	}
	c.api.must("POST", "/api/v1/visit-charges/"+second.ID+"/discount", `{"discount_cents":20000,"reason":"Cortesia da clínica"}`, http.StatusOK)
	got := c.get(second.ID)
	assert.Equal(t, "courtesy", got.Status)
	assert.Zero(t, got.DueCents)

	// Dentista só lê.
	assert.Equal(t, http.StatusForbidden, c.api.as(c.Dentist).do("POST", "/api/v1/visit-charges/"+second.ID+"/discount", `{"discount_cents":1,"reason":"x"}`).Code)
	assert.Equal(t, http.StatusOK, c.api.as(c.Dentist).do("GET", "/api/v1/visit-charges/"+second.ID, "").Code)
}

func TestStandaloneReopenCancelsUnpaidAndBlocksPaid(t *testing.T) {
	t.Parallel()
	c := newFixture(t).A
	a := c.procedure("Limpeza", 15000)
	b := c.procedure("Selante", 9000)
	appt := c.appointment(c.patient, "in_treatment")
	c.record(appt, a, 1, b, 1)
	c.complete(appt)
	charges := c.standalone()
	require.Len(t, charges, 2)
	var first charge
	for _, ch := range charges {
		if ch.ProcedureName == "Limpeza" {
			first = ch
		}
	}
	paid := decode[payment](t, c.must201(c.pay(first.ID, 15000, "pix")))

	// Com pagamento: 409 e nada muda (nem a outra cobrança, nem a consulta).
	w := c.reopen(appt)
	require.Equal(t, http.StatusConflict, w.Code, w.Body.String())
	assert.Contains(t, w.Body.String(), "estorne o pagamento antes")
	assert.Len(t, c.charges("?status=cancelled"), 0)
	got := decode[struct{ Status string }](t, c.api.must("GET", "/api/v1/appointments/"+appt, "", http.StatusOK))
	assert.Equal(t, "completed", got.Status)

	// Estornado, reabrir cancela as duas cobranças.
	c.api.must("POST", "/api/v1/payments/"+paid.ID+"/refund", `{"amount_cents":15000,"reason":"Reaberta"}`, http.StatusCreated)
	c.api.must("POST", "/api/v1/appointments/"+appt+"/reopen", "", http.StatusOK)
	cancelled := c.charges("?status=cancelled")
	require.Len(t, cancelled, 2)
	for _, ch := range cancelled {
		require.NotNil(t, ch.CancelReason)
		assert.Equal(t, "Consulta reaberta", *ch.CancelReason)
	}

	// Concluir de novo gera cobranças novas, sem duplicar.
	c.complete(appt)
	assert.Len(t, c.charges("?status=open"), 2)
}

func TestStandaloneChargeTenantIsolation(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	a, b := f.A, f.B
	proc := a.procedure("Limpeza", 15000)
	appt := a.appointment(a.patient, "in_treatment")
	a.record(appt, proc, 1)
	a.complete(appt)
	ch := a.standalone()[0]

	assert.Empty(t, b.charges(""))
	assert.Equal(t, http.StatusNotFound, b.api.do("GET", "/api/v1/visit-charges/"+ch.ID, "").Code)
	assert.Equal(t, http.StatusNotFound, b.api.do("POST", "/api/v1/visit-charges/"+ch.ID+"/discount", `{"discount_cents":100,"reason":"x"}`).Code)
	assert.Equal(t, http.StatusNotFound, b.pay(ch.ID, 100, "pix").Code)
	assert.Equal(t, ch, a.get(ch.ID))
}

func TestQuoteBalanceCoversOnlyTheFirstVisit(t *testing.T) {
	t.Parallel()
	c := newFixture(t).A
	limpeza := c.procedure("Limpeza", 15000)
	number := c.quoteQty(limpeza, 1)

	first := c.appointment(c.patient, "in_treatment")
	c.record(first, limpeza, 1)
	c.complete(first)
	assert.Zero(t, c.chargedFor(first), "o orçamento aceito cobre a primeira limpeza")

	second := c.appointment(c.patient, "in_treatment")
	c.record(second, limpeza, 1)
	// A prévia do modal de conclusão já mostra que não há mais saldo.
	got := c.preview(second)
	require.Len(t, got, 1)
	assert.Empty(t, got[0].Covered)
	assert.EqualValues(t, 15000, got[0].AmountCents)
	c.complete(second)
	assert.EqualValues(t, 15000, c.chargedFor(second), "sem saldo, a segunda limpeza cobra")

	// A consulta já concluída continua mostrando a cobertura do orçamento.
	done := c.preview(first)
	require.Len(t, done, 1)
	assert.Equal(t, "quote", done[0].Covered)
	require.NotNil(t, done[0].QuoteNumber)
	assert.Equal(t, number, *done[0].QuoteNumber)
	assert.Zero(t, done[0].AmountCents)
}

func TestQuoteBalanceExcessIsCharged(t *testing.T) {
	t.Parallel()
	c := newFixture(t).A
	limpeza := c.procedure("Limpeza", 15000)
	number := c.quoteQty(limpeza, 2)

	appt := c.appointment(c.patient, "in_treatment")
	c.record(appt, limpeza, 3)
	got := c.preview(appt)
	require.Len(t, got, 2)
	assert.Equal(t, "quote", got[0].Covered)
	assert.Equal(t, number, *got[0].QuoteNumber)
	assert.EqualValues(t, 2, got[0].Quantity)
	assert.Empty(t, got[1].Covered)
	assert.EqualValues(t, 1, got[1].Quantity)
	assert.EqualValues(t, 15000, got[1].AmountCents)

	c.complete(appt)
	assert.EqualValues(t, 15000, c.chargedFor(appt), "só a terceira unidade cobra")
	// A mesma consulta, depois de concluída, mostra o mesmo resultado.
	assert.Equal(t, got, c.preview(appt))
}

func TestQuoteBalanceConsumesOldestQuoteFirst(t *testing.T) {
	t.Parallel()
	c := newFixture(t).A
	limpeza := c.procedure("Limpeza", 15000)
	older := c.quoteQty(limpeza, 1)
	newer := c.quoteQty(limpeza, 1)

	appt := c.appointment(c.patient, "in_treatment")
	c.record(appt, limpeza, 2)
	got := c.preview(appt)
	require.Len(t, got, 2)
	assert.Equal(t, older, *got[0].QuoteNumber)
	assert.Equal(t, newer, *got[1].QuoteNumber)
	c.complete(appt)
	assert.Zero(t, c.chargedFor(appt))
	// Os dois saldos acabaram: a próxima consulta cobra.
	next := c.appointment(c.patient, "in_treatment")
	c.record(next, limpeza, 1)
	c.complete(next)
	assert.EqualValues(t, 15000, c.chargedFor(next))
}

func TestReopenReturnsQuoteBalance(t *testing.T) {
	t.Parallel()
	c := newFixture(t).A
	limpeza := c.procedure("Limpeza", 15000)
	c.quoteQty(limpeza, 1)

	first := c.appointment(c.patient, "in_treatment")
	c.record(first, limpeza, 1)
	c.complete(first)
	require.Zero(t, c.chargedFor(first))

	// Reaberta, a primeira devolve o saldo: a segunda passa a ser a coberta.
	c.api.must("POST", "/api/v1/appointments/"+first+"/reopen", "", http.StatusOK)
	second := c.appointment(c.patient, "in_treatment")
	c.record(second, limpeza, 1)
	c.complete(second)
	assert.Zero(t, c.chargedFor(second), "o saldo voltou com a reabertura")

	// Concluída de novo, a primeira já não tem saldo e cobra.
	c.complete(first)
	assert.EqualValues(t, 15000, c.chargedFor(first))
}

// A conclusão trava os orçamentos do paciente: enquanto outra transação os
// segura, ela espera, e só depois lê o saldo. Sem o lock, duas conclusões
// simultâneas consumiriam o mesmo saldo.
func TestCompletionWaitsForQuoteLockAndSeesFreshBalance(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	c := f.A
	limpeza := c.procedure("Limpeza", 15000)
	c.quoteQty(limpeza, 1)
	first := c.appointment(c.patient, "in_treatment")
	c.record(first, limpeza, 1)
	second := c.appointment(c.patient, "in_treatment")
	c.record(second, limpeza, 1)

	ctx := context.Background()
	tx, err := f.env.Pool.Begin(ctx)
	require.NoError(t, err)
	defer func() { _ = tx.Rollback(ctx) }()
	_, err = tx.Exec(ctx, "select id from quotes where clinic_id = $1 and patient_id = $2 for update", c.Clinic.ID, c.patient)
	require.NoError(t, err)

	done := make(chan struct{})
	go func() {
		defer close(done)
		c.api.must("POST", "/api/v1/appointments/"+first+"/status", `{"status":"completed"}`, http.StatusOK)
	}()
	select {
	case <-done:
		t.Fatal("a conclusão não esperou o lock dos orçamentos do paciente")
	case <-time.After(700 * time.Millisecond):
	}
	require.NoError(t, tx.Commit(ctx))
	<-done

	c.complete(second)
	assert.Zero(t, c.chargedFor(first), "a primeira a concluir fica com o saldo")
	assert.EqualValues(t, 15000, c.chargedFor(second))
}

func TestQuoteBalanceTenantIsolation(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	a, b := f.A, f.B
	limpezaA := a.procedure("Limpeza", 15000)
	a.quoteQty(limpezaA, 5)
	apptA := a.appointment(a.patient, "in_treatment")
	a.record(apptA, limpezaA, 1)

	// A clínica B não vê a prévia da consulta da A e o orçamento da A não cobre nada dela.
	assert.Equal(t, http.StatusNotFound, b.api.do("GET", "/api/v1/visit-charges/preview?appointment_id="+apptA, "").Code)
	limpezaB := b.procedure("Limpeza", 15000)
	apptB := b.appointment(b.patient, "in_treatment")
	b.record(apptB, limpezaB, 1)
	got := b.preview(apptB)
	require.Len(t, got, 1)
	assert.Empty(t, got[0].Covered)
	b.complete(apptB)
	assert.EqualValues(t, 15000, b.chargedFor(apptB))
	assert.Equal(t, http.StatusUnprocessableEntity, a.api.do("GET", "/api/v1/visit-charges/preview?appointment_id=x", "").Code)
}

func TestPreviewShowsPlanCoverage(t *testing.T) {
	t.Parallel()
	c := newFixture(t).A
	appt := c.appointment(c.patient, "in_treatment")
	c.mustRegister(appt)
	got := c.preview(appt)
	require.Len(t, got, 1)
	assert.Equal(t, "plan", got[0].Covered)
	assert.Zero(t, got[0].AmountCents)
}
