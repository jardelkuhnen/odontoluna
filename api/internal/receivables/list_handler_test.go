//go:build integration

package receivables_test

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jardelkuhnen/odontoluna/api/internal/platform/auth"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/testutil"
)

type receivable struct {
	Kind          string  `json:"kind"`
	QuoteID       *string `json:"quote_id"`
	VisitChargeID *string `json:"visit_charge_id"`
	PatientID     string  `json:"patient_id"`
	PatientName   string  `json:"patient_name"`
	Origin        struct {
		QuoteNumber       *int    `json:"quote_number"`
		InstallmentNumber *int    `json:"installment_number"`
		InstallmentCount  *int    `json:"installment_count"`
		PlanNumber        *int    `json:"plan_number"`
		ProcedureName     *string `json:"procedure_name"`
	} `json:"origin"`
	DueDate      string  `json:"due_date"`
	PaidOn       *string `json:"paid_on"`
	Method       *string `json:"method"`
	Installments *int    `json:"installments"`
	AmountCents  int64   `json:"amount_cents"`
	OpenCents    int64   `json:"open_cents"`
	Status       string  `json:"status"`
	Days         int     `json:"days"`
}

type group struct {
	Count      int64 `json:"count"`
	TotalCents int64 `json:"total_cents"`
}

type summary struct {
	OverdueCount       int64  `json:"overdue_count"`
	OverdueCents       int64  `json:"overdue_cents"`
	OverduePatients    int64  `json:"overdue_patients"`
	DueTodayCount      int64  `json:"due_today_count"`
	DueTodayCents      int64  `json:"due_today_cents"`
	DueTodayPatients   int64  `json:"due_today_patients"`
	Next7DaysCount     int64  `json:"next_7_days_count"`
	Next7DaysCents     int64  `json:"next_7_days_cents"`
	Next7DaysPatients  int64  `json:"next_7_days_patients"`
	ReceivedMonthCents int64  `json:"received_month_cents"`
	PlannedMonthCents  int64  `json:"planned_month_cents"`
	ReceivedPercent    int    `json:"received_percent"`
	Aging              []aged `json:"aging"`
	Groups             struct {
		Overdue  group `json:"overdue"`
		DueToday group `json:"due_today"`
		Upcoming group `json:"upcoming"`
		Paid     group `json:"paid"`
	} `json:"groups"`
}

type aged struct {
	Band       string `json:"band"`
	Count      int64  `json:"count"`
	TotalCents int64  `json:"total_cents"`
}

// receivables lista as contas a receber (como admin) com a query informada.
func (c clinic) receivables(t *testing.T, query string) []receivable {
	t.Helper()
	w := c.api.as(c.Admin).do("GET", "/api/v1/receivables"+query, "")
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	return decode[[]receivable](t, w)
}

func (c clinic) summary(t *testing.T, query string) summary {
	t.Helper()
	w := c.api.as(c.Reception).do("GET", "/api/v1/receivables/summary"+query, "")
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	return decode[summary](t, w)
}

// installmentsBody monta as parcelas: pares vencimento (dias a partir de
// hoje) e valor, na ordem das parcelas.
func installmentsBody(pairs ...int) string {
	var parts []string
	for i := 0; i < len(pairs); i += 2 {
		parts = append(parts, fmt.Sprintf(`{"number":%d,"due_date":%q,"amount_cents":%d}`, i/2+1, day(pairs[i]), pairs[i+1]))
	}
	return `{"installments":[` + strings.Join(parts, ",") + `]}`
}

func (c clinic) setInstallments(t *testing.T, quote, body string) {
	t.Helper()
	w := c.api.as(c.Reception).do("PUT", "/api/v1/quotes/"+quote+"/installments", body)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
}

// quoteFor cria e aceita um orçamento de R$ 2.700,00 do paciente e do
// dentista informados; devolve o id e o número.
func (c clinic) quoteFor(t *testing.T, patient, dentist string) (id string, number int) {
	t.Helper()
	w := c.api.do("POST", "/api/v1/quotes", fmt.Sprintf(
		`{"patient_id":%q,"dentist_id":%q,"discount_cents":0,"items":[{"procedure_id":%q,"quantity":1,"discount_cents":0}]}`,
		patient, dentist, c.proc))
	require.Equal(t, http.StatusCreated, w.Code, w.Body.String())
	q := decode[struct {
		ID     string `json:"id"`
		Number int    `json:"number"`
	}](t, w)
	for _, step := range []string{"present", "accept"} {
		w := c.api.do("POST", "/api/v1/quotes/"+q.ID+"/"+step, "")
		require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	}
	return q.ID, q.Number
}

var visitBase = time.Date(2030, 3, 4, 12, 0, 0, 0, time.UTC)

