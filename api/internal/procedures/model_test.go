package procedures

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jardelkuhnen/odontoluna/api/internal/platform/httpx"
)

func ptr[T any](v T) *T { return &v }

func fields(t *testing.T, err error) map[string]string {
	t.Helper()
	var e *httpx.Error
	require.ErrorAs(t, err, &e)
	return e.Fields
}

func TestNormalizeCategory(t *testing.T) {
	t.Parallel()
	got, err := normalizeCategory(CategoryData{Name: "  Prótese ", Position: ptr(int32(2))})
	require.NoError(t, err)
	assert.Equal(t, CategoryData{Name: "Prótese", Position: ptr(int32(2))}, got)

	_, err = normalizeCategory(CategoryData{Name: "  "})
	assert.Equal(t, map[string]string{"name": "Campo obrigatório"}, fields(t, err))
}

func TestNormalize(t *testing.T) {
	t.Parallel()
	cat := uuid.New()
	tests := []struct {
		name     string
		in, want Data
	}{
		{
			"limpa e põe código em maiúsculas",
			Data{CategoryID: cat, Code: ptr(" rest-comp "), Name: " Resina ", Description: ptr("  por face "), PriceCents: 20000, DurationMinutes: 45},
			Data{CategoryID: cat, Code: ptr("REST-COMP"), Name: "Resina", Description: ptr("por face"), PriceCents: 20000, DurationMinutes: 45},
		},
		{
			"texto vazio vira nil",
			Data{CategoryID: cat, Code: ptr("  "), Name: "Resina", Description: ptr(""), PriceCents: 0, DurationMinutes: 5},
			Data{CategoryID: cat, Name: "Resina", PriceCents: 0, DurationMinutes: 5},
		},
		{
			"nil continua nil",
			Data{CategoryID: cat, Name: "Resina", DurationMinutes: 30},
			Data{CategoryID: cat, Name: "Resina", DurationMinutes: 30},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := normalize(tt.in)
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestNormalizeBlankName(t *testing.T) {
	t.Parallel()
	_, err := normalize(Data{Name: " \t", Code: ptr("X")})
	assert.Equal(t, map[string]string{"name": "Campo obrigatório"}, fields(t, err))
}

func TestSearchPattern(t *testing.T) {
	t.Parallel()
	tests := []struct{ in, want string }{
		{"", ""},
		{"   ", ""},
		{"coroa", "%coroa%"},
		{"  coroa   zirc ", "%coroa%zirc%"},
		{"100%", `%100\%%`},
		{"a_b", `%a\_b%`},
		{`c:\x`, `%c:\\x%`},
	}
	for _, tt := range tests {
		assert.Equal(t, tt.want, searchPattern(tt.in), tt.in)
	}
}
