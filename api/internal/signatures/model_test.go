package signatures

import (
	"bytes"
	"image"
	"image/png"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func pngOf(t *testing.T, w, h int) []byte {
	t.Helper()
	var buf bytes.Buffer
	require.NoError(t, png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, w, h))))
	return buf.Bytes()
}

func sampleTerm(t *testing.T) Term {
	return Term{
		Clinic: "Clínica Sorriso", Patient: "Maria da Silva", Dentist: "Dra. Ana", CollectedBy: "Rita",
		StartsAt: time.Date(2026, 11, 1, 17, 0, 0, 0, time.UTC), EndsAt: time.Date(2026, 11, 1, 17, 30, 0, 0, time.UTC),
		SignedAt:   time.Date(2026, 11, 1, 17, 31, 0, 0, time.UTC),
		Procedures: []Procedure{{"Limpeza", 1}, {"Resina", 1.5}},
		Guidance:   "Evitar alimentos duros.", Image: pngOf(t, 40, 20),
	}
}

func TestTermHash(t *testing.T) {
	t.Parallel()
	base := sampleTerm(t)
	h := base.Hash()
	assert.Regexp(t, `^[0-9a-f]{64}$`, h)
	assert.Equal(t, h, sampleTerm(t).Hash(), "mesmo conteúdo, mesmo hash")

	changes := map[string]func(*Term){
		"clinic":       func(x *Term) { x.Clinic = "Outra" },
		"patient":      func(x *Term) { x.Patient = "Outra" },
		"dentist":      func(x *Term) { x.Dentist = "Outro" },
		"collected_by": func(x *Term) { x.CollectedBy = "Outro" },
		"starts_at":    func(x *Term) { x.StartsAt = x.StartsAt.Add(time.Minute) },
		"ends_at":      func(x *Term) { x.EndsAt = x.EndsAt.Add(time.Minute) },
		"signed_at":    func(x *Term) { x.SignedAt = x.SignedAt.Add(time.Minute) },
		"procedure":    func(x *Term) { x.Procedures = x.Procedures[:1] },
		"quantity":     func(x *Term) { x.Procedures = []Procedure{{"Limpeza", 2}, {"Resina", 1.5}} },
		"guidance":     func(x *Term) { x.Guidance = "" },
		"image":        func(x *Term) { x.Image = pngOf(t, 41, 20) },
	}
	for name, change := range changes {
		x := sampleTerm(t)
		change(&x)
		assert.NotEqual(t, h, x.Hash(), "mudar %s muda o hash", name)
	}

	// Fronteira entre campos: "ab"+"c" não pode dar o mesmo hash que "a"+"bc".
	x, y := sampleTerm(t), sampleTerm(t)
	x.Clinic, x.Patient = "ab", "c"
	y.Clinic, y.Patient = "a", "bc"
	assert.NotEqual(t, x.Hash(), y.Hash())
}

func TestValidateImage(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		img  []byte
		ok   bool
	}{
		{"png válido", pngOf(t, 40, 20), true},
		{"maior lado no limite", pngOf(t, maxImageSide, 1), true},
		{"passa do limite", pngOf(t, maxImageSide+1, 1), false},
		{"vazio", nil, false},
		{"não é png", []byte("nada"), false},
		{"cabeçalho sem corpo", []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1A, '\n', 1, 2}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			err := validateImage(tt.img)
			if tt.ok {
				assert.NoError(t, err)
			} else {
				assert.ErrorIs(t, err, errInvalidImage)
			}
		})
	}
}

func TestFormatQuantity(t *testing.T) {
	t.Parallel()
	tests := map[float64]string{1: "1", 2: "2", 1.5: "1,5", 0.25: "0,25", 10: "10"}
	for in, want := range tests {
		assert.Equal(t, want, formatQuantity(in))
	}
}

func TestRenderPDF(t *testing.T) {
	t.Parallel()
	out, err := RenderPDF(sampleTerm(t))
	require.NoError(t, err)
	assert.True(t, bytes.HasPrefix(out, []byte("%PDF-")))
	assert.Greater(t, len(out), 1000)

	// Sem procedimentos nem orientações também gera.
	empty := sampleTerm(t)
	empty.Procedures, empty.Guidance = nil, ""
	out, err = RenderPDF(empty)
	require.NoError(t, err)
	assert.True(t, bytes.HasPrefix(out, []byte("%PDF-")))
}
