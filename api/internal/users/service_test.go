//go:build integration

package users_test

import (
	"context"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jardelkuhnen/odontoluna/api/internal/db"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/auth"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/httpx"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/testutil"
	"github.com/jardelkuhnen/odontoluna/api/internal/users"
)

func TestService(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	env := testutil.TwoClinics(t)
	svc := users.NewService(env.Pool, users.NewRepository(db.New(env.Pool)))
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

func newService(env testutil.Clinics) *users.Service {
	return users.NewService(env.Pool, users.NewRepository(db.New(env.Pool)))
}

func cro(s string) *string { return &s }

func TestServiceCreate(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	env := testutil.TwoClinics(t)
	svc := newService(env)

	u, err := svc.Create(ctx, env.A.Clinic.ID, users.UserInput{
		Name: " Dra. Ana ", Email: " Ana@Example.COM ", Role: auth.Dentist, CRO: cro("CRO-SP 1234"),
	}, "senha-forte")
	require.NoError(t, err)
	assert.Equal(t, env.A.Clinic.ID, u.ClinicID)
	assert.Equal(t, "Dra. Ana", u.Name)
	assert.Equal(t, "ana@example.com", u.Email)
	assert.Equal(t, auth.Dentist, u.Role)
	assert.Equal(t, cro("CRO-SP 1234"), u.CRO)
	assert.True(t, u.Active)
	assert.NotNil(t, u.EmailVerifiedAt, "cadastrado pelo admin já pode entrar")
	assert.True(t, auth.CheckPassword(u.PasswordHash, "senha-forte"))

	t.Run("e-mail repetido, mesmo de outra clínica", func(t *testing.T) {
		_, err := svc.Create(ctx, env.B.Clinic.ID, users.UserInput{
			Name: "Outra", Email: "ANA@example.com", Role: auth.Reception,
		}, "senha-forte")
		assert.ErrorIs(t, err, users.ErrEmailTaken)
	})

	t.Run("dentista sem CRO", func(t *testing.T) {
		_, err := svc.Create(ctx, env.A.Clinic.ID, users.UserInput{
			Name: "Sem CRO", Email: "semcro@example.com", Role: auth.Dentist,
		}, "senha-forte")
		var e *httpx.Error
		require.ErrorAs(t, err, &e)
		assert.Contains(t, e.Fields, "cro")
	})

	t.Run("senha acima de 72 bytes", func(t *testing.T) {
		_, err := svc.Create(ctx, env.A.Clinic.ID, users.UserInput{
			Name: "Longa", Email: "longa@example.com", Role: auth.Reception,
		}, strings.Repeat("ç", 40))
		var e *httpx.Error
		require.ErrorAs(t, err, &e)
		assert.Contains(t, e.Fields, "password")
	})
}

func TestServiceList(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	env := testutil.TwoClinics(t)
	svc := newService(env)
	_, err := svc.Deactivate(ctx, env.A.Clinic.ID, env.A.Admin.ID, env.A.Reception.ID)
	require.NoError(t, err)

	all, total, err := svc.List(ctx, env.A.Clinic.ID, "", httpx.Pagination{Page: 1, PageSize: 20})
	require.NoError(t, err)
	assert.Equal(t, int64(3), total)
	require.Len(t, all, 3)
	assert.Equal(t, env.A.Reception.ID, all[2].ID, "inativos por último")
	for _, u := range all {
		assert.Equal(t, env.A.Clinic.ID, u.ClinicID)
	}

	page, total, err := svc.List(ctx, env.A.Clinic.ID, "", httpx.Pagination{Page: 2, PageSize: 2})
	require.NoError(t, err)
	assert.Equal(t, int64(3), total)
	assert.Equal(t, []users.User{all[2]}, page)

	found, total, err := svc.List(ctx, env.A.Clinic.ID, strings.ToUpper(env.A.Dentist.Name[len("dentist "):]), httpx.Pagination{Page: 1, PageSize: 20})
	require.NoError(t, err)
	assert.Equal(t, int64(1), total)
	require.Len(t, found, 1)
	assert.Equal(t, env.A.Dentist.ID, found[0].ID)

	byEmail, _, err := svc.List(ctx, env.A.Clinic.ID, env.A.Admin.Email, httpx.Pagination{Page: 1, PageSize: 20})
	require.NoError(t, err)
	require.Len(t, byEmail, 1)
	assert.Equal(t, env.A.Admin.ID, byEmail[0].ID)

	other, total, err := svc.List(ctx, env.B.Clinic.ID, env.A.Admin.Email, httpx.Pagination{Page: 1, PageSize: 20})
	require.NoError(t, err)
	assert.Empty(t, other)
	assert.Zero(t, total)
}

func TestServiceProfessionals(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	env := testutil.TwoClinics(t)
	svc := newService(env)
	inactive := testutil.NewUser(t, env.Pool, env.A.Clinic.ID, auth.Dentist)
	_, err := svc.Deactivate(ctx, env.A.Clinic.ID, env.A.Admin.ID, inactive.ID)
	require.NoError(t, err)

	got, err := svc.Professionals(ctx, env.A.Clinic.ID)
	require.NoError(t, err)
	require.Len(t, got, 1, "só dentistas ativos da clínica")
	assert.Equal(t, env.A.Dentist.ID, got[0].ID)
}

func TestServiceUpdate(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	env := testutil.TwoClinics(t)
	svc := newService(env)
	a := env.A

	t.Run("altera os dados", func(t *testing.T) {
		u, err := svc.Update(ctx, a.Clinic.ID, a.Admin.ID, a.Reception.ID, users.UserInput{
			Name: "Nova Dentista", Email: "NOVA@example.com", Role: auth.Dentist, CRO: cro("CRO-RS 9"),
		})
		require.NoError(t, err)
		assert.Equal(t, "Nova Dentista", u.Name)
		assert.Equal(t, "nova@example.com", u.Email)
		assert.Equal(t, auth.Dentist, u.Role)
		assert.Equal(t, cro("CRO-RS 9"), u.CRO)
		got, err := svc.Get(ctx, a.Clinic.ID, a.Reception.ID)
		require.NoError(t, err)
		assert.Equal(t, u, got)
	})

	t.Run("e-mail de outro usuário", func(t *testing.T) {
		_, err := svc.Update(ctx, a.Clinic.ID, a.Admin.ID, a.Dentist.ID, users.UserInput{
			Name: "X", Email: env.B.Admin.Email, Role: auth.Dentist, CRO: cro("1"),
		})
		assert.ErrorIs(t, err, users.ErrEmailTaken)
	})

	t.Run("admin não remove o próprio papel", func(t *testing.T) {
		_, err := svc.Update(ctx, a.Clinic.ID, a.Admin.ID, a.Admin.ID, users.UserInput{
			Name: "X", Email: a.Admin.Email, Role: auth.Reception,
		})
		assert.ErrorIs(t, err, users.ErrDemoteSelf)
	})

	t.Run("último admin continua admin", func(t *testing.T) {
		_, err := svc.Update(ctx, a.Clinic.ID, uuid.New(), a.Admin.ID, users.UserInput{
			Name: "X", Email: a.Admin.Email, Role: auth.Reception,
		})
		assert.ErrorIs(t, err, users.ErrLastAdmin)
		got, err := svc.Get(ctx, a.Clinic.ID, a.Admin.ID)
		require.NoError(t, err)
		assert.Equal(t, auth.Admin, got.Role)
	})

	t.Run("de outra clínica não encontra", func(t *testing.T) {
		_, err := svc.Update(ctx, env.B.Clinic.ID, env.B.Admin.ID, a.Dentist.ID, users.UserInput{
			Name: "X", Email: "x@example.com", Role: auth.Dentist, CRO: cro("1"),
		})
		assert.ErrorIs(t, err, users.ErrUserNotFound)
		got, err := svc.Get(ctx, a.Clinic.ID, a.Dentist.ID)
		require.NoError(t, err)
		assert.Equal(t, a.Dentist.Name, got.Name)
	})
}

func TestServiceDeactivateActivate(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	env := testutil.TwoClinics(t)
	svc := newService(env)
	a := env.A

	u, err := svc.Deactivate(ctx, a.Clinic.ID, a.Admin.ID, a.Dentist.ID)
	require.NoError(t, err)
	assert.False(t, u.Active)

	u, err = svc.Activate(ctx, a.Clinic.ID, a.Dentist.ID)
	require.NoError(t, err)
	assert.True(t, u.Active)

	_, err = svc.Deactivate(ctx, a.Clinic.ID, a.Admin.ID, a.Admin.ID)
	assert.ErrorIs(t, err, users.ErrDeactivateSelf)

	_, err = svc.Deactivate(ctx, a.Clinic.ID, uuid.New(), a.Admin.ID)
	assert.ErrorIs(t, err, users.ErrLastAdmin)

	_, err = svc.Deactivate(ctx, env.B.Clinic.ID, env.B.Admin.ID, a.Dentist.ID)
	assert.ErrorIs(t, err, users.ErrUserNotFound)
	_, err = svc.Activate(ctx, env.B.Clinic.ID, a.Dentist.ID)
	assert.ErrorIs(t, err, users.ErrUserNotFound)
}

// Dois admins desativando um ao outro ao mesmo tempo: só um consegue e a
// clínica fica com um admin ativo.
func TestServiceDeactivateConcurrentAdmins(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	env := testutil.TwoClinics(t)
	svc := newService(env)
	a := env.A
	other := testutil.NewUser(t, env.Pool, a.Clinic.ID, auth.Admin)

	errs := make([]error, 2)
	var wg sync.WaitGroup
	for i, pair := range [][2]uuid.UUID{{a.Admin.ID, other.ID}, {other.ID, a.Admin.ID}} {
		wg.Go(func() {
			_, errs[i] = svc.Deactivate(ctx, a.Clinic.ID, pair[0], pair[1])
		})
	}
	wg.Wait()

	failed := 0
	for _, err := range errs {
		if err != nil {
			assert.ErrorIs(t, err, users.ErrLastAdmin)
			failed++
		}
	}
	assert.Equal(t, 1, failed)
}
