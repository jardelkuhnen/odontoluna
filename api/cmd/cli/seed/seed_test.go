//go:build integration

package seed_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jardelkuhnen/odontoluna/api/cmd/cli/seed"
	"github.com/jardelkuhnen/odontoluna/api/internal/authhttp"
	"github.com/jardelkuhnen/odontoluna/api/internal/db"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/auth"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/testutil"
	"github.com/jardelkuhnen/odontoluna/api/internal/users"
)

func TestDemoIdempotentAndLogin(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.NewDB(t)

	first, err := seed.Demo(ctx, pool)
	require.NoError(t, err)
	second, err := seed.Demo(ctx, pool)
	require.NoError(t, err)
	assert.Equal(t, first, second)

	var clinics, members int
	require.NoError(t, pool.QueryRow(ctx, "select count(*) from clinics").Scan(&clinics))
	require.NoError(t, pool.QueryRow(ctx, "select count(*) from users where clinic_id = $1", first).Scan(&members))
	assert.Equal(t, 1, clinics)
	assert.Equal(t, 3, members)

	var patientCount, procedureCount, categoryCount int
	require.NoError(t, pool.QueryRow(ctx, "select count(*) from patients where clinic_id = $1 and cpf is not null and phone like '55%' and zip_code is not null", first).Scan(&patientCount))
	require.NoError(t, pool.QueryRow(ctx, "select count(*) from procedures where clinic_id = $1", first).Scan(&procedureCount))
	require.NoError(t, pool.QueryRow(ctx, "select count(*) from procedure_categories where clinic_id = $1", first).Scan(&categoryCount))
	assert.Equal(t, 15, patientCount)
	assert.Equal(t, 10, categoryCount)
	assert.Positive(t, procedureCount)

	// Agenda: a semana corrente, em vários estados, com notas e horário.
	var apptCount, statusCount, noteCount, hourCount, roomCount int
	require.NoError(t, pool.QueryRow(ctx, "select count(*), count(distinct status) from appointments where clinic_id = $1", first).Scan(&apptCount, &statusCount))
	// O estado depende do dia da execução; nota só existe em consulta concluída.
	require.NoError(t, pool.QueryRow(ctx, "select count(*) from visit_notes n join appointments a on a.id = n.appointment_id where n.clinic_id = $1 and a.status <> 'completed'", first).Scan(&noteCount))
	require.NoError(t, pool.QueryRow(ctx, "select count(*) from clinic_hours where clinic_id = $1", first).Scan(&hourCount))
	require.NoError(t, pool.QueryRow(ctx, "select count(*) from rooms where clinic_id = $1", first).Scan(&roomCount))
	assert.Equal(t, 31, apptCount) // 23 da semana + 6 manutenções do plano ortodôntico + a próxima manutenção marcada do segundo plano + a consulta avulsa cobrada
	assert.GreaterOrEqual(t, statusCount, 3)
	assert.Zero(t, noteCount)
	assert.Equal(t, 11, hourCount)
	assert.Equal(t, 2, roomCount)

	// Anamneses e responsáveis: os menores têm responsável; rodar de novo
	// não duplica a anamnese.
	var anamneses, critical, minorsWithoutGuardian int
	require.NoError(t, pool.QueryRow(ctx, "select count(*), count(*) filter (where cardinality(allergies) > 0 or asa_status in ('III','IV')) from patient_anamneses where clinic_id = $1", first).Scan(&anamneses, &critical))
	require.NoError(t, pool.QueryRow(ctx, "select count(*) from patients where clinic_id = $1 and birth_date > now() - interval '18 years' and (guardian_name is null or guardian_cpf is null)", first).Scan(&minorsWithoutGuardian))
	assert.Equal(t, 6, anamneses)
	assert.Equal(t, 3, critical)
	assert.Zero(t, minorsWithoutGuardian)

	// Odontograma: um paciente com marcações (restaurações, uma cárie
	// planejada e aparelho), cada uma com seu evento; rodar de novo não duplica.
	var marks, events, plannedCavities, brackets int
	require.NoError(t, pool.QueryRow(ctx, `select count(*), count(*) filter (where kind = 'cavity' and status = 'planned'),
		count(*) filter (where kind = 'bracket') from odontogram_marks where clinic_id = $1`, first).Scan(&marks, &plannedCavities, &brackets))
	require.NoError(t, pool.QueryRow(ctx, "select count(*) from odontogram_events where clinic_id = $1", first).Scan(&events))
	assert.Equal(t, 19, marks)
	assert.Equal(t, 1, plannedCavities)
	assert.Equal(t, 12, brackets)
	assert.Equal(t, marks, events)

	// Orçamentos: todos os estados, totais coerentes com os itens.
	var quoteCount, quoteStatuses, badTotals, itemless int
	require.NoError(t, pool.QueryRow(ctx, "select count(*), count(distinct status) from quotes where clinic_id = $1", first).Scan(&quoteCount, &quoteStatuses))
	require.NoError(t, pool.QueryRow(ctx, `select count(*) from quotes q where q.clinic_id = $1
		and q.total_cents <> (select coalesce(sum(total_cents), 0) from quote_items where quote_id = q.id and not informational) - q.discount_cents`, first).Scan(&badTotals))
	require.NoError(t, pool.QueryRow(ctx, "select count(*) from quotes q where q.clinic_id = $1 and not exists (select 1 from quote_items where quote_id = q.id)", first).Scan(&itemless))
	assert.Equal(t, 12, quoteCount) // 10 demo + os dois dos planos de ortodontia
	assert.Equal(t, 4, quoteStatuses)
	assert.Zero(t, badTotals)
	assert.Zero(t, itemless)

	// Pagamentos: só em orçamento aceito, com parcial, quitado, forma variada
	// e um estorno; nenhum orçamento paga além do total.
	var payCount, refundCount, methodCount, badPayQuotes, overpaid, fullyPaid, partial int
	require.NoError(t, pool.QueryRow(ctx, `select count(*) filter (where kind = 'payment'), count(*) filter (where kind = 'refund'),
		count(distinct method) from payments where clinic_id = $1 and quote_id is not null`, first).Scan(&payCount, &refundCount, &methodCount))
	require.NoError(t, pool.QueryRow(ctx, `select count(*) from payments p join quotes q on q.id = p.quote_id
		where p.clinic_id = $1 and q.status <> 'accepted'`, first).Scan(&badPayQuotes))
	require.NoError(t, pool.QueryRow(ctx, `select
		count(*) filter (where due < 0), count(*) filter (where due = 0), count(*) filter (where due > 0)
		from (select q.total_cents - coalesce(sum(case p.kind when 'payment' then p.amount_cents else -p.amount_cents end), 0) as due
			from quotes q join payments p on p.quote_id = q.id where q.clinic_id = $1 group by q.id) t`, first).Scan(&overpaid, &fullyPaid, &partial))
	assert.Equal(t, 9, payCount, "6 dos orçamentos demo e 3 dos orçamentos dos planos de ortodontia (parcelados)")
	assert.Equal(t, 1, refundCount)
	assert.GreaterOrEqual(t, methodCount, 4)
	assert.Zero(t, badPayQuotes)
	assert.Zero(t, overpaid)
	assert.Equal(t, 1, fullyPaid)
	assert.Equal(t, 4, partial, "os dois orçamentos demo parciais e os dois dos planos de ortodontia")

	// Planos: dois de ortodontia ativos (o primeiro com reajuste e 6 manutenções feitas, o
	// segundo sem visitas e com a próxima marcada) e um em rascunho.
	var planStatuses string
	var planCount, sessions, prices, informational, procedureRows int
	require.NoError(t, pool.QueryRow(ctx, "select count(*), string_agg(status, ',' order by number) from treatment_plans where clinic_id = $1", first).Scan(&planCount, &planStatuses))
	require.NoError(t, pool.QueryRow(ctx, `select count(*) from treatment_plan_sessions s join treatment_plan_items i on i.id = s.item_id
		where s.clinic_id = $1 and i.item_type = 'maintenance'`, first).Scan(&sessions))
	require.NoError(t, pool.QueryRow(ctx, "select count(*) from treatment_plan_maintenance_prices where clinic_id = $1", first).Scan(&prices))
	require.NoError(t, pool.QueryRow(ctx, "select count(*) from quote_items where clinic_id = $1 and informational", first).Scan(&informational))
	require.NoError(t, pool.QueryRow(ctx, "select count(*) from appointment_procedures where clinic_id = $1 and plan_item_id is not null", first).Scan(&procedureRows))
	assert.Equal(t, 3, planCount)
	assert.Equal(t, "active,active,draft", planStatuses)
	assert.Equal(t, 6, sessions)
	assert.Equal(t, 3, prices, "preço inicial e reajuste do primeiro plano + preço inicial do segundo")
	assert.Equal(t, 2, informational, "a manutenção entra no orçamento como linha informativa")
	assert.Equal(t, 6, procedureRows, "cada sessão gerou a linha do que foi feito")

	// Próxima manutenção: um plano ativo de ortodontia com ela marcada e outro pendente.
	var scheduledNext, pendingPlans int
	require.NoError(t, pool.QueryRow(ctx, `select count(*) from appointments
		where clinic_id = $1 and maintenance and treatment_plan_id is not null and status = 'scheduled' and starts_at > now()`, first).Scan(&scheduledNext))
	require.NoError(t, pool.QueryRow(ctx, `select count(*) from treatment_plans p where p.clinic_id = $1 and p.kind = 'orthodontics' and p.status = 'active'
		and not exists (select 1 from appointments a where a.clinic_id = p.clinic_id and a.treatment_plan_id = p.id and a.maintenance
			and a.status in ('scheduled', 'confirmed', 'checked_in', 'in_treatment'))`, first).Scan(&pendingPlans))
	assert.Equal(t, 1, scheduledNext)
	assert.Equal(t, 1, pendingPlans)

	// Cobranças de manutenção: 6 (uma por visita), 4 pagas, 1 parcial e 1 em
	// aberto; só a última, de depois do reajuste, vale R$ 220,00.
	var charges, paidCharges, partialCharges, openCharges, at220, visitPayments int
	require.NoError(t, pool.QueryRow(ctx, `select count(*), count(*) filter (where status = 'paid'),
		count(*) filter (where status = 'open' and paid > 0), count(*) filter (where status = 'open' and paid = 0),
		count(*) filter (where amount_cents = 22000)
		from (select c.*, coalesce((select sum(amount_cents) from payments p where p.visit_charge_id = c.id and p.kind = 'payment'), 0) as paid
			from visit_charges c where c.clinic_id = $1 and c.kind = 'maintenance') t`, first).Scan(&charges, &paidCharges, &partialCharges, &openCharges, &at220))
	require.NoError(t, pool.QueryRow(ctx, "select count(*) from payments where clinic_id = $1 and visit_charge_id is not null", first).Scan(&visitPayments))
	assert.Equal(t, 6, charges)
	assert.Equal(t, 4, paidCharges)
	assert.Equal(t, 1, partialCharges)
	assert.Equal(t, 1, openCharges)
	assert.Equal(t, 1, at220)
	assert.Equal(t, 5, visitPayments)

	// Consulta avulsa: a limpeza concluída da agenda tem uma cobrança em aberto
	// pelo preço do catálogo, sem plano.
	var standalone, standaloneOpen int
	require.NoError(t, pool.QueryRow(ctx, `select count(*), count(*) filter (where status = 'open' and plan_id is null and amount_cents > 0)
		from visit_charges where clinic_id = $1 and kind = 'procedure'`, first).Scan(&standalone, &standaloneOpen))
	assert.Equal(t, 1, standalone)
	assert.Equal(t, 1, standaloneOpen)

	// Estoque: 8 materiais, ficha de 4 procedimentos, luvas abaixo do mínimo (3)
	// e elástico negativo (−2) pelas seis manutenções.
	var materials, sheets, belowMin int
	var gloves, elastic float64
	require.NoError(t, pool.QueryRow(ctx, "select count(*) from materials where clinic_id = $1", first).Scan(&materials))
	require.NoError(t, pool.QueryRow(ctx, "select count(distinct procedure_id) from procedure_materials where clinic_id = $1", first).Scan(&sheets))
	require.NoError(t, pool.QueryRow(ctx, "select count(*) from material_balances where clinic_id = $1 and below_min", first).Scan(&belowMin))
	require.NoError(t, pool.QueryRow(ctx, "select balance::float8 from material_balances where clinic_id = $1 and name = 'Luvas'", first).Scan(&gloves))
	require.NoError(t, pool.QueryRow(ctx, "select balance::float8 from material_balances where clinic_id = $1 and name = 'Elástico'", first).Scan(&elastic))
	assert.Equal(t, 8, materials)
	assert.Equal(t, 4, sheets)
	assert.Equal(t, 2, belowMin)
	assert.Equal(t, 3.0, gloves)
	assert.Equal(t, -2.0, elastic)

	c, err := db.New(pool).GetClinic(ctx, first)
	require.NoError(t, err)
	assert.Equal(t, "São Paulo", *c.City)
	assert.Equal(t, "America/Sao_Paulo", c.Timezone)

	q := db.New(pool)
	svc := authhttp.NewService(pool, authhttp.NewRepository(q),
		users.NewService(pool, users.NewRepository(q)), auth.NewJWT([]byte(testutil.JWTSecret)))
	for email, role := range map[string]auth.Role{
		"admin@demo.odontoluna.dev":    auth.Admin,
		"dentista@demo.odontoluna.dev": auth.Dentist,
		"recepcao@demo.odontoluna.dev": auth.Reception,
	} {
		s, err := svc.Login(ctx, email, seed.Password)
		require.NoError(t, err, email)
		assert.Equal(t, role, s.User.Role, email)
		assert.Equal(t, first, s.User.ClinicID, email)

		u, err := q.GetUserByEmail(ctx, email)
		require.NoError(t, err)
		assert.NotNil(t, u.EmailVerifiedAt, email)
	}
}
