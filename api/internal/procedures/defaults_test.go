package procedures

import (
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// O catálogo padrão respeita as mesmas regras de um procedimento criado
// pela API (dto.go): senão o admin não conseguiria salvá-lo sem mudanças.
func TestDefaultCatalogIsValid(t *testing.T) {
	t.Parallel()
	require.NotEmpty(t, defaultCatalog)
	categories := map[string]bool{}
	codes := map[string]bool{}
	for _, c := range defaultCatalog {
		n := strings.ToLower(c.name)
		assert.False(t, categories[n], "categoria repetida: %s", c.name)
		categories[n] = true
		assert.NotEmpty(t, c.procedures, c.name)
		assert.LessOrEqual(t, utf8.RuneCountInString(c.name), 60, c.name)

		for _, p := range c.procedures {
			d, err := normalize(p.data(uuid.New()))
			require.NoError(t, err, p.code)
			assert.Equal(t, p.code, *d.Code, "código já normalizado")
			assert.Equal(t, p.name, d.Name, "nome já normalizado")
			assert.False(t, codes[p.code], "código repetido: %s", p.code)
			codes[p.code] = true
			assert.LessOrEqual(t, len(p.code), 20, p.code)
			assert.LessOrEqual(t, utf8.RuneCountInString(p.name), 120, p.code)
			assert.Positive(t, int64(p.price), p.code)
			assert.LessOrEqual(t, int64(p.price), int64(100_000_000), p.code)
			assert.GreaterOrEqual(t, p.minutes, int32(5), p.code)
			assert.LessOrEqual(t, p.minutes, int32(480), p.code)
		}
	}
}

// Cada categoria usa um só prefixo de código (DX-, PREV-, PROT-...), e
// categorias diferentes não dividem prefixo.
func TestDefaultCatalogCodePrefixes(t *testing.T) {
	t.Parallel()
	owner := map[string]string{}
	for _, c := range defaultCatalog {
		prefix, _, _ := strings.Cut(c.procedures[0].code, "-")
		for _, p := range c.procedures {
			assert.True(t, strings.HasPrefix(p.code, prefix+"-"), "%s em %s não usa o prefixo %s-", p.code, c.name, prefix)
		}
		assert.Empty(t, owner[prefix], "prefixo %s em %s e %s", prefix, owner[prefix], c.name)
		owner[prefix] = c.name
	}
}

func TestDefaultProcedureData(t *testing.T) {
	t.Parallel()
	cat := uuid.New()
	p := defaultProcedure{code: "DX-VISIT", name: "Consulta", price: reais(150), minutes: 30}
	d := p.data(cat)
	assert.Equal(t, Data{CategoryID: cat, Code: ptr("DX-VISIT"), Name: "Consulta", PriceCents: 15000, DurationMinutes: 30}, d)

	*d.Code = "OUTRO"
	assert.Equal(t, "DX-VISIT", p.code, "cada Data tem seu próprio código")
}

func TestReais(t *testing.T) {
	t.Parallel()
	assert.EqualValues(t, 0, reais(0))
	assert.EqualValues(t, 15000, reais(150))
}