// visitCharge conclui uma consulta avulsa do paciente com o dentista (um
// procedimento de R$ 150,00) e devolve a cobrança gerada, com a data de
// cobrança em offset dias a partir de hoje.
func (c clinic) visitCharge(t *testing.T, n int, patient, dentist string, offset int) string {
	t.Helper()
	cat := c.api.createID("/api/v1/procedure-categories", fmt.Sprintf(`{"name":"Cat %d"}`, n))
	proc := c.api.createID("/api/v1/procedures", fmt.Sprintf(
		`{"category_id":%q,"name":"Limpeza %d","price_cents":15000,"duration_minutes":30}`, cat, n))
	room := c.api.createID("/api/v1/rooms", fmt.Sprintf(`{"name":"Sala %d","color":"#3366ff"}`, n))
	start := visitBase.Add(time.Duration(n) * time.Hour)
	appt := c.api.createID("/api/v1/appointments", fmt.Sprintf(
		`{"patient_id":%q,"dentist_id":%q,"room_id":%q,"starts_at":%q,"ends_at":%q}`,
		patient, dentist, room, start.Format(time.RFC3339), start.Add(30*time.Minute).Format(time.RFC3339)))
	status := func(s string) {
		w := c.api.do("POST", "/api/v1/appointments/"+appt+"/status", fmt.Sprintf(`{"status":%q}`, s))
		require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	}
	for _, s := range []string{"confirmed", "checked_in", "in_treatment"} {
		status(s)
	}
	w := c.api.do("PUT", "/api/v1/appointments/"+appt+"/procedures", fmt.Sprintf(`{"items":[{"procedure_id":%q,"quantity":1}]}`, proc))
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	status("completed")

	w = c.api.do("GET", "/api/v1/visit-charges?patient_id="+patient, "")
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	for _, ch := range decode[[]struct {
		ID            string `json:"id"`
		AppointmentID string `json:"appointment_id"`
	}](t, w) {
		if ch.AppointmentID == appt {
			_, err := c.pool.Exec(context.Background(), `update visit_charges set charge_date = $1 where id = $2`, day(offset), ch.ID)
			require.NoError(t, err)
			return ch.ID
		}
	}
	t.Fatalf("sem cobrança para a consulta %s", appt)
	return ""
}

func (c clinic) payCharge(t *testing.T, charge string, cents int, extra string) {
	t.Helper()
	w := c.api.as(c.Reception).do("POST", "/api/v1/payments", fmt.Sprintf(
		`{"visit_charge_id":%q,"method":"pix","amount_cents":%d,"paid_at":%q%s}`, charge, cents, day(0), extra))
	require.Equal(t, http.StatusCreated, w.Code, w.Body.String())
}

func (c clinic) secondDentist(t *testing.T) string {
	t.Helper()
	return testutil.NewUser(t, c.pool, c.Clinic.ID, auth.Dentist).ID.String()
}

// Critério de aceite: orçamento de R$ 2.700,00 em 6x; R$ 450 quitam a
// parcela 1; mais R$ 200 deixam a 2 com R$ 250; o estorno devolve R$ 450.
func TestListInstallments(t *testing.T) {
	f := newFixture(t)
	c := f.A
	c.setSix(t, c.accepted)

	rows := c.receivables(t, "")

	require.Len(t, rows, 3, "vencida, hoje e a de daqui a 30 dias: o padrão é 30d")
	first := rows[0]
	assert.Equal(t, "installment", first.Kind)
	assert.Equal(t, c.accepted, *first.QuoteID)
	assert.Nil(t, first.VisitChargeID)
	assert.Equal(t, c.patient, first.PatientID)
	assert.Equal(t, "Paciente "+c.Clinic.TradeName, first.PatientName)
	assert.Equal(t, 1, *first.Origin.InstallmentNumber)
	assert.Equal(t, 6, *first.Origin.InstallmentCount)
	assert.NotNil(t, first.Origin.QuoteNumber)
	assert.Nil(t, first.Origin.PlanNumber)
	assert.Nil(t, first.Origin.ProcedureName)
	assert.Equal(t, day(-3), first.DueDate)
	assert.Equal(t, "boleto", *first.Method)
	assert.Equal(t, int64(45000), first.AmountCents)
	assert.Equal(t, int64(45000), first.OpenCents)
	assert.Equal(t, "overdue", first.Status)
	assert.Equal(t, 3, first.Days)
	assert.Equal(t, []string{"overdue", "due_today", "upcoming"}, []string{rows[0].Status, rows[1].Status, rows[2].Status})

	c.pay(t, c.accepted, 45000)
	rows = c.receivables(t, "")
	require.Len(t, rows, 2, "a parcela 1 saiu de Em aberto")
	assert.Equal(t, 2, *rows[0].Origin.InstallmentNumber)

	second := c.pay(t, c.accepted, 20000)
	rows = c.receivables(t, "")
	assert.Equal(t, int64(25000), rows[0].OpenCents)
	assert.Equal(t, int64(45000), rows[0].AmountCents)

	w := c.api.as(c.Reception).do("POST", "/api/v1/payments/"+second+"/refund", `{"amount_cents":20000,"reason":"Estorno de teste"}`)
	require.Equal(t, http.StatusCreated, w.Code, w.Body.String())
	rows = c.receivables(t, "")
	assert.Equal(t, int64(45000), rows[0].OpenCents, "o estorno reabre a parcela")
}

