//go:build integration

package main

import (
	"context"
	"database/sql"
	"testing"
	"testing/fstest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jardelkuhnen/odontoluna/api/internal/platform/testutil"
)

func migration(table string) *fstest.MapFile {
	return &fstest.MapFile{Data: []byte("-- +goose Up\ncreate table " + table + " (id int);\n\n-- +goose Down\ndrop table " + table + ";\n")}
}

// Uma migração de número menor que chega depois de uma maior já aplicada
// (as reservadas 00002–00010 depois da 00011) é aplicada, não recusada.
func TestMigrateUpOutOfOrder(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.NewDB(t)
	// Banco vazio (sem as migrações do projeto) para controlar as versões.
	_, err := pool.Exec(ctx, "drop schema public cascade; create schema public")
	require.NoError(t, err)
	sqlDB, err := sql.Open("pgx", pool.Config().ConnString())
	require.NoError(t, err)
	t.Cleanup(func() { _ = sqlDB.Close() })

	later, err := newProvider(sqlDB, fstest.MapFS{"00011_b.sql": migration("b")})
	require.NoError(t, err)
	_, err = later.Up(ctx)
	require.NoError(t, err)

	both, err := newProvider(sqlDB, fstest.MapFS{"00002_a.sql": migration("a"), "00011_b.sql": migration("b")})
	require.NoError(t, err)
	results, err := both.Up(ctx)

	require.NoError(t, err)
	require.Len(t, results, 1)
	assert.Equal(t, int64(2), results[0].Source.Version)
}
