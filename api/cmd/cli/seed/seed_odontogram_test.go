package seed

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jardelkuhnen/odontoluna/api/internal/odontogram"
)

// O odontograma demo precisa passar nas regras do domínio, na ordem em que
// é gravado (ex.: dente ausente não recebe face).
func TestDemoOdontogramIsValid(t *testing.T) {
	t.Parallel()
	byTooth := map[int16][]odontogram.Mark{}
	var planned, brackets int
	for _, c := range demoOdontogram() {
		require.NoError(t, c.Validate(), "dente %d %s", c.Tooth, c.Kind)
		_, _, err := c.Resolve(byTooth[c.Tooth])
		require.NoError(t, err, "dente %d %s", c.Tooth, c.Kind)
		byTooth[c.Tooth] = append(byTooth[c.Tooth], odontogram.Mark{Tooth: c.Tooth, Surface: c.Surface, Kind: c.Kind, Status: c.Status})
		if c.Status == odontogram.StatusPlanned && c.Kind == odontogram.KindCavity {
			planned++
		}
		if c.Kind == odontogram.KindBracket {
			brackets++
		}
	}
	assert.Equal(t, 1, planned, "uma cárie planejada")
	assert.Equal(t, 12, brackets, "bráquetes de canino a canino")
}
