package appointments

import (
	"errors"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/assert"
)

func TestWriteErr(t *testing.T) {
	t.Parallel()
	other := errors.New("boom")
	tests := []struct {
		name string
		in   error
		want error
	}{
		{"nil", nil, nil},
		{"exclusion violation", &pgconn.PgError{Code: "23P01"}, errOverlap},
		{"deadlock", &pgconn.PgError{Code: "40P01"}, errOverlap},
		{"other pg error", &pgconn.PgError{Code: "23505"}, nil},
		{"non pg error", other, other},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := writeErr(tc.in)
			if tc.name == "other pg error" {
				assert.Equal(t, tc.in, got)
				return
			}
			assert.Equal(t, tc.want, got)
		})
	}
}
