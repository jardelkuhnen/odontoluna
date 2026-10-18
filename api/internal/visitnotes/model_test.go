package visitnotes

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/jardelkuhnen/odontoluna/api/internal/platform/httpx"
)

func TestNormalizeBody(t *testing.T) {
	t.Parallel()
	invalid := httpx.ValidationError(map[string]string{"body": "Campo obrigatório"})
	tooLong := httpx.ValidationError(map[string]string{"body": "Deve ter no máximo 10000 caracteres"})
	limit := strings.Repeat("a", maxBodyLength)
	accents := strings.Repeat("ç", maxBodyLength)
	tests := []struct {
		name    string
		in      string
		want    string
		wantErr error
	}{
		{"texto", "Restauração no 36.", "Restauração no 36.", nil},
		{"espaços nas pontas", " \n Dor ao frio \t", "Dor ao frio", nil},
		{"mantém quebras internas", "Linha 1\nLinha 2", "Linha 1\nLinha 2", nil},
		{"vazio", "", "", invalid},
		{"só espaços", " \n\t ", "", invalid},
		{"no limite", limit, limit, nil},
		{"no limite com espaços nas pontas", "  " + limit + "\n", limit, nil},
		{"limite em caracteres, não em bytes", accents, accents, nil},
		{"acima do limite", limit + "a", "", tooLong},
		{"acima do limite entre espaços", " " + limit + "a ", "", tooLong},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := normalizeBody(tt.in)
			assert.Equal(t, tt.want, got)
			assert.Equal(t, tt.wantErr, err)
		})
	}
}
