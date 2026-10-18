package procedures

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParseCategoryID(t *testing.T) {
	t.Parallel()
	got, err := parseCategoryID("")
	require.NoError(t, err)
	assert.Nil(t, got)

	id := uuid.New()
	got, err = parseCategoryID(id.String())
	require.NoError(t, err)
	assert.Equal(t, &id, got)

	_, err = parseCategoryID("nao-e-uuid")
	assert.Equal(t, map[string]string{"category_id": "Identificador inválido"}, fields(t, err))
}

func TestProcedureRequestToData(t *testing.T) {
	t.Parallel()
	id := uuid.New()
	req := procedureRequest{
		CategoryID: id.String(), Code: ptr("x"), Name: "Resina", Description: ptr("d"),
		PriceCents: ptr(int64(15050)), DurationMinutes: ptr(int32(40)),
	}
	assert.Equal(t, Data{
		CategoryID: id, Code: ptr("x"), Name: "Resina", Description: ptr("d"),
		PriceCents: 15050, DurationMinutes: 40,
	}, req.toData())
}