func TestListQuoteBalanceMovesToReceivedWhenPaid(t *testing.T) {
	f := newFixture(t)
	c := f.A

	rows := c.receivables(t, "")

	require.Len(t, rows, 1)
	r := rows[0]
	assert.Equal(t, "quote_balance", r.Kind)
	assert.Equal(t, c.accepted, *r.QuoteID)
	assert.Nil(t, r.Origin.InstallmentNumber)
	assert.Nil(t, r.Method)
	assert.Equal(t, day(0), r.DueDate, "vence na data do aceite")
	assert.Equal(t, "due_today", r.Status)
	assert.Equal(t, int64(quoteTotal), r.OpenCents)

	c.pay(t, c.accepted, 100000)
	rows = c.receivables(t, "")
	require.Len(t, rows, 1)
	assert.Equal(t, int64(170000), rows[0].OpenCents, "pagou uma parte")
	assert.Equal(t, int64(quoteTotal), rows[0].AmountCents)

	c.pay(t, c.accepted, 170000)
	assert.Empty(t, c.receivables(t, ""))
	paid := c.receivables(t, "?status=paid")
	require.Len(t, paid, 1)
	assert.Equal(t, "paid", paid[0].Status)
	assert.Equal(t, int64(0), paid[0].OpenCents)
	assert.Equal(t, int64(quoteTotal), paid[0].AmountCents)
	assert.Equal(t, "pix", *paid[0].Method, "forma do último pagamento")
}

func TestListInstallmentsPaidInMonthShowsLastPaymentMethod(t *testing.T) {
	f := newFixture(t)
	c := f.A
	c.setInstallments(t, c.accepted, installmentsBody(0, 100000, 10, 170000))
	w := c.api.as(c.Reception).do("POST", "/api/v1/payments", fmt.Sprintf(
		`{"quote_id":%q,"method":"credit_card","installments":3,"amount_cents":100000,"paid_at":%q}`, c.accepted, day(0)))
	require.Equal(t, http.StatusCreated, w.Code, w.Body.String())

	paid := c.receivables(t, "?status=paid")

	require.Len(t, paid, 1)
	assert.Equal(t, 1, *paid[0].Origin.InstallmentNumber)
	assert.Equal(t, "credit_card", *paid[0].Method)
	assert.Equal(t, 3, *paid[0].Installments)
	assert.Equal(t, 2, *c.receivables(t, "")[0].Origin.InstallmentNumber)
}

func TestListVisitCharge(t *testing.T) {
	f := newFixture(t)
	c := f.A
	// sem orçamento aceito de saldo: o do fixture sai da lista com parcelas quitadas
	c.setInstallments(t, c.accepted, installmentsBody(60, quoteTotal))
	charge := c.visitCharge(t, 1, c.patient, c.Dentist.ID.String(), 0)

	rows := c.receivables(t, "?due=7d")

	require.Len(t, rows, 1)
	r := rows[0]
	assert.Equal(t, "visit_charge", r.Kind)
	assert.Equal(t, charge, *r.VisitChargeID)
	assert.Nil(t, r.QuoteID)
	assert.Equal(t, "Limpeza 1", *r.Origin.ProcedureName)
	assert.Nil(t, r.Origin.PlanNumber, "consulta avulsa")
	assert.Nil(t, r.Method, "em aberto: sem forma")
	assert.Equal(t, int64(15000), r.AmountCents)
	assert.Equal(t, "due_today", r.Status)

	c.payCharge(t, charge, 5000, "")
	assert.Equal(t, int64(10000), c.receivables(t, "?due=7d")[0].OpenCents)

	c.payCharge(t, charge, 10000, "")
	assert.Empty(t, c.receivables(t, "?due=7d"), "paga, saiu de Em aberto")
	paid := c.receivables(t, "?status=paid")
	require.Len(t, paid, 1)
	assert.Equal(t, charge, *paid[0].VisitChargeID)
	assert.Equal(t, "paid", paid[0].Status)
	assert.Equal(t, int64(15000), paid[0].AmountCents)
	assert.Equal(t, "pix", *paid[0].Method)
}

