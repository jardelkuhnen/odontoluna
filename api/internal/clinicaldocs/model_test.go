package clinicaldocs

import (
	"errors"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jardelkuhnen/odontoluna/api/internal/platform/httpx"
)

func validItem() PrescriptionItem {
	return PrescriptionItem{Medication: "Amoxicilina", Dosage: "500 mg", Quantity: "21 cápsulas", Instructions: "1 cápsula de 8 em 8 horas por 7 dias"}
}

func fieldsOf(t *testing.T, err error) map[string]string {
	t.Helper()
	var e *httpx.Error
	require.True(t, errors.As(err, &e), "esperava httpx.Error, veio %v", err)
	return e.Fields
}

func TestNormalizeAcceptsValidPrescription(t *testing.T) {
	t.Parallel()
	in := PrescriptionInput{Items: []PrescriptionItem{validItem()}, Notes: "  Evitar bebida alcoólica.  "}
	got, err := in.normalize()
	require.NoError(t, err)
	assert.Equal(t, "Evitar bebida alcoólica.", got.Notes)
	assert.Equal(t, validItem(), got.Items[0])
}

func TestNormalizeCleansText(t *testing.T) {
	t.Parallel()
	it := PrescriptionItem{Medication: "  Dipirona \n sódica\t500 mg ", Dosage: "500 mg\x00", Quantity: "1  caixa", Instructions: ""}
	got, err := PrescriptionInput{Items: []PrescriptionItem{it}, Notes: "linha 1\r\nlinha 2\x07"}.normalize()
	require.NoError(t, err)
	assert.Equal(t, "Dipirona sódica 500 mg", got.Items[0].Medication)
	assert.Equal(t, "500 mg", got.Items[0].Dosage)
	assert.Equal(t, "1 caixa", got.Items[0].Quantity)
	assert.Equal(t, "linha 1\nlinha 2", got.Notes)
}

func TestNormalizeRejectsInvalid(t *testing.T) {
	t.Parallel()
	long := func(n int) string { return strings.Repeat("a", n) }
	tests := []struct {
		name  string
		in    PrescriptionInput
		field string
	}{
		{"sem itens", PrescriptionInput{}, "items"},
		{"itens demais", PrescriptionInput{Items: make([]PrescriptionItem, maxItems+1)}, "items"},
		{"medicamento vazio", PrescriptionInput{Items: []PrescriptionItem{{Dosage: "1", Quantity: "1"}}}, "items[0].medication"},
		{"posologia só espaços", PrescriptionInput{Items: []PrescriptionItem{{Medication: "x", Dosage: "  ", Quantity: "1"}}}, "items[0].dosage"},
		{"quantidade vazia", PrescriptionInput{Items: []PrescriptionItem{{Medication: "x", Dosage: "1"}}}, "items[0].quantity"},
		{"medicamento longo", PrescriptionInput{Items: []PrescriptionItem{{Medication: long(maxItemLength + 1), Dosage: "1", Quantity: "1"}}}, "items[0].medication"},
		{"instruções longas", PrescriptionInput{Items: []PrescriptionItem{{Medication: "x", Dosage: "1", Quantity: "1", Instructions: long(maxInstructions + 1)}}}, "items[0].instructions"},
		{"observações longas", PrescriptionInput{Items: []PrescriptionItem{validItem()}, Notes: long(maxNotes + 1)}, "notes"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			_, err := tt.in.normalize()
			assert.Contains(t, fieldsOf(t, err), tt.field)
		})
	}
}

func TestNormalizeLimits(t *testing.T) {
	t.Parallel()
	// exatamente no limite passa; contagem em caracteres, não em bytes.
	it := PrescriptionItem{
		Medication: strings.Repeat("é", maxItemLength), Dosage: "1", Quantity: "1",
		Instructions: strings.Repeat("ç", maxInstructions),
	}
	items := make([]PrescriptionItem, maxItems)
	for i := range items {
		items[i] = it
	}
	_, err := PrescriptionInput{Items: items, Notes: strings.Repeat("ã", maxNotes)}.normalize()
	require.NoError(t, err)
}

func TestNormalizeReportsEveryField(t *testing.T) {
	t.Parallel()
	_, err := PrescriptionInput{Items: []PrescriptionItem{{}, {Medication: "x", Dosage: "1", Quantity: "1"}, {}}}.normalize()
	f := fieldsOf(t, err)
	assert.Contains(t, f, "items[0].medication")
	assert.Contains(t, f, "items[2].quantity")
	assert.NotContains(t, f, "items[1].medication")
}
