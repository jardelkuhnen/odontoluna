//go:build integration

package receivables_test

import (
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// "Recebidas" e "Recebido no mês" contam pelo dia do pagamento (paid_at), não
// pelo vencimento (JBK-145).

func ymd(t time.Time) string { return t.Format("2006-01-02") }

// prevMonthDay é o dia n do mês anterior ao corrente (em São Paulo).
func prevMonthDay(n int) time.Time {
	td := today()
	return time.Date(td.Year(), td.Month()-1, n, 0, 0, 0, 0, time.UTC)
}

// offsetOf é quantos dias a data está de hoje, para installmentsBody e visitCharge.
func offsetOf(d time.Time) int {
	td := today()
	return int(d.Sub(time.Date(td.Year(), td.Month(), td.Day(), 0, 0, 0, 0, time.UTC)).Hours() / 24)
}

// payAt lança um pagamento Pix do orçamento no dia informado.
func (c clinic) payAt(t *testing.T, quote string, amount int, paidAt time.Time) string {
	t.Helper()
	return c.api.createID("/api/v1/payments", fmt.Sprintf(
		`{"quote_id":%q,"method":"pix","amount_cents":%d,"paid_at":%q}`, quote, amount, ymd(paidAt)))
}

// reportNet é o líquido do relatório de recebimentos (GET /reports/received)
// no mês corrente, para conferir que o painel e o relatório fecham juntos.
func (c clinic) reportNet(t *testing.T) int64 {
	t.Helper()
	td := today()
	from := time.Date(td.Year(), td.Month(), 1, 0, 0, 0, 0, time.UTC)
	to := from.AddDate(0, 1, -1)
	w := c.api.as(c.Admin).do("GET", fmt.Sprintf("/api/v1/reports/received?from=%s&to=%s", ymd(from), ymd(to)), "")
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	return decode[struct {
		NetCents int64 `json:"net_cents"`
	}](t, w).NetCents
}

// paidRows são as contas de "Recebidas" (mês corrente) da clínica.
func (c clinic) paidRows(t *testing.T) []receivable { return c.receivables(t, "?status=paid&due=all") }

func TestReceivedLateAccountPaidThisMonth(t *testing.T) {
	f := newFixture(t)
	c := f.A
	oldDue := prevMonthDay(5)
	c.setInstallments(t, c.accepted, installmentsBody(offsetOf(oldDue), 100000, 0, 170000))

	// a parcela 1 venceu no mês passado e é quitada hoje
	c.pay(t, c.accepted, 100000)

	rows := c.paidRows(t)
	require.Len(t, rows, 1, "a parcela do mês passado, quitada hoje, entra em Recebidas")
	assert.Equal(t, ymd(oldDue), rows[0].DueDate)
	require.NotNil(t, rows[0].PaidOn)
	assert.Equal(t, day(0), *rows[0].PaidOn)
	assert.Equal(t, 1, *rows[0].Origin.InstallmentNumber)
	s := c.summary(t, "?status=all&due=all")
	assert.Equal(t, int64(100000), s.ReceivedMonthCents, "o pagamento de conta atrasada entra no recebido do mês")
	assert.Equal(t, int64(170000), s.PlannedMonthCents, "previsto: só os vencimentos do mês")
	assert.Equal(t, 59, s.ReceivedPercent)
	assert.Equal(t, group{1, 100000}, s.Groups.Paid)
	assert.Equal(t, c.reportNet(t), s.ReceivedMonthCents, "fecha com o relatório de recebimentos")
	assert.Equal(t, int64(1), s.DueTodayCount, "a parcela 2 segue em aberto, vencendo hoje")

	// a parcela 2 vence e é paga neste mês: entra uma vez só, sem dupla contagem
	c.pay(t, c.accepted, 170000)

	assert.Len(t, c.paidRows(t), 2)
	s = c.summary(t, "?status=all&due=all")
	assert.Equal(t, int64(270000), s.ReceivedMonthCents)
	assert.Equal(t, int64(170000), s.PlannedMonthCents)
	assert.Equal(t, 159, s.ReceivedPercent, "recebido acima do previsto: a API não limita o percentual")
	assert.Equal(t, group{2, 270000}, s.Groups.Paid)
	assert.Equal(t, c.reportNet(t), s.ReceivedMonthCents)
	for _, r := range c.receivables(t, "?status=all&due=all") {
		assert.Equal(t, "paid", r.Status)
	}
}

func TestReceivedIgnoresPaymentsFromOtherMonths(t *testing.T) {
	f := newFixture(t)
	c := f.A
	oldDue := prevMonthDay(5)
	c.setInstallments(t, c.accepted, installmentsBody(offsetOf(oldDue), 100000, 0, 170000))

	// quitada no mês passado: não é de "Recebidas" deste mês nem do recebido
	c.payAt(t, c.accepted, 100000, prevMonthDay(20))

	assert.Empty(t, c.paidRows(t))
	s := c.summary(t, "?status=all&due=all")
	assert.Equal(t, int64(0), s.ReceivedMonthCents)
	assert.Equal(t, group{}, s.Groups.Paid)
	assert.Equal(t, int64(0), c.reportNet(t))
	for _, r := range c.receivables(t, "?status=all&due=all") {
		assert.NotEqual(t, "paid", r.Status)
		assert.Equal(t, 2, *r.Origin.InstallmentNumber, "só a parcela 2 aparece")
	}
}

func TestReceivedPartialPaymentAndRefund(t *testing.T) {
	f := newFixture(t)
	c := f.A
	c.setInstallments(t, c.accepted, installmentsBody(offsetOf(prevMonthDay(5)), 100000, 0, 170000))

	c.pay(t, c.accepted, 40000)
	s := c.summary(t, "?status=all&due=all")
	assert.Equal(t, int64(40000), s.ReceivedMonthCents, "o pagamento parcial já é recebido do mês")
	assert.Empty(t, c.paidRows(t), "mas a parcela ainda não está quitada")
	assert.Equal(t, c.reportNet(t), s.ReceivedMonthCents)

	second := c.pay(t, c.accepted, 60000)
	require.Len(t, c.paidRows(t), 1)
	assert.Equal(t, int64(100000), c.summary(t, "").ReceivedMonthCents)

	w := c.api.as(c.Reception).do("POST", "/api/v1/payments/"+second+"/refund", `{"amount_cents":30000,"reason":"Estorno de teste"}`)
	require.Equal(t, http.StatusCreated, w.Code, w.Body.String())

	assert.Empty(t, c.paidRows(t), "o estorno reabre a parcela e a tira de Recebidas")
	s = c.summary(t, "?status=all&due=all")
	assert.Equal(t, int64(70000), s.ReceivedMonthCents, "pagamentos do mês menos o estorno")
	assert.Equal(t, c.reportNet(t), s.ReceivedMonthCents)
	var open int64
	for _, r := range c.receivables(t, "?status=overdue") {
		open += r.OpenCents
	}
	assert.Equal(t, int64(30000), open, "faltam R$ 300 da parcela 1")
}

func TestReceivedQuoteBalanceAndVisitCharge(t *testing.T) {
	f := newFixture(t)
	c := f.A
	dentist := c.Dentist.ID.String()
	old := offsetOf(prevMonthDay(3))
	paidToday := c.visitCharge(t, 1, c.patient, dentist, old)
	paidBefore := c.visitCharge(t, 2, c.patient, dentist, old)
	c.payCharge(t, paidToday, 15000, "")
	c.payCharge(t, paidBefore, 15000, fmt.Sprintf(`,"paid_at":%q`, ymd(prevMonthDay(20))))
	c.payAt(t, c.accepted, quoteTotal, prevMonthDay(25))

	rows := c.paidRows(t)

	require.Len(t, rows, 1, "só a cobrança paga neste mês; o orçamento e a outra cobrança foram pagos no mês passado")
	assert.Equal(t, "visit_charge", rows[0].Kind)
	assert.Equal(t, paidToday, *rows[0].VisitChargeID)
	assert.Equal(t, ymd(prevMonthDay(3)), rows[0].DueDate)
	assert.Equal(t, day(0), *rows[0].PaidOn)
	s := c.summary(t, "")
	assert.Equal(t, int64(15000), s.ReceivedMonthCents)
	assert.Equal(t, c.reportNet(t), s.ReceivedMonthCents)
}
