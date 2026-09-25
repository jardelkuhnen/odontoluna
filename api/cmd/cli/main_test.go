package main

import (
	"context"
	"io"
	"log/slog"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestParse(t *testing.T) {
	t.Parallel()
	tests := []struct {
		args []string
		want command
		err  error
	}{
		{[]string{"migrate", "up"}, migrateUp, nil},
		{[]string{"migrate", "down"}, migrateDown, nil},
		{[]string{"migrate", "status"}, migrateStatus, nil},
		{[]string{"seed", "demo"}, seedDemo, nil},
		{nil, 0, errUsage},
		{[]string{"migrate"}, 0, errUsage},
		{[]string{"migrate", "up", "extra"}, 0, errUsage},
		{[]string{"migrate", "sideways"}, 0, errUsage},
		{[]string{"seed", "prod"}, 0, errUsage},
	}
	for _, tt := range tests {
		got, err := parse(tt.args)
		assert.ErrorIs(t, err, tt.err, tt.args)
		assert.Equal(t, tt.want, got, tt.args)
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