func TestListVisitChargeCourtesyAndCancelledStayOut(t *testing.T) {
	f := newFixture(t)
	c := f.A
	c.setInstallments(t, c.accepted, installmentsBody(60, quoteTotal))
	free := c.visitCharge(t, 1, c.patient, c.Dentist.ID.String(), 0)
	c.visitCharge(t, 2, c.patient, c.Dentist.ID.String(), 0)

	w := c.api.as(c.Admin).do("POST", "/api/v1/visit-charges/"+free+"/discount", `{"discount_cents":15000,"reason":"Cortesia"}`)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())

	rows := c.receivables(t, "?due=7d")

	require.Len(t, rows, 1, "a cortesia não é conta a receber")
	assert.Equal(t, "Limpeza 2", *rows[0].Origin.ProcedureName)
}

func TestListDiscountedVisitChargeUsesNetAmount(t *testing.T) {
	f := newFixture(t)
	c := f.A
	c.setInstallments(t, c.accepted, installmentsBody(60, quoteTotal))
	charge := c.visitCharge(t, 1, c.patient, c.Dentist.ID.String(), 0)
	w := c.api.as(c.Admin).do("POST", "/api/v1/visit-charges/"+charge+"/discount", `{"discount_cents":5000,"reason":"Desconto"}`)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())

	rows := c.receivables(t, "?due=7d")

	require.Len(t, rows, 1)
	assert.Equal(t, int64(10000), rows[0].AmountCents)
	assert.Equal(t, int64(10000), rows[0].OpenCents)
}

func TestListFiltersOrderAndPagination(t *testing.T) {
	f := newFixture(t)
	c := f.A
	dentistB := c.secondDentist(t)
	patientB := c.api.createID("/api/v1/patients", `{"full_name":"Beatriz Souza"}`)
	c.setInstallments(t, c.accepted, installmentsBody(-3, 100000, 0, 100000, 30, 70000))
	other, otherNumber := c.quoteFor(t, patientB, dentistB)
	c.setInstallments(t, other, installmentsBody(5, 100000, 60, 170000))

	tests := []struct {
		name  string
		query string
		want  []string // "quote#parcela" na ordem da lista
	}{
		{"padrão: em aberto, 30 dias", "", []string{"-3", "0", "5", "30"}},
		{"vencidas", "?status=overdue", []string{"-3"}},
		{"7 dias", "?due=7d", []string{"-3", "0", "5"}},
		{"tudo", "?due=all", []string{"-3", "0", "5", "30", "60"}},
		{"todas: quitadas fora do mês não entram", "?status=all&due=7d", []string{"-3", "0", "5"}},
		{"recebidas sem nada pago", "?status=paid", nil},
		{"dentista B", "?dentist_id=" + dentistB, []string{"5"}},
		{"dentista A", "?dentist_id=" + c.Dentist.ID.String(), []string{"-3", "0", "30"}},
		{"dentista de outra clínica", "?dentist_id=" + f.B.Dentist.ID.String(), nil},
		{"busca pelo nome, sem acento e sem caixa", "?q=BEATRIZ", []string{"5"}},
		{"busca pelo sobrenome", "?q=souza", []string{"5"}},
		{"busca pelo número do orçamento", fmt.Sprintf("?q=%%23%04d", otherNumber), []string{"5"}},
		{"busca sem resultado", "?q=zzz", nil},
		{"busca e dentista juntos", "?q=beatriz&dentist_id=" + c.Dentist.ID.String(), nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got []string
			for _, r := range c.receivables(t, tt.query) {
				got = append(got, fmt.Sprint(daysFromToday(t, r.DueDate)))
			}
			assert.Equal(t, tt.want, got)
		})
	}

	t.Run("paginação", func(t *testing.T) {
		w := c.api.as(c.Admin).do("GET", "/api/v1/receivables?page=2&page_size=3", "")
		require.Equal(t, http.StatusOK, w.Code, w.Body.String())
		assert.Contains(t, w.Body.String(), `"meta":{"page":2,"page_size":3,"total":4}`)
		assert.Len(t, decode[[]receivable](t, w), 1)
		w = c.api.as(c.Admin).do("GET", "/api/v1/receivables?page=9&page_size=3", "")
		assert.Equal(t, `{"data":[],"meta":{"page":9,"page_size":3,"total":4}}`, strings.TrimSpace(w.Body.String()))
	})
}

