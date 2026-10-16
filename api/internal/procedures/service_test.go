//go:build integration

package procedures_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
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
	svc := procedures.NewService(procedures.NewRepository(q))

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
	svc := procedures.NewService(procedures.NewRepository(q))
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
	svc := procedures.NewService(procedures.NewRepository(db.New(env.Pool)))

	err := database.WithTx(ctx, env.Pool, func(q *db.Queries) error {
		require.NoError(t, svc.SeedDefaults(ctx, q, env.A.Clinic.ID))
		return assert.AnError
	})
	require.ErrorIs(t, err, assert.AnError)
	cs, _ := all(t, svc, env.A.Clinic.ID)
	assert.Empty(t, cs)
}
