//go:build integration

package database_test

import (
	"context"
	"testing"

	"github.com/newrelic/go-agent/v3/newrelic"
	"github.com/newrelic/go-agent/v3/newrelic/integrationsupport"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jardelkuhnen/odontoluna/api/internal/db"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/database"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/testutil"
)

// slowEverything faz toda query virar Slow SQL trace, para o teste enxergar o
// que o agente enviaria. O resto é o padrão do SDK, que envia parâmetros: só
// o tracer do pool os segura.
func slowEverything(c *newrelic.Config) { c.DatastoreTracer.SlowQuery.Threshold = 0 }

func newApp() integrationsupport.ExpectApp {
	return integrationsupport.NewTestApp(integrationsupport.SampleEverythingReplyFn, integrationsupport.DTEnabledCfgFn, slowEverything)
}

// Cada query do sqlc e a transação viram DatastoreSegment dentro da
// transação do New Relic, sem mudar o código gerado.
func TestPoolRecordsDatastoreSegmentsInsideTransaction(t *testing.T) {
	t.Parallel()
	pool := testutil.NewDB(t)
	app := newApp()
	txn := app.StartTransaction("req")
	ctx := newrelic.NewContext(context.Background(), txn)

	err := database.WithTx(ctx, pool, func(q *db.Queries) error {
		_, err := q.CreateClinic(ctx, db.CreateClinicParams{TradeName: "Clínica", DocumentType: "cnpj", Document: "12345678000190"})
		return err
	})
	require.NoError(t, err)
	txn.End()

	const scope = "OtherTransaction/Go/req"
	app.ExpectMetricsPresent(t, []integrationsupport.WantMetric{
		{Name: "Datastore/statement/Postgres/clinics/insert", Scope: scope},
		// BEGIN e COMMIT da transação entram como operação "other".
		{Name: "Datastore/operation/Postgres/other", Scope: scope},
		{Name: "Datastore/Postgres/all", Forced: true},
	})
}

// Os valores da query (CPF, telefone, documento) não saem nos Slow SQL
// traces: o SQL vai com $1, e os parâmetros ficam de fora.
func TestPoolSendsNoQueryParameters(t *testing.T) {
	t.Parallel()
	pool := testutil.NewDB(t)
	app := newApp()
	txn := app.StartTransaction("req")
	ctx := newrelic.NewContext(context.Background(), txn)

	var got string
	require.NoError(t, pool.QueryRow(ctx, "select $1::text", "12345678900").Scan(&got))
	txn.End()

	assert.Equal(t, "12345678900", got)
	app.ExpectSlowQueries(t, []integrationsupport.WantSlowQuery{{
		Count:      1,
		MetricName: "Datastore/operation/Postgres/select",
		Query:      "select $1::text",
		TxnName:    "OtherTransaction/Go/req",
		Params:     nil, // qualquer parâmetro presente reprova o teste
	}})
}

func TestPoolWithoutTransactionStillWorks(t *testing.T) {
	t.Parallel()
	pool := testutil.NewDB(t)

	var n int
	require.NoError(t, pool.QueryRow(context.Background(), "select 1").Scan(&n))

	assert.Equal(t, 1, n)
}
