//go:build integration

package procedures_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jardelkuhnen/odontoluna/api/internal/db"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/database"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/httpx"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/testutil"
	"github.com/jardelkuhnen/odontoluna/api/internal/procedures"
)

func all(t *testing.T, svc *procedures.Service, clinicID uuid.UUID) ([]procedures.Category, []procedures.Procedure) {
	t.Helper()
	ctx := context.Background()
	cs, err := svc.ListCategories(ctx, clinicID)
	require.NoError(t, err)
	ps, total, err := svc.List(ctx, clinicID, procedures.ListFilter{Page: httpx.Pagination{Page: 1, PageSize: httpx.MaxPageSize * 10}})
	require.NoError(t, err)
	require.Equal(t, int64(len(ps)), total)
	return cs, ps
}

// SeedDefaults cria o catálogo padrão só na clínica pedida e é idempotente.
func TestSeedDefaults(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	env := testutil.TwoClinics(t)
	q := db.New(env.Pool)
	svc := procedures.NewService(env.Pool, procedures.NewRepository(q))

	require.NoError(t, database.WithTx(ctx, env.Pool, func(q *db.Queries) error {
		return svc.SeedDefaults(ctx, q, env.A.Clinic.ID)
	}))
	cs, ps := all(t, svc, env.A.Clinic.ID)
	require.NotEmpty(t, cs)
	assert.Equal(t, "Diagnóstico", cs[0].Name)
	for i, c := range cs {
		assert.Equal(t, int32(i), c.Position, c.Name)
	}
	require.NotEmpty(t, ps)
	codes := map[string]bool{}
	for _, p := range ps {
		require.NotNil(t, p.Code)
		codes[*p.Code] = true
		assert.Positive(t, int64(p.PriceCents), *p.Code)
	}
	assert.True(t, codes["DX-VISIT"])
	assert.Len(t, codes, len(ps), "códigos únicos")

	// de novo: nada muda
	require.NoError(t, svc.SeedDefaults(ctx, q, env.A.Clinic.ID))
	cs2, ps2 := all(t, svc, env.A.Clinic.ID)
	assert.Equal(t, cs, cs2)
	assert.Equal(t, ps, ps2)

	// a clínica B continua vazia
	bCats, bProcs := all(t, svc, env.B.Clinic.ID)
	assert.Empty(t, bCats)
	assert.Empty(t, bProcs)
}

// Clínica que já tem categoria, mesmo arquivada, não recebe o catálogo
// padrão: o admin já mexeu no catálogo.
func TestSeedDefaultsSkipsClinicWithCategories(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	env := testutil.TwoClinics(t)
	q := db.New(env.Pool)
	svc := procedures.NewService(env.Pool, procedures.NewRepository(q))
	c, err := svc.CreateCategory(ctx, env.A.Clinic.ID, procedures.CategoryData{Name: "Minha"})
	require.NoError(t, err)
	require.NoError(t, svc.ArchiveCategory(ctx, env.A.Clinic.ID, c.ID))

	require.NoError(t, svc.SeedDefaults(ctx, q, env.A.Clinic.ID))
	cs, ps := all(t, svc, env.A.Clinic.ID)
	assert.Empty(t, cs)
	assert.Empty(t, ps)
}

// Falha no meio desfaz tudo quando o chamador usa transação.
func TestSeedDefaultsRollsBackWithCaller(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	env := testutil.TwoClinics(t)
	svc := procedures.NewService(env.Pool, procedures.NewRepository(db.New(env.Pool)))

	err := database.WithTx(ctx, env.Pool, func(q *db.Queries) error {
		require.NoError(t, svc.SeedDefaults(ctx, q, env.A.Clinic.ID))
		return assert.AnError
	})
	require.ErrorIs(t, err, assert.AnError)
	cs, _ := all(t, svc, env.A.Clinic.ID)
	assert.Empty(t, cs)
}

// blocked é o tempo em que a operação concorrente tem de continuar parada
// esperando o lock da categoria.
const blocked = 300 * time.Millisecond

// lockCategory abre uma transação que trava a categoria (como o service faz)
// e devolve a transação aberta.
func lockCategory(t *testing.T, env testutil.Clinics, id uuid.UUID) (pgx.Tx, *db.Queries) {
	t.Helper()
	ctx := context.Background()
	tx, err := env.Pool.Begin(ctx)
	require.NoError(t, err)
	t.Cleanup(func() { _ = tx.Rollback(ctx) })
	q := db.New(tx)
	_, err = q.LockProcedureCategory(ctx, db.LockProcedureCategoryParams{ID: id, ClinicID: env.A.Clinic.ID})
	require.NoError(t, err)
	return tx, q
}

