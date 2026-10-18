package seed

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jardelkuhnen/odontoluna/api/internal/platform/br"
)

func TestCPFFromBase(t *testing.T) {
	t.Parallel()
	tests := []struct{ base, want string }{
		{"529982247", "52998224725"},
		{"123456789", "12345678909"},
		{"000000001", "00000000191"},
	}
	for _, tt := range tests {
		got := cpfFromBase(tt.base)
		assert.Equal(t, tt.want, got, tt.base)
		_, ok := br.NormalizeCPF(got)
		assert.True(t, ok, got)
	}
}

func TestDemoPatientsAreValid(t *testing.T) {
	t.Parallel()
	assert.Len(t, demoPatients, 15)
	cpfs := map[string]bool{}
	for _, p := range demoPatients {
		d, err := p.data()
		require.NoError(t, err, p.name)
		assert.False(t, cpfs[*d.CPF], "duplicate cpf %s", *d.CPF)
		cpfs[*d.CPF] = true
		_, ok := br.NormalizeCPF(*d.CPF)
		assert.True(t, ok, p.name)
		_, ok = br.NormalizePhone(*d.Phone)
		assert.True(t, ok, p.name)
		_, ok = br.NormalizeCEP(*d.ZipCode)
		assert.True(t, ok, p.name)
		_, ok = br.NormalizeUF(*d.State)
		assert.True(t, ok, p.name)
	}
}

func TestDemoPatientBadBirthDate(t *testing.T) {
	t.Parallel()
	_, err := demoPatient{name: "X", birth: "31/12/2000"}.data()
	assert.Error(t, err)
}
