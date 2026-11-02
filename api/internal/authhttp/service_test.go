//go:build integration

package authhttp

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jardelkuhnen/odontoluna/api/internal/db"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/auth"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/testutil"
	"github.com/jardelkuhnen/odontoluna/api/internal/users"
)

func newService(pool *pgxpool.Pool) *Service {
	q := db.New(pool)
	return NewService(pool, NewRepository(q), users.NewService(pool, users.NewRepository(q)), auth.NewJWT([]byte(testutil.JWTSecret)))
}

func activeTokens(t *testing.T, pool *pgxpool.Pool, userID uuid.UUID) int {
	t.Helper()
	var n int
	require.NoError(t, pool.QueryRow(context.Background(),
		"select count(*) from refresh_tokens where user_id = $1 and revoked_at is null", userID).Scan(&n))
	return n
}

func TestLoginSession(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	env := testutil.TwoClinics(t)
	svc := newService(env.Pool)
	now := time.Date(2026, 9, 25, 12, 0, 0, 0, time.UTC)
	svc.now = func() time.Time { return now }

	s, err := svc.Login(ctx, env.A.Admin.Email, testutil.Password)
	require.NoError(t, err)

	assert.Equal(t, auth.AccessTTL, s.ExpiresIn)
	assert.Equal(t, env.A.Admin.ID, s.User.ID)
	claims, err := auth.NewJWT([]byte(testutil.JWTSecret)).Parse(s.AccessToken, now)
	require.NoError(t, err)
	assert.NotEmpty(t, claims.SessionID)
	claims.SessionID = ""
	assert.Equal(t, auth.Claims{UserID: env.A.Admin.ID, ClinicID: env.A.Clinic.ID, Role: auth.Admin}, claims)

	rt, err := db.New(env.Pool).GetRefreshTokenForUpdate(ctx, auth.HashRefreshToken(s.RefreshToken))
	require.NoError(t, err)
	assert.Equal(t, env.A.Admin.ID, rt.UserID)
	assert.True(t, rt.ExpiresAt.Equal(now.Add(7*24*time.Hour)), "refresh vale 7 dias: %v", rt.ExpiresAt)
	assert.Nil(t, rt.RevokedAt)
}

func TestRefreshExpired(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	env := testutil.TwoClinics(t)
	svc := newService(env.Pool)
	s, err := svc.Login(ctx, env.A.Admin.Email, testutil.Password)
	require.NoError(t, err)

	svc.now = func() time.Time { return time.Now().Add(auth.RefreshTTL + time.Minute) }
	_, err = svc.Refresh(ctx, s.RefreshToken)

	assert.ErrorIs(t, err, ErrInvalidRefreshToken)
	assert.Equal(t, 1, activeTokens(t, env.Pool, env.A.Admin.ID), "expirado não revoga nada")
}

// Reusar um refresh token já trocado revoga todas as sessões do usuário;
// as sessões de outros usuários continuam.
func TestRefreshReuseRevokesAllSessions(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	env := testutil.TwoClinics(t)
	svc := newService(env.Pool)
	first, err := svc.Login(ctx, env.A.Admin.Email, testutil.Password)
	require.NoError(t, err)
	_, err = svc.Login(ctx, env.A.Admin.Email, testutil.Password) // outra sessão (outro aparelho)
	require.NoError(t, err)
	_, err = svc.Login(ctx, env.A.Dentist.Email, testutil.Password)
	require.NoError(t, err)

	rotated, err := svc.Refresh(ctx, first.RefreshToken)
	require.NoError(t, err)
	assert.Equal(t, 2, activeTokens(t, env.Pool, env.A.Admin.ID))

	_, err = svc.Refresh(ctx, first.RefreshToken)
	assert.ErrorIs(t, err, ErrInvalidRefreshToken)
	assert.Zero(t, activeTokens(t, env.Pool, env.A.Admin.ID))
	assert.Equal(t, 1, activeTokens(t, env.Pool, env.A.Dentist.ID))

	_, err = svc.Refresh(ctx, rotated.RefreshToken)
	assert.ErrorIs(t, err, ErrInvalidRefreshToken, "o token da rotação também caiu")
}

func TestRefreshInactiveUser(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	env := testutil.TwoClinics(t)
	svc := newService(env.Pool)
	s, err := svc.Login(ctx, env.A.Reception.Email, testutil.Password)
	require.NoError(t, err)
	_, err = env.Pool.Exec(ctx, "update users set active = false where id = $1", env.A.Reception.ID)
	require.NoError(t, err)

	_, err = svc.Refresh(ctx, s.RefreshToken)

	assert.ErrorIs(t, err, ErrUserInactive)
}
