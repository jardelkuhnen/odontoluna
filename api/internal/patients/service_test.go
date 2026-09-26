//go:build integration

package patients_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jardelkuhnen/odontoluna/api/internal/db"
	"github.com/jardelkuhnen/odontoluna/api/internal/patients"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/testutil"
)

// Get e Exists são usados por outros domínios; também respeitam a clínica.
func TestServiceGetAndExists(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	env := testutil.TwoClinics(t)
	svc := patients.NewService(patients.NewRepository(db.New(env.Pool)))
	p, err := svc.Create(ctx, env.A.Clinic.ID, patients.Data{FullName: "Ana"})
	require.NoError(t, err)

	got, err := svc.Get(ctx, env.A.Clinic.ID, p.ID)
	require.NoError(t, err)
	assert.Equal(t, p, got)

	_, err = svc.Get(ctx, env.B.Clinic.ID, p.ID)
	assert.ErrorIs(t, err, patients.ErrPatientNotFound)

	for _, tt := range []struct {
		clinicID, id uuid.UUID
		want         bool
	}{
		{env.A.Clinic.ID, p.ID, true},
		{env.B.Clinic.ID, p.ID, false},
		{env.A.Clinic.ID, uuid.New(), false},
	} {
		ok, err := svc.Exists(ctx, tt.clinicID, tt.id)
		require.NoError(t, err)
		assert.Equal(t, tt.want, ok)
	}
}