// Vários vencimentos no mesmo dia, do mesmo paciente: a ordem tem de ser a
// mesma em toda chamada e em toda página, com as parcelas pelo número.
func TestListOrderIsStableWithSameDueDate(t *testing.T) {
	f := newFixture(t)
	c := f.A
	// seis parcelas no mesmo dia: com o id aleatório decidindo, a chance de
	// saírem em ordem por acaso é de 1 em 720
	c.setInstallments(t, c.accepted, installmentsBody(5, 45000, 5, 45000, 5, 45000, 5, 45000, 5, 45000, 5, 45000))
	second, _ := c.quoteFor(t, c.patient, c.Dentist.ID.String())
	c.setInstallments(t, second, installmentsBody(5, 100000, 5, 170000))
	c.visitCharge(t, 1, c.patient, c.Dentist.ID.String(), 5)

	// "orçamento.parcela", ou "visita" na cobrança
	label := func(r receivable) string {
		if r.Origin.QuoteNumber == nil {
			return "visita"
		}
		return fmt.Sprintf("%d.%d", *r.Origin.QuoteNumber, *r.Origin.InstallmentNumber)
	}
	labels := func(rows []receivable) []string {
		var out []string
		for _, r := range rows {
			out = append(out, label(r))
		}
		return out
	}
	listed := c.receivables(t, "?due=all")
	first := labels(listed)
	require.Len(t, first, 9)
	num := 1 << 30
	for _, r := range listed {
		if r.Origin.QuoteNumber != nil {
			num = min(num, *r.Origin.QuoteNumber)
		}
	}
	var want []string
	for i := 1; i <= 6; i++ {
		want = append(want, fmt.Sprintf("%d.%d", num, i))
	}
	for i := 1; i <= 2; i++ {
		want = append(want, fmt.Sprintf("%d.%d", num+1, i))
	}
	want = append(want, "visita")

	t.Run("parcelas em ordem de número, orçamento por número, visita por último", func(t *testing.T) {
		assert.Equal(t, want, first)
	})
	t.Run("chamadas seguidas devolvem a mesma ordem", func(t *testing.T) {
		for range 5 {
			assert.Equal(t, first, labels(c.receivables(t, "?due=all")))
		}
	})
	t.Run("a paginação não repete nem perde linhas", func(t *testing.T) {
		var got []string
		for page := 1; page <= 5; page++ {
			got = append(got, labels(c.receivables(t, fmt.Sprintf("?due=all&page=%d&page_size=2", page)))...)
		}
		assert.Equal(t, first, got)
		assert.Empty(t, c.receivables(t, "?due=all&page=6&page_size=2"))
	})
	t.Run("a exportação segue a mesma ordem", func(t *testing.T) {
		w := c.api.as(c.Admin).do("GET", "/api/v1/receivables/export?due=all", "")
		require.Equal(t, http.StatusOK, w.Code, w.Body.String())
		lines := strings.Split(strings.TrimSuffix(strings.TrimPrefix(w.Body.String(), "\xEF\xBB\xBF"), "\r\n"), "\r\n")
		require.Len(t, lines, 10, w.Body.String())
		for i, line := range lines[1:] {
			origin := strings.Split(line, ";")[1]
			if want[i] == "visita" {
				assert.Contains(t, origin, "consulta avulsa")
				continue
			}
			q, p, _ := strings.Cut(want[i], ".")
			assert.Contains(t, origin, fmt.Sprintf("#%04s · parcela %s de", q, p))
		}
	})
}

func daysFromToday(t *testing.T, due string) int {
	t.Helper()
	d, err := time.Parse("2006-01-02", due)
	require.NoError(t, err)
	n, err := time.Parse("2006-01-02", day(0))
	require.NoError(t, err)
	return int(d.Sub(n).Hours() / 24)
}

func TestListFilterValidation(t *testing.T) {
	f := newFixture(t)
	c := f.A
	tests := []struct {
		query string
		field string
	}{
		{"?status=late", "status"},
		{"?due=90d", "due"},
		{"?dentist_id=nao-e-uuid", "dentist_id"},
		{"?page=0", "page"},
		{"?page_size=101", "page_size"},
	}
	for _, path := range []string{"/api/v1/receivables", "/api/v1/receivables/summary", "/api/v1/receivables/export"} {
		for _, tt := range tests {
			if strings.Contains(tt.query, "page") && path != "/api/v1/receivables" {
				continue
			}
			t.Run(path+tt.query, func(t *testing.T) {
				w := c.api.as(c.Admin).do("GET", path+tt.query, "")
				require.Equal(t, http.StatusUnprocessableEntity, w.Code, w.Body.String())
				assert.NotEmpty(t, decodeError(t, w).Fields[tt.field])
			})
		}
	}
}

