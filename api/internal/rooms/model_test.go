package rooms

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jardelkuhnen/odontoluna/api/internal/platform/httpx"
)

func TestNormalize(t *testing.T) {
	t.Parallel()
	pos := int32(3)
	tests := []struct {
		in, want Data
	}{
		{Data{Name: "  Sala 1 ", Color: "#1A2B3C", Position: &pos}, Data{Name: "Sala 1", Color: "#1a2b3c", Position: &pos}},
		{Data{Name: "Cadeira", Color: "#ABC"}, Data{Name: "Cadeira", Color: "#aabbcc"}},
		{Data{Name: "Raio-X", Color: "#abcdef"}, Data{Name: "Raio-X", Color: "#abcdef"}},
	}
	for _, tt := range tests {
		got, err := normalize(tt.in)
		require.NoError(t, err)
		assert.Equal(t, tt.want, got)
	}
}

func TestNormalizeBlankName(t *testing.T) {
	t.Parallel()
	_, err := normalize(Data{Name: "   ", Color: "#abcdef"})

	var e *httpx.Error
	require.ErrorAs(t, err, &e)
	assert.Equal(t, map[string]string{"name": "Campo obrigatório"}, e.Fields)
}
