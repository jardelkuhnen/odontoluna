package clinicaldocs

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jardelkuhnen/odontoluna/api/internal/platform/auth"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/httpx"
)

func TestIssuerFor(t *testing.T) {
	t.Parallel()
	me, other := uuid.New(), uuid.New()

	t.Run("dentista emite em seu nome", func(t *testing.T) {
		t.Parallel()
		got, err := issuerFor(auth.Dentist, me, nil)
		require.NoError(t, err)
		assert.Equal(t, me, got)
		got, err = issuerFor(auth.Dentist, me, &me)
		require.NoError(t, err)
		assert.Equal(t, me, got)
	})
	t.Run("dentista não emite em nome de outro", func(t *testing.T) {
		t.Parallel()
		_, err := issuerFor(auth.Dentist, me, &other)
		assert.ErrorIs(t, err, httpx.ErrForbidden)
	})
	t.Run("admin escolhe o dentista", func(t *testing.T) {
		t.Parallel()
		got, err := issuerFor(auth.Admin, me, &other)
		require.NoError(t, err)
		assert.Equal(t, other, got)
	})
	t.Run("admin precisa informar o dentista", func(t *testing.T) {
		t.Parallel()
		_, err := issuerFor(auth.Admin, me, nil)
		assert.ErrorIs(t, err, errNoDentist)
	})
	t.Run("recepção não emite", func(t *testing.T) {
		t.Parallel()
		_, err := issuerFor(auth.Reception, me, &me)
		assert.ErrorIs(t, err, httpx.ErrForbidden)
	})
}