func TestSummary(t *testing.T) {
	f := newFixture(t)
	c := f.A
	dentistB := c.secondDentist(t)
	// q1: parcela 1 vencida há 40 dias e a 2 de hoje, quitadas; a 3, daqui a 5 dias, em aberto
	c.setInstallments(t, c.accepted, installmentsBody(-40, 70000, 0, 100000, 5, 100000))
	c.pay(t, c.accepted, 170000)
	// q2: sem parcelas, aceito hoje: saldo de R$ 2.700 que vence hoje
	c.quoteFor(t, c.patient, c.Dentist.ID.String())
	// q3: uma parcela de R$ 2.700 vencida há 100 dias, do dentista B
	q3, _ := c.quoteFor(t, c.patient, dentistB)
	c.setInstallments(t, q3, installmentsBody(-100, quoteTotal))

	s := c.summary(t, "")

	assert.Equal(t, int64(1), s.OverdueCount)
	assert.Equal(t, int64(quoteTotal), s.OverdueCents)
	assert.Equal(t, int64(quoteTotal), s.DueTodayCents)
	assert.Equal(t, int64(100000), s.Next7DaysCents)
	assert.GreaterOrEqual(t, s.ReceivedMonthCents, int64(100000), "a parcela de hoje, quitada, é do mês")
	assert.GreaterOrEqual(t, s.PlannedMonthCents, s.ReceivedMonthCents+int64(quoteTotal), "o saldo de hoje também é previsto")
	assert.Equal(t, []aged{{"1_30", 0, 0}, {"31_60", 0, 0}, {"61_90", 0, 0}, {"over_90", 1, quoteTotal}}, s.Aging)
	assert.Equal(t, group{1, quoteTotal}, s.Groups.Overdue)
	assert.Equal(t, group{1, quoteTotal}, s.Groups.DueToday)
	assert.Equal(t, group{1, 100000}, s.Groups.Upcoming)
	assert.Equal(t, group{0, 0}, s.Groups.Paid)

	t.Run("os grupos seguem o filtro; os indicadores não", func(t *testing.T) {
		got := c.summary(t, "?dentist_id="+dentistB)
		assert.Equal(t, group{1, quoteTotal}, got.Groups.Overdue)
		assert.Equal(t, group{}, got.Groups.DueToday)
		assert.Equal(t, group{}, got.Groups.Upcoming)
		got.Groups = s.Groups
		assert.Equal(t, s, got)
	})
	t.Run("grupos batem com a lista", func(t *testing.T) {
		got := c.summary(t, "?status=all&due=all")
		var total int64
		for _, r := range c.receivables(t, "?status=all&due=all&page_size=100") {
			if r.Status == "paid" {
				total += r.AmountCents
			} else {
				total += r.OpenCents
			}
		}
		assert.Equal(t, total, got.Groups.Overdue.TotalCents+got.Groups.DueToday.TotalCents+got.Groups.Upcoming.TotalCents+got.Groups.Paid.TotalCents)
	})
	t.Run("vencidas só: grupos ocultos zeram", func(t *testing.T) {
		got := c.summary(t, "?status=overdue")
		assert.Equal(t, group{1, quoteTotal}, got.Groups.Overdue)
		assert.Equal(t, group{}, got.Groups.DueToday)
		assert.Equal(t, group{}, got.Groups.Upcoming)
	})
}

// Os indicadores trazem a quantidade de contas e de pacientes distintos, e
// as contas de uma origem qualquer (parcela, saldo, cobrança) entram na conta.
func TestSummaryCountsAccountsAndDistinctPatients(t *testing.T) {
	f := newFixture(t)
	c := f.A
	dentist := c.Dentist.ID.String()
	p2 := c.api.createID("/api/v1/patients", `{"full_name":"Segundo Paciente"}`)
	// p1: duas parcelas vencidas e a de daqui a 3 dias
	c.setInstallments(t, c.accepted, installmentsBody(-2, 100000, -1, 100000, 3, 70000))
	// p2: uma vencida
	q2, _ := c.quoteFor(t, p2, dentist)
	c.setInstallments(t, q2, installmentsBody(-5, quoteTotal))
	// p1: uma parcela hoje e outra no último dia da semana
	q3, _ := c.quoteFor(t, c.patient, dentist)
	c.setInstallments(t, q3, installmentsBody(0, 100000, 7, 170000))
	// p2: uma parcela hoje, uma cobrança de visita hoje e, em outro orçamento,
	// uma parcela em 4 dias e outra fora da semana (dia 8)
	q4, _ := c.quoteFor(t, p2, dentist)
	c.setInstallments(t, q4, installmentsBody(0, quoteTotal))
	c.visitCharge(t, 1, p2, dentist, 0)
	q5, _ := c.quoteFor(t, p2, dentist)
	c.setInstallments(t, q5, installmentsBody(4, 100000, 8, 170000))

	s := c.summary(t, "")

	assert.Equal(t, int64(3), s.OverdueCount)
	assert.Equal(t, int64(2), s.OverduePatients)
	assert.Equal(t, int64(3), s.DueTodayCount, "parcela de p1, parcela de p2 e cobrança de p2")
	assert.Equal(t, int64(2), s.DueTodayPatients)
	assert.Equal(t, int64(3), s.Next7DaysCount, "dias 3, 4 e 7; o dia 8 fica de fora")
	assert.Equal(t, int64(2), s.Next7DaysPatients)

	t.Run("não mudam com os filtros, e batem com as linhas da lista", func(t *testing.T) {
		got := c.summary(t, "?status=paid&q=Segundo")
		assert.Equal(t, s.OverdueCount, got.OverdueCount)
		assert.Equal(t, s.OverduePatients, got.OverduePatients)
		assert.Equal(t, s.DueTodayCount, got.DueTodayCount)
		assert.Equal(t, s.DueTodayPatients, got.DueTodayPatients)
		assert.Equal(t, s.Next7DaysCount, got.Next7DaysCount)
		assert.Equal(t, s.Next7DaysPatients, got.Next7DaysPatients)

		counts := map[string]int64{}
		patients := map[string]map[string]bool{}
		for _, r := range c.receivables(t, "?status=all&due=7d&page_size=100") {
			if r.Status == "paid" || r.Days > 7 {
				continue
			}
			counts[r.Status]++
			if patients[r.Status] == nil {
				patients[r.Status] = map[string]bool{}
			}
			patients[r.Status][r.PatientID] = true
		}
		assert.Equal(t, s.OverdueCount, counts["overdue"])
		assert.Equal(t, s.OverduePatients, int64(len(patients["overdue"])))
		assert.Equal(t, s.DueTodayCount, counts["due_today"])
		assert.Equal(t, s.DueTodayPatients, int64(len(patients["due_today"])))
		assert.Equal(t, s.Next7DaysCount, counts["upcoming"])
		assert.Equal(t, s.Next7DaysPatients, int64(len(patients["upcoming"])))
	})
}