func async(fn func() error) <-chan error {
	done := make(chan error, 1)
	go func() { done <- fn() }()
	return done
}

func requireBlocked(t *testing.T, done <-chan error) {
	t.Helper()
	select {
	case err := <-done:
		t.Fatalf("a operação não esperou o lock da categoria (err: %v)", err)
	case <-time.After(blocked):
	}
}

// Arquivar a categoria espera quem está pondo um procedimento nela e, depois,
// vê o procedimento: conflito, em vez de esconder o procedimento.
func TestArchiveCategoryWaitsForProcedureInsert(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	env := testutil.TwoClinics(t)
	svc := procedures.NewService(env.Pool, procedures.NewRepository(db.New(env.Pool)))
	cat, err := svc.CreateCategory(ctx, env.A.Clinic.ID, procedures.CategoryData{Name: "Cirurgia"})
	require.NoError(t, err)

	tx, q := lockCategory(t, env, cat.ID)
	done := async(func() error { return svc.ArchiveCategory(ctx, env.A.Clinic.ID, cat.ID) })
	requireBlocked(t, done)

	_, err = q.CreateProcedure(ctx, db.CreateProcedureParams{
		ClinicID: env.A.Clinic.ID, CategoryID: cat.ID, Name: "Extração", PriceCents: 100, DurationMinutes: 30,
	})
	require.NoError(t, err)
	require.NoError(t, tx.Commit(ctx))
	assert.ErrorIs(t, <-done, procedures.ErrCategoryInUse)
}

// Criar ou mover procedimento espera quem está arquivando a categoria e,
// depois, recusa a categoria arquivada.
func TestProcedureWriteWaitsForCategoryArchive(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	env := testutil.TwoClinics(t)
	svc := procedures.NewService(env.Pool, procedures.NewRepository(db.New(env.Pool)))
	a := env.A.Clinic.ID
	origem, err := svc.CreateCategory(ctx, a, procedures.CategoryData{Name: "Origem"})
	require.NoError(t, err)
	p, err := svc.Create(ctx, a, procedures.Data{CategoryID: origem.ID, Name: "Extração", DurationMinutes: 30})
	require.NoError(t, err)

	for name, write := range map[string]func(categoryID uuid.UUID) error{
		"criar": func(id uuid.UUID) error {
			_, err := svc.Create(ctx, a, procedures.Data{CategoryID: id, Name: "Novo", DurationMinutes: 30})
			return err
		},
		"mover": func(id uuid.UUID) error {
			_, err := svc.Update(ctx, a, p.ID, procedures.Data{CategoryID: id, Name: "Extração", DurationMinutes: 30})
			return err
		},
	} {
		t.Run(name, func(t *testing.T) {
			cat, err := svc.CreateCategory(ctx, a, procedures.CategoryData{Name: "Destino " + name})
			require.NoError(t, err)

			tx, q := lockCategory(t, env, cat.ID)
			done := async(func() error { return write(cat.ID) })
			requireBlocked(t, done)

			n, err := q.ArchiveProcedureCategory(ctx, db.ArchiveProcedureCategoryParams{ID: cat.ID, ClinicID: a})
			require.NoError(t, err)
			require.Equal(t, int64(1), n)
			require.NoError(t, tx.Commit(ctx))
			assert.ErrorIs(t, <-done, procedures.ErrInvalidCategory)
		})
	}
}

// Os limites de preço e duração do DTO também valem no banco.
func TestProcedureLimitsInDatabase(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	env := testutil.TwoClinics(t)
	svc := procedures.NewService(env.Pool, procedures.NewRepository(db.New(env.Pool)))
	cat, err := svc.CreateCategory(ctx, env.A.Clinic.ID, procedures.CategoryData{Name: "Prótese"})
	require.NoError(t, err)
	q := db.New(env.Pool)

	for _, tt := range []struct {
		price   int64
		minutes int32
		ok      bool
	}{
		{0, 5, true},
		{100_000_000, 480, true},
		{-1, 30, false},
		{100_000_001, 30, false},
		{100, 4, false},
		{100, 481, false},
	} {
		_, err := q.CreateProcedure(ctx, db.CreateProcedureParams{
			ClinicID: env.A.Clinic.ID, CategoryID: cat.ID, Name: "X", PriceCents: tt.price, DurationMinutes: tt.minutes,
		})
		if tt.ok {
			assert.NoError(t, err, "%d centavos, %d min", tt.price, tt.minutes)
			continue
		}
		var pgErr *pgconn.PgError
		if assert.True(t, errors.As(err, &pgErr), "%d centavos, %d min: %v", tt.price, tt.minutes, err) {
			assert.Equal(t, "23514", pgErr.Code, "check_violation")
		}
	}
}
