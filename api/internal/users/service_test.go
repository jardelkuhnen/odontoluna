//go:build integration

package users_test

import (
	"context"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jardelkuhnen/odontoluna/api/internal/db"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/auth"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/testutil"
	"github.com/jardelkuhnen/odontoluna/api/internal/users"
)

func TestService(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	env := testutil.TwoClinics(t)
	svc := users.NewService(users.NewRepository(db.New(env.Pool)))
	dentist := env.A.Dentist

	check := func(t *testing.T, got users.User) {
		t.Helper()
		assert.Equal(t, users.User{
			ID:              dentist.ID,
			ClinicID:        env.A.Clinic.ID,
			Name:            dentist.Name,
			Email:           dentist.Email,
			PasswordHash:    dentist.PasswordHash,
			Role:            auth.Dentist,
			CRO:             dentist.Cro,
			EmailVerifiedAt: dentist.EmailVerifiedAt,
			Active:          true,
		}, got)
	}

	t.Run("ByEmail sem diferenciar maiúsculas", func(t *testing.T) {
		got, err := svc.ByEmail(ctx, strings.ToUpper(dentist.Email))
		require.NoError(t, err)
		check(t, got)
	})

	t.Run("ByID", func(t *testing.T) {
		got, err := svc.ByID(ctx, dentist.ID)
		require.NoError(t, err)
		check(t, got)
	})

	t.Run("Get na própria clínica", func(t *testing.T) {
		got, err := svc.Get(ctx, env.A.Clinic.ID, dentist.ID)
		require.NoError(t, err)
		check(t, got)
	})

	t.Run("Get de outra clínica não encontra", func(t *testing.T) {
		_, err := svc.Get(ctx, env.B.Clinic.ID, dentist.ID)
		assert.ErrorIs(t, err, users.ErrUserNotFound)
	})

	t.Run("inexistentes", func(t *testing.T) {
		_, err := svc.ByEmail(ctx, "ninguem@example.com")
		assert.ErrorIs(t, err, users.ErrUserNotFound)
		_, err = svc.ByID(ctx, uuid.New())
		assert.ErrorIs(t, err, users.ErrUserNotFound)
	})
}
