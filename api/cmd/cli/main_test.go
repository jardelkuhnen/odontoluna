package main

import (
	"context"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParse(t *testing.T) {
	t.Parallel()
	tests := []struct {
		args []string
		want command
		name string
		err  error
	}{
		{[]string{"migrate", "up"}, migrateUp, "", nil},
		{[]string{"migrate", "down"}, migrateDown, "", nil},
		{[]string{"migrate", "status"}, migrateStatus, "", nil},
		{[]string{"migrate", "create", "add_rooms"}, migrateCreate, "add_rooms", nil},
		{[]string{"seed", "demo"}, seedDemo, "", nil},
		{nil, 0, "", errUsage},
		{[]string{"migrate"}, 0, "", errUsage},
		{[]string{"migrate", "create"}, 0, "", errUsage},
		{[]string{"migrate", "create", ""}, 0, "", errUsage},
		{[]string{"migrate", "create", "a", "b"}, 0, "", errUsage},
		{[]string{"migrate", "up", "extra"}, 0, "", errUsage},
		{[]string{"seed", "demo", "extra"}, 0, "", errUsage},
		{[]string{"migrate", "sideways"}, 0, "", errUsage},
		{[]string{"seed", "prod"}, 0, "", errUsage},
	}
	for _, tt := range tests {
		got, name, err := parse(tt.args)
		assert.ErrorIs(t, err, tt.err, tt.args)
		assert.Equal(t, tt.want, got, tt.args)
		assert.Equal(t, tt.name, name, tt.args)
	}
}

// Sem t.Parallel: t.Setenv altera o ambiente do processo.
func TestRunRequiresDatabaseURL(t *testing.T) {
	t.Setenv("DATABASE_URL", "")
	err := run(context.Background(), []string{"migrate", "status"}, io.Discard, slog.New(slog.DiscardHandler))
	assert.ErrorContains(t, err, "DATABASE_URL")
}

func TestRunUsageBeforeConfig(t *testing.T) {
	t.Setenv("DATABASE_URL", "")
	err := run(context.Background(), []string{"seed"}, io.Discard, slog.New(slog.DiscardHandler))
	assert.ErrorIs(t, err, errUsage)
}

// Sem t.Parallel: t.Chdir e t.Setenv alteram o processo. Criar migração não
// precisa de banco e sai com versão por timestamp (YYYYMMDDHHMMSS).
func TestRunMigrateCreateUsesTimestamp(t *testing.T) {
	t.Setenv("DATABASE_URL", "")
	t.Chdir(t.TempDir())
	require.NoError(t, os.MkdirAll(migrationsDir, 0o755))

	err := run(context.Background(), []string{"migrate", "create", "add_rooms"}, io.Discard, slog.New(slog.DiscardHandler))

	require.NoError(t, err)
	files, err := filepath.Glob(filepath.Join(migrationsDir, "*"))
	require.NoError(t, err)
	require.Len(t, files, 1)
	assert.Regexp(t, regexp.MustCompile(`^\d{14}_add_rooms\.sql$`), filepath.Base(files[0]))
}
