//go:build integration

package database

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/modules/postgres"
)

// newPool sobe um Postgres descartável. A T-03 substitui por testutil.NewDB.
func newPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	ctx := context.Background()
	ctr, err := postgres.Run(ctx, "postgres:16", postgres.BasicWaitStrategies())
	testcontainers.CleanupContainer(t, ctr)
	require.NoError(t, err)
	url, err := ctr.ConnectionString(ctx, "sslmode=disable")
	require.NoError(t, err)

	pool, err := New(ctx, url)
	require.NoError(t, err)
	t.Cleanup(pool.Close)
	_, err = pool.Exec(ctx, "create table items (name text not null)")
	require.NoError(t, err)
	return pool
}

func count(t *testing.T, pool *pgxpool.Pool) int {
	t.Helper()
	var n int
	require.NoError(t, pool.QueryRow(context.Background(), "select count(*) from items").Scan(&n))
	return n
}

func insert(ctx context.Context, tx pgx.Tx) error {
	_, err := tx.Exec(ctx, "insert into items (name) values ('a')")
	return err
}

func TestWithTx(t *testing.T) {
	pool := newPool(t)
	ctx := context.Background()

	t.Run("commit quando fn devolve nil", func(t *testing.T) {
		before := count(t, pool)
		err := WithTx(ctx, pool, func(tx pgx.Tx) error { return insert(ctx, tx) })

		require.NoError(t, err)
		assert.Equal(t, before+1, count(t, pool))
	})

	t.Run("rollback e erro devolvido quando fn falha", func(t *testing.T) {
		before := count(t, pool)
		boom := errors.New("boom")
		err := WithTx(ctx, pool, func(tx pgx.Tx) error {
			require.NoError(t, insert(ctx, tx))
			return boom
		})

		assert.ErrorIs(t, err, boom)
		assert.Equal(t, before, count(t, pool))
	})

	t.Run("rollback quando fn entra em pânico", func(t *testing.T) {
		before := count(t, pool)
		assert.Panics(t, func() {
			_ = WithTx(ctx, pool, func(tx pgx.Tx) error {
				require.NoError(t, insert(ctx, tx))
				panic("boom")
			})
		})
		assert.Equal(t, before, count(t, pool))
	})
}

func TestNewInvalidURL(t *testing.T) {
	_, err := New(context.Background(), "::não é url")
	assert.ErrorContains(t, err, "parse database url")
}
