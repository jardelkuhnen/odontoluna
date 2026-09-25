//go:build integration

package database_test

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jardelkuhnen/odontoluna/api/internal/db"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/database"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/testutil"
)

func countClinics(t *testing.T, pool *pgxpool.Pool) int {
	t.Helper()
	var n int
	require.NoError(t, pool.QueryRow(context.Background(), "select count(*) from clinics").Scan(&n))
	return n
}

func createClinic(ctx context.Context, q *db.Queries) error {
	_, err := q.CreateClinic(ctx, db.CreateClinicParams{
		TradeName: "Clínica", DocumentType: "cnpj", Document: "12345678000190",
	})
	return err
}

func TestWithTx(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	t.Run("commit quando fn devolve nil", func(t *testing.T) {
		t.Parallel()
		pool := testutil.NewDB(t)

		err := database.WithTx(ctx, pool, func(q *db.Queries) error { return createClinic(ctx, q) })

		require.NoError(t, err)
		assert.Equal(t, 1, countClinics(t, pool))
	})

	t.Run("rollback e erro devolvido quando fn falha", func(t *testing.T) {
		t.Parallel()
		pool := testutil.NewDB(t)
		boom := errors.New("boom")

		err := database.WithTx(ctx, pool, func(q *db.Queries) error {
			require.NoError(t, createClinic(ctx, q))
			return boom
		})

		assert.ErrorIs(t, err, boom)
		assert.Equal(t, 0, countClinics(t, pool))
	})

	t.Run("rollback quando fn entra em pânico", func(t *testing.T) {
		t.Parallel()
		pool := testutil.NewDB(t)

		assert.Panics(t, func() {
			_ = database.WithTx(ctx, pool, func(q *db.Queries) error {
				require.NoError(t, createClinic(ctx, q))
				panic("boom")
			})
		})
		assert.Equal(t, 0, countClinics(t, pool))
	})
}

func TestNewInvalidURL(t *testing.T) {
	t.Parallel()
	_, err := database.New(context.Background(), "::não é url")
	assert.ErrorContains(t, err, "parse database url")
}