func TestSummaryIncludesVisitChargesAndPaidGroup(t *testing.T) {
	f := newFixture(t)
	c := f.A
	c.setInstallments(t, c.accepted, installmentsBody(60, quoteTotal))
	paid := c.visitCharge(t, 1, c.patient, c.Dentist.ID.String(), 0)
	c.visitCharge(t, 2, c.patient, c.Dentist.ID.String(), -2)
	c.payCharge(t, paid, 15000, "")

	s := c.summary(t, "?status=all&due=7d")

	assert.Equal(t, int64(1), s.OverdueCount)
	assert.Equal(t, int64(15000), s.OverdueCents)
	assert.Equal(t, int64(0), s.DueTodayCents)
	assert.Equal(t, group{1, 15000}, s.Groups.Overdue)
	assert.Equal(t, group{1, 15000}, s.Groups.Paid)
	assert.GreaterOrEqual(t, s.ReceivedMonthCents, int64(15000), "a cobrança de hoje, paga, é do mês")
}

func TestExport(t *testing.T) {
	f := newFixture(t)
	c := f.A
	c.setInstallments(t, c.accepted, installmentsBody(-1, 100000, 0, 170000))
	paid := c.visitCharge(t, 1, c.patient, c.Dentist.ID.String(), 0)
	c.payCharge(t, paid, 15000, "")
	name := "Paciente " + c.Clinic.TradeName

	w := c.api.as(c.Reception).do("GET", "/api/v1/receivables/export?status=all", "")

	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	assert.Equal(t, "text/csv; charset=utf-8", w.Header().Get("Content-Type"))
	assert.Equal(t, `attachment; filename="contas-a-receber-`+day(0)+`.csv"`, w.Header().Get("Content-Disposition"))
	body := w.Body.String()
	require.True(t, strings.HasPrefix(body, "\xEF\xBB\xBF"), "BOM para o Excel")
	lines := strings.Split(strings.TrimSuffix(strings.TrimPrefix(body, "\xEF\xBB\xBF"), "\r\n"), "\r\n")
	require.Len(t, lines, 4, body)
	assert.Equal(t, "Paciente;Origem;Vencimento;Valor (R$);Forma;Situação;Recebimento", lines[0])
	assert.Regexp(t, "^"+name+`;Orçamento #\d{4} · parcela 1 de 2;`+dmy(-1)+`;1000,00;—;Vencida há 1 dia;$`, lines[1])
	assert.Regexp(t, "^"+name+`;Orçamento #\d{4} · parcela 2 de 2;`+dmy(0)+`;1700,00;—;Vence hoje;$`, lines[2])
	assert.Equal(t, name+";Limpeza 1 · consulta avulsa;"+dmy(0)+";150,00;PIX;Recebida;"+dmy(0), lines[3])

	t.Run("segue o filtro", func(t *testing.T) {
		w := c.api.as(c.Admin).do("GET", "/api/v1/receivables/export?status=overdue", "")
		lines := strings.Split(strings.TrimSuffix(strings.TrimPrefix(w.Body.String(), "\xEF\xBB\xBF"), "\r\n"), "\r\n")
		assert.Len(t, lines, 2)
	})
}

func dmy(offset int) string {
	t, _ := time.Parse("2006-01-02", day(offset))
	return t.Format("02/01/2006")
}

