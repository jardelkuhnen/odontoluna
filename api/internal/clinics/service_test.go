//go:build integration

package clinics_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jardelkuhnen/odontoluna/api/internal/clinics"
	"github.com/jardelkuhnen/odontoluna/api/internal/db"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/httpx"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/testutil"
)

func ptr[T any](v T) *T { return &v }

func TestServiceGetAndUpdate(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	env := testutil.TwoClinics(t)
	svc := clinics.NewService(clinics.NewRepository(db.New(env.Pool)))

	got, err := svc.Get(ctx, env.A.Clinic.ID)
	require.NoError(t, err)
	assert.Equal(t, env.A.Clinic.TradeName, got.TradeName)
	assert.Equal(t, "America/Sao_Paulo", got.Timezone)

	updated, err := svc.Update(ctx, env.A.Clinic.ID, clinics.Data{
		TradeName: " Sorriso ", DocumentType: clinics.DocumentCPF, Document: "529.982.247-25",
		City: ptr("Manaus"), State: ptr("am"), Timezone: "America/Manaus",
	})
	require.NoError(t, err)
	assert.Equal(t, clinics.Data{
		TradeName: "Sorriso", DocumentType: clinics.DocumentCPF, Document: "52998224725",
		City: ptr("Manaus"), State: ptr("AM"), Timezone: "America/Manaus",
	}, updated.Data)
	assert.Equal(t, env.A.Clinic.ID, updated.ID)
	assert.True(t, updated.UpdatedAt.After(got.UpdatedAt), "updated_at avança")

	again, err := svc.Get(ctx, env.A.Clinic.ID)
	require.NoError(t, err)
	assert.Equal(t, updated, again)

	b, err := svc.Get(ctx, env.B.Clinic.ID)
	require.NoError(t, err)
	assert.Equal(t, env.B.Clinic.TradeName, b.TradeName, "a B não muda")
}

func TestServiceInvalidKeepsData(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	env := testutil.TwoClinics(t)
	svc := clinics.NewService(clinics.NewRepository(db.New(env.Pool)))
	before, err := svc.Get(ctx, env.A.Clinic.ID)
	require.NoError(t, err)

	_, err = svc.Update(ctx, env.A.Clinic.ID, clinics.Data{
		TradeName: "X", DocumentType: clinics.DocumentCNPJ, Document: "11222333000182", Timezone: "America/Sao_Paulo",
	})
	assert.Equal(t, httpx.ValidationError(map[string]string{"document": "CNPJ inválido"}), err)

	after, err := svc.Get(ctx, env.A.Clinic.ID)
	require.NoError(t, err)
	assert.Equal(t, before, after)
}

func TestServiceNotFound(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	svc := clinics.NewService(clinics.NewRepository(db.New(testutil.NewDB(t))))

	_, err := svc.Get(ctx, uuid.New())
	assert.ErrorIs(t, err, clinics.ErrClinicNotFound)
	_, err = svc.Update(ctx, uuid.New(), clinics.Data{
		TradeName: "X", DocumentType: clinics.DocumentCNPJ, Document: "11222333000181", Timezone: "America/Sao_Paulo",
	})
	assert.ErrorIs(t, err, clinics.ErrClinicNotFound)
}
