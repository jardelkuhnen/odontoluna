//go:build integration

package seed

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jardelkuhnen/odontoluna/api/internal/db"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/database"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/testutil"
)

// legacySeed reproduz um banco semeado por versão anterior do seed: a agenda,
// os orçamentos, os pagamentos e os planos existem, mas não há estoque nem
// cobranças de visita (o seed de antes do #59 e do #60). Com upTo "base" só o
// primeiro bloco (clínica, catálogo, pacientes e agenda) foi gravado, como
// numa execução interrompida.
//
// Com upTo "legacy-prices" o banco é o "legacy" com as datas dos preços da
// manutenção como o seed antigo as gravava: o preço inicial começa no dia do
// seed (depois das sessões já feitas) e o reajuste 60 dias à frente.
func legacySeed(t *testing.T, pool *pgxpool.Pool, upTo string) uuid.UUID {
	t.Helper()
	ctx := context.Background()
	var clinicID uuid.UUID
	err := database.WithTx(ctx, pool, func(q *db.Queries) error {
		var err error
		if clinicID, err = seedClinic(ctx, q); err != nil {
			return err
		}
		if err = seedCatalog(ctx, pool, q, clinicID); err != nil {
			return err
		}
		if err = seedPatients(ctx, q, clinicID); err != nil {
			return err
		}
		return seedAppointments(ctx, q, clinicID, time.Now())
	})
	require.NoError(t, err)
	if upTo == "base" {
		return clinicID
	}
	now := time.Now()
	require.NoError(t, completeFinishedAppointments(ctx, pool, clinicID, now))
	require.NoError(t, seedQuotes(ctx, pool, clinicID, now))
	require.NoError(t, seedPayments(ctx, pool, clinicID, now))
	require.NoError(t, seedPlans(ctx, pool, clinicID, now))
	// Antes do #60 as sessões não geravam cobrança; antes do #59 não havia
	// movimentação de estoque (e a tabela de movimentações é só de inclusão).
	_, err = pool.Exec(ctx, "delete from visit_charges where clinic_id = $1", clinicID)
	require.NoError(t, err)
	for _, stmt := range []string{
		"alter table stock_movements disable trigger stock_movements_no_change",
		"delete from stock_movements where clinic_id = $1",
		"delete from procedure_materials where clinic_id = $1",
		"delete from materials where clinic_id = $1",
		"alter table stock_movements enable trigger stock_movements_no_change",
	} {
		if strings.Contains(stmt, "$1") {
			_, err = pool.Exec(ctx, stmt, clinicID)
		} else {
			_, err = pool.Exec(ctx, stmt)
		}
		require.NoError(t, err, stmt)
	}
	if upTo == "legacy-prices" {
		_, err = pool.Exec(ctx, `update treatment_plan_maintenance_prices set starts_on =
			case when price_cents = 22000 then current_date + 60 else current_date end where clinic_id = $1`, clinicID)
		require.NoError(t, err)
	}
	return clinicID
}

type snapshot struct {
	Appointments, Sessions, QuotePayments, VisitPayments, Charges, Materials, Plans, Patients int
	ChargeAmounts                                                                             string
}

func take(t *testing.T, pool *pgxpool.Pool, clinicID uuid.UUID) snapshot {
	t.Helper()
	ctx := context.Background()
	var s snapshot
	count := func(dst *int, query string) {
		require.NoError(t, pool.QueryRow(ctx, query, clinicID).Scan(dst))
	}
	count(&s.Appointments, "select count(*) from appointments where clinic_id = $1")
	count(&s.Sessions, "select count(*) from treatment_plan_sessions where clinic_id = $1")
	count(&s.QuotePayments, "select count(*) from payments where clinic_id = $1 and quote_id is not null")
	count(&s.VisitPayments, "select count(*) from payments where clinic_id = $1 and visit_charge_id is not null")
	count(&s.Charges, "select count(*) from visit_charges where clinic_id = $1 and kind = 'maintenance'")
	count(&s.Materials, "select count(*) from materials where clinic_id = $1")
	count(&s.Plans, "select count(*) from treatment_plans where clinic_id = $1")
	count(&s.Patients, "select count(*) from patients where clinic_id = $1")
	require.NoError(t, pool.QueryRow(ctx,
		"select coalesce(string_agg(amount_cents::text, ',' order by charge_date, id), '') from visit_charges where clinic_id = $1 and kind = 'maintenance'",
		clinicID).Scan(&s.ChargeAmounts))
	return s
}

// Rodar o seed atual sobre um banco semeado por versões anteriores não falha,
// completa o que falta (estoque, cobranças e pagamentos de visita), não
// duplica nem altera o que já existia, e é idempotente.
func TestDemoOverLegacySeededDatabase(t *testing.T) {
	t.Parallel()
	for _, upTo := range []string{"legacy", "legacy-prices", "base"} {
		t.Run(upTo, func(t *testing.T) {
			t.Parallel()
			ctx := context.Background()
			pool := testutil.NewDB(t)
			clinicID := legacySeed(t, pool, upTo)
			before := take(t, pool, clinicID)

			got, err := Demo(ctx, pool)
			require.NoError(t, err, "seed atual sobre banco antigo")
			assert.Equal(t, clinicID, got)
			after := take(t, pool, clinicID)

			// O que já existia continua igual.
			assert.Equal(t, before.Patients, after.Patients)
			assert.GreaterOrEqual(t, after.Appointments, before.Appointments)
			if upTo != "base" {
				// Só a consulta avulsa cobrada é nova (o seed dela é posterior), e os
				// pagamentos dos orçamentos dos planos, que o seed do Financeiro acrescenta.
				assert.Equal(t, before.Appointments+1, after.Appointments)
				assert.Equal(t, before.Sessions, after.Sessions)
				assert.Equal(t, before.QuotePayments+len(demoPlanPayments), after.QuotePayments)
				assert.Equal(t, before.Plans, after.Plans)
			}
			// E o que faltava nasceu: estoque, seis cobranças e cinco pagamentos de visita.
			assert.Equal(t, 8, after.Materials)
			assert.Equal(t, 6, after.Sessions)
			assert.Equal(t, 6, after.Charges)
			assert.Equal(t, 5, after.VisitPayments)
			// Só a última cobrança, de depois do reajuste, vale R$ 220,00; no seed
			// antigo o reajuste ainda não valia e as seis saem a R$ 200,00.
			want := "20000,20000,20000,20000,20000,22000"
			if upTo == "legacy-prices" {
				want = "20000,20000,20000,20000,20000,20000"
			}
			assert.Equal(t, want, after.ChargeAmounts)

			// Segunda rodada: nada muda.
			_, err = Demo(ctx, pool)
			require.NoError(t, err)
			assert.Equal(t, after, take(t, pool, clinicID))
		})
	}
}