func TestReceivablesRoles(t *testing.T) {
	f := newFixture(t)
	c := f.A
	paths := []string{"/api/v1/receivables", "/api/v1/receivables/summary", "/api/v1/receivables/export"}
	tests := []struct {
		name string
		user testutil.User
		want int
	}{
		{"admin", c.Admin, http.StatusOK},
		{"recepção", c.Reception, http.StatusOK},
		{"dentista", c.Dentist, http.StatusForbidden},
	}
	for _, path := range paths {
		for _, tt := range tests {
			t.Run(tt.name+" "+path, func(t *testing.T) {
				w := c.api.as(tt.user).do("GET", path, "")
				assert.Equal(t, tt.want, w.Code, w.Body.String())
			})
		}
		t.Run("sem login "+path, func(t *testing.T) {
			w := api{t: t, h: c.api.h}.do("GET", path, "")
			assert.Equal(t, http.StatusUnauthorized, w.Code)
		})
	}
}

// Isolamento (AGENTS.md §6): a clínica B não vê as contas da A.
func TestReceivablesTenantIsolation(t *testing.T) {
	f := newFixture(t)
	a, b := f.A, f.B
	a.setSix(t, a.accepted)
	a.quoteFor(t, a.patient, a.Dentist.ID.String())
	charge := a.visitCharge(t, 1, a.patient, a.Dentist.ID.String(), -1)
	a.payCharge(t, charge, 15000, "")
	a.pay(t, a.accepted, 45000)
	require.Greater(t, len(a.receivables(t, "?status=all&due=all")), 5, "a clínica A tem contas")
	// a clínica B tem só o saldo do orçamento aceito dela
	onlyB := func(t *testing.T, rows []receivable) {
		t.Helper()
		for _, r := range rows {
			assert.Equal(t, b.patient, r.PatientID)
			assert.Equal(t, b.accepted, *r.QuoteID)
		}
	}

	t.Run("lista só tem as dela", func(t *testing.T) {
		for _, q := range []string{"", "?status=all&due=all", "?q=paciente"} {
			rows := b.receivables(t, q)
			require.Len(t, rows, 1, q)
			onlyB(t, rows)
		}
		for _, q := range []string{"?status=paid", "?status=overdue", "?dentist_id=" + a.Dentist.ID.String()} {
			assert.Empty(t, b.receivables(t, q), q)
		}
	})
	t.Run("resumo só soma as dela", func(t *testing.T) {
		got := b.summary(t, "?status=all&due=all")
		assert.Equal(t, summary{
			DueTodayCount: 1, DueTodayPatients: 1, DueTodayCents: quoteTotal, PlannedMonthCents: quoteTotal,
			Aging:  []aged{{"1_30", 0, 0}, {"31_60", 0, 0}, {"61_90", 0, 0}, {"over_90", 0, 0}},
			Groups: summary{}.Groups,
		}.withDueToday(), got)
		assert.Equal(t, group{}, b.summary(t, "?dentist_id="+a.Dentist.ID.String()).Groups.DueToday)
	})
	t.Run("exportação só tem as dela", func(t *testing.T) {
		w := b.api.as(b.Admin).do("GET", "/api/v1/receivables/export?status=all&due=all", "")
		require.Equal(t, http.StatusOK, w.Code)
		assert.Equal(t, 2, strings.Count(w.Body.String(), "\r\n"), "cabeçalho e a linha da B")
		w = b.api.as(b.Admin).do("GET", "/api/v1/receivables/export?dentist_id="+a.Dentist.ID.String(), "")
		assert.Equal(t, "\xEF\xBB\xBFPaciente;Origem;Vencimento;Valor (R$);Forma;Situação;Recebimento\r\n", w.Body.String())
	})
	t.Run("a clínica A segue com as dela", func(t *testing.T) {
		for _, r := range a.receivables(t, "?status=all&due=all") {
			assert.Equal(t, a.patient, r.PatientID)
		}
		got := a.summary(t, "")
		assert.NotZero(t, got.OverdueCents+got.DueTodayCents)
		assert.NotZero(t, got.OverdueCount+got.DueTodayCount, "as contas da A não somem")
	})
}

// withDueToday completa o grupo "vence hoje" do resumo esperado da clínica B.
func (s summary) withDueToday() summary {
	s.Groups.DueToday = group{1, quoteTotal}
	return s
}

func TestListSendsEmptyArrayNotNull(t *testing.T) {
	f := newFixture(t)

	w := f.B.api.as(f.B.Admin).do("GET", "/api/v1/receivables?"+url.Values{"status": {"paid"}}.Encode(), "")

	assert.JSONEq(t, `{"data":[],"meta":{"page":1,"page_size":20,"total":0}}`, w.Body.String())
}
