//go:build integration

package seed

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jardelkuhnen/odontoluna/api/internal/db"
	"github.com/jardelkuhnen/odontoluna/api/internal/payables"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/br"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/testutil"
	"github.com/jardelkuhnen/odontoluna/api/internal/receivables"
)

type financeSummary struct {
	receivable receivables.Groups
	payable    payables.Groups
}

// summaries lê os grupos das duas listas pelos services, como GET
// /receivables/summary e GET /payables/summary, com o filtro dado.
func summaries(t *testing.T, pool *pgxpool.Pool, due string, now time.Time) financeSummary {
	t.Helper()
	ctx := context.Background()
	clinicID := onlyClinicID(t, pool)
	billing := newDemoBilling(pool)
	rsvc := receivables.NewService(pool, receivables.NewRepository(db.New(pool)), billing.payments)
	rs, err := rsvc.Summary(ctx, clinicID, receivables.Filter{Status: receivables.FilterAll, Due: due}, now)
	require.NoError(t, err)
	ps, err := payables.NewService(pool, payables.NewRepository(db.New(pool)), nil).
		Summary(ctx, clinicID, payables.Filter{Status: payables.FilterAll, Due: due})
	require.NoError(t, err)
	return financeSummary{receivable: rs.Groups, payable: ps.Groups}
}

func onlyClinicID(t *testing.T, pool *pgxpool.Pool) (id uuid.UUID) {
	t.Helper()
	require.NoError(t, pool.QueryRow(context.Background(), "select id from clinics limit 1").Scan(&id))
	return id
}

// O seed fecha os dois cenários do Financeiro (JBK-129) e uma segunda rodada
// não muda as contagens nem duplica nada.
func TestDemoFinanceScenarios(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.NewDB(t)

	_, err := Demo(ctx, pool)
	require.NoError(t, err)
	now := time.Now()
	first := summaries(t, pool, receivables.Due30Days, now)

	// A receber, no filtro padrão da tela (próximos 30 dias): 4 vencidas, 2 para
	// hoje, 4 a vencer e 6 recebidas no mês (a 6ª é a parcela atrasada quitada
	// neste mês, JBK-145).
	r := first.receivable
	assert.EqualValues(t, 4, r.Overdue.Count)
	assert.EqualValues(t, 2, r.DueToday.Count)
	assert.EqualValues(t, 4, r.Upcoming.Count)
	assert.EqualValues(t, 6, r.Paid.Count)
	// Uma das recebidas venceu antes deste mês e foi paga neste: Recebidas é
	// pelo dia do pagamento, e o recebido do mês a inclui.
	assertLatePaidThisMonth(t, pool, now)
	// Nada a vencer além dos 30 dias: tudo igual sem o limite.
	assert.Equal(t, first.receivable, summaries(t, pool, receivables.DueAll, now).receivable)

	// A pagar: 1 vencida, 1 para hoje, 5 a vencer e 3 pagas no mês. As duas
	// contas geradas pela baixa das mensais caem a até 30 dias, menos no dia 1
	// de mês com 31 dias (vencimento limitado ao dia 1).
	p := summaries(t, pool, payables.DueAll, now).payable
	assert.EqualValues(t, 1, p.Overdue.Count)
	assert.EqualValues(t, 1, p.DueToday.Count)
	assert.EqualValues(t, 5, p.Upcoming.Count)
	assert.EqualValues(t, 3, p.Paid.Count)
	today := validUntil(now, 0)
	if today.Day() != 1 || time.Date(today.Year(), today.Month()+1, 0, 0, 0, 0, 0, time.UTC).Day() != 31 {
		assert.Equal(t, p, first.payable)
	}

	// Cobertura das categorias e das contas mensais.
	var categories, monthly, generated int
	require.NoError(t, pool.QueryRow(ctx, `select count(distinct category), count(*) filter (where recurrence = 'monthly'),
		count(*) filter (where previous_id is not null) from payables`).Scan(&categories, &monthly, &generated))
	assert.Equal(t, 7, categories)
	assert.Equal(t, 8, monthly, "6 mensais criadas e as 2 geradas pela baixa")
	assert.Equal(t, 2, generated)

	// Segunda rodada: nada muda.
	_, err = Demo(ctx, pool)
	require.NoError(t, err)
	assert.Equal(t, first.receivable, summaries(t, pool, receivables.Due30Days, now).receivable)
	assert.Equal(t, first.payable, summaries(t, pool, receivables.Due30Days, now).payable)
	var payablesTotal, installmentsTotal int
	require.NoError(t, pool.QueryRow(ctx, "select count(*) from payables").Scan(&payablesTotal))
	require.NoError(t, pool.QueryRow(ctx, "select count(*) from quote_installments").Scan(&installmentsTotal))
	assert.Equal(t, 8+2, payablesTotal)
	assert.Equal(t, 6+5+2, installmentsTotal)
}

// assertLatePaidThisMonth confere que há uma parcela recebida com vencimento
// antes do mês corrente e pagamento dentro dele, e que o recebido do mês é o
// líquido do livro (pagamentos menos estornos pelo dia do pagamento).
func assertLatePaidThisMonth(t *testing.T, pool *pgxpool.Pool, now time.Time) {
	t.Helper()
	ctx := context.Background()
	clinicID := onlyClinicID(t, pool)
	billing := newDemoBilling(pool)
	svc := receivables.NewService(pool, receivables.NewRepository(db.New(pool)), billing.payments)
	f := receivables.Filter{Status: receivables.FilterPaid, Due: receivables.DueAll}
	rows, err := svc.Export(ctx, clinicID, f, now)
	require.NoError(t, err)
	monthStart := validUntil(now, 1-now.In(br.SaoPaulo).Day())
	late := 0
	for _, r := range rows {
		assert.False(t, r.PaidOn.Before(monthStart), "toda recebida foi paga neste mês")
		if r.DueDate.Before(monthStart) {
			late++
			assert.Equal(t, receivables.KindInstallment, r.Kind)
		}
	}
	assert.Equal(t, 1, late, "uma parcela atrasada de mês anterior, quitada neste mês")

	var net int64
	require.NoError(t, pool.QueryRow(ctx, `select coalesce(sum(case kind when 'payment' then amount_cents else -amount_cents end), 0)
		from payments where paid_at >= $1`, monthStart).Scan(&net))
	s, err := svc.Summary(ctx, clinicID, receivables.Filter{Status: receivables.FilterAll, Due: receivables.DueAll}, now)
	require.NoError(t, err)
	assert.EqualValues(t, net, s.ReceivedMonthCents)
	assert.Positive(t, net)
}
