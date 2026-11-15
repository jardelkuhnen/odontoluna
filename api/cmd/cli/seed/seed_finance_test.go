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
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/testutil"
	"github.com/jardelkuhnen/odontoluna/api/internal/receivables"
)

// receivableGroups lê os grupos de contas a receber pelo service, como GET
// /receivables/summary, com todas as situações e o vencimento dado.
func receivableGroups(t *testing.T, pool *pgxpool.Pool, clinicID uuid.UUID, due string, now time.Time) receivables.Groups {
	t.Helper()
	svc := receivables.NewService(pool, receivables.NewRepository(db.New(pool)), newDemoBilling(pool).payments)
	sum, err := svc.Summary(context.Background(), clinicID, receivables.Filter{Status: receivables.FilterAll, Due: due}, now)
	require.NoError(t, err)
	return sum.Groups
}

// O seed fecha o cenário de contas a receber do Financeiro (JBK-129) e uma
// segunda rodada não muda as contagens nem duplica nada.
func TestDemoReceivablesScenario(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.NewDB(t)

	clinicID, err := Demo(ctx, pool)
	require.NoError(t, err)
	now := time.Now()
	first := receivableGroups(t, pool, clinicID, receivables.Due30Days, now)

	// No filtro padrão da tela (próximos 30 dias): 4 vencidas, 2 para hoje, 4 a
	// vencer e 5 recebidas no mês.
	assert.EqualValues(t, 4, first.Overdue.Count)
	assert.EqualValues(t, 2, first.DueToday.Count)
	assert.EqualValues(t, 4, first.Upcoming.Count)
	assert.EqualValues(t, 5, first.Paid.Count)
	// Nada a vencer além dos 30 dias: tudo igual sem o limite.
	assert.Equal(t, first, receivableGroups(t, pool, clinicID, receivables.DueAll, now))

	// Segunda rodada: nada muda.
	_, err = Demo(ctx, pool)
	require.NoError(t, err)
	assert.Equal(t, first, receivableGroups(t, pool, clinicID, receivables.Due30Days, now))
	var installments int
	require.NoError(t, pool.QueryRow(ctx, "select count(*) from quote_installments").Scan(&installments))
	assert.Equal(t, 6+5+2, installments)
}
