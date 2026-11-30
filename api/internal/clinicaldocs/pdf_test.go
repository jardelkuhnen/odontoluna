package clinicaldocs

import (
	"bytes"
	"compress/zlib"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jardelkuhnen/odontoluna/api/internal/clinics"
)

func ptr(s string) *string { return &s }

func sampleClinic() clinics.Clinic {
	return clinics.Clinic{Data: clinics.Data{
		TradeName: "Clínica Sorriso", DocumentType: clinics.DocumentCNPJ, Document: "12345678000190",
		Phone: ptr("5511987654321"), Email: ptr("contato@sorriso.test"),
		ZipCode: ptr("01310100"), Street: ptr("Av. Paulista"), Number: ptr("1000"),
		Complement: ptr("Sala 5"), District: ptr("Bela Vista"), City: ptr("São Paulo"), State: ptr("SP"),
	}}
}

func TestFormatDocument(t *testing.T) {
	t.Parallel()
	assert.Equal(t, "CNPJ 12.345.678/0001-90", formatDocument(clinics.DocumentCNPJ, "12345678000190"))
	assert.Equal(t, "CPF 123.456.789-09", formatDocument(clinics.DocumentCPF, "12345678909"))
	assert.Equal(t, "123", formatDocument(clinics.DocumentCNPJ, "123"))
	assert.Equal(t, "123", formatDocument(clinics.DocumentCPF, "123"))
}

func TestFormatPhone(t *testing.T) {
	t.Parallel()
	assert.Equal(t, "(11) 98765-4321", formatPhone("5511987654321"))
	assert.Equal(t, "(11) 98765-4321", formatPhone("11987654321"))
	assert.Equal(t, "(11) 3456-7890", formatPhone("551134567890"))
	assert.Equal(t, "(11) 3456-7890", formatPhone("1134567890"))
	assert.Equal(t, "12345", formatPhone("12345"))
}

func TestAddressLine(t *testing.T) {
	t.Parallel()
	assert.Equal(t, "Av. Paulista, 1000 · Sala 5 · Bela Vista · São Paulo/SP · CEP 01310-100", addressLine(sampleClinic()))

	c := clinics.Clinic{Data: clinics.Data{Street: ptr("Rua A"), City: ptr("Recife")}}
	assert.Equal(t, "Rua A · Recife", addressLine(c))
	assert.Empty(t, addressLine(clinics.Clinic{}))
	assert.Equal(t, "CEP 01310-100", addressLine(clinics.Clinic{Data: clinics.Data{ZipCode: ptr("01310100")}}))
	assert.Empty(t, addressLine(clinics.Clinic{Data: clinics.Data{ZipCode: ptr("123")}}))
}

func TestHeaderLines(t *testing.T) {
	t.Parallel()
	assert.Equal(t, []string{
		"CNPJ 12.345.678/0001-90",
		"Av. Paulista, 1000 · Sala 5 · Bela Vista · São Paulo/SP · CEP 01310-100",
		"(11) 98765-4321 · contato@sorriso.test",
	}, headerLines(sampleClinic()))

	min := clinics.Clinic{Data: clinics.Data{DocumentType: clinics.DocumentCPF, Document: "12345678909"}}
	assert.Equal(t, []string{"CPF 123.456.789-09"}, headerLines(min))
	emailOnly := clinics.Clinic{Data: clinics.Data{Email: ptr("a@b.test"), Phone: ptr("")}}
	assert.Equal(t, "a@b.test", headerLines(emailOnly)[1])
}

func TestCroLabel(t *testing.T) {
	t.Parallel()
	assert.Equal(t, "CRO-SP 48123", croLabel("CRO-SP 48123"))
	assert.Equal(t, "cro-sp 1", croLabel("cro-sp 1"))
	assert.Equal(t, "CRO 48123", croLabel("48123"))
	assert.Equal(t, "CRO SP-48123", croLabel("SP-48123"))
}

func TestLongDate(t *testing.T) {
	t.Parallel()
	// 02:30 UTC de 30/11 ainda é 29/11 em São Paulo.
	assert.Equal(t, "29 de novembro de 2026", longDate(time.Date(2026, 11, 30, 2, 30, 0, 0, time.UTC)))
	assert.Equal(t, "1 de janeiro de 2027", longDate(time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC)))
}

func TestPatientLine(t *testing.T) {
	t.Parallel()
	b := time.Date(1990, 3, 7, 0, 0, 0, 0, time.UTC)
	assert.Equal(t, "Maria Silva (nascimento 07/03/1990)", patientLine("Maria Silva", &b))
	assert.Equal(t, "Maria Silva", patientLine("Maria Silva", nil))
}

func TestFooterLine(t *testing.T) {
	t.Parallel()
	id := uuid.MustParse("11111111-1111-1111-1111-111111111111")
	at := time.Date(2026, 11, 29, 17, 5, 0, 0, time.UTC)
	assert.Equal(t,
		"Página 1/{nb} · Documento 11111111-1111-1111-1111-111111111111 · Emitido em 29/11/2026 14:05 (America/Sao_Paulo)",
		footerLine(id, at, "1", "{nb}"))
}

// pdfText devolve o texto das páginas do PDF: as streams vêm compactadas
// (flate) e o texto em cp1252 (á é \xe1, Ç é \xc7).
func pdfText(t *testing.T, pdf []byte) string {
	t.Helper()
	var all strings.Builder
	rest := pdf
	for {
		i := bytes.Index(rest, []byte("stream\n"))
		if i < 0 {
			return all.String()
		}
		rest = rest[i+len("stream\n"):]
		r, err := zlib.NewReader(bytes.NewReader(rest))
		if err != nil {
			continue
		}
		b, err := io.ReadAll(r)
		require.NoError(t, err)
		all.Write(b)
	}
}

func TestRenderPrescription(t *testing.T) {
	t.Parallel()
	birth := time.Date(1990, 3, 7, 0, 0, 0, 0, time.UTC)
	out, err := renderPrescription(prescriptionDoc{
		DocumentID: uuid.New(), Clinic: sampleClinic(), Patient: "Maria Silva", BirthDate: &birth,
		DentistName: "Dra. Ana Lima", DentistCRO: "CRO-SP 12345",
		Items: []PrescriptionItem{
			validItem(),
			{Medication: "Ibuprofeno", Dosage: "600 mg", Quantity: "10 comprimidos"},
		},
		Notes:    "Evitar bebida alcoólica.",
		IssuedAt: time.Date(2026, 11, 29, 17, 5, 0, 0, time.UTC),
	})
	require.NoError(t, err)
	require.True(t, bytes.HasPrefix(out, []byte("%PDF-")))
	text := pdfText(t, out)
	for _, want := range []string{
		"Cl\xednica Sorriso", "RECEITU\xc1RIO", "Maria Silva", "1. Amoxicilina - 500 mg",
		"Quantidade: 21 c\xe1psulas", "Uso: 1 c\xe1psula de 8 em 8 horas por 7 dias",
		"2. Ibuprofeno - 600 mg", "Observa\xe7\xf5es", "Evitar bebida",
		"Dra. Ana Lima", "Cirurgi\xe3o-dentista \xb7 CRO-SP 12345", "29 de novembro de 2026",
	} {
		assert.Contains(t, text, want)
	}
	// Item sem instruções não imprime "Uso:" vazio.
	assert.Equal(t, 1, strings.Count(text, "Uso:"))
}

func TestRenderPrescriptionWithoutNotesAndManyItems(t *testing.T) {
	t.Parallel()
	items := make([]PrescriptionItem, maxItems)
	for i := range items {
		items[i] = validItem()
	}
	out, err := renderPrescription(prescriptionDoc{
		DocumentID: uuid.New(), Clinic: sampleClinic(), Patient: "Maria Silva",
		DentistName: "Dra. Ana Lima", DentistCRO: "CRO-SP 12345", Items: items,
		IssuedAt: time.Date(2026, 11, 29, 17, 5, 0, 0, time.UTC),
	})
	require.NoError(t, err)
	text := pdfText(t, out)
	assert.NotContains(t, text, "Observa\xe7\xf5es")
	// 20 itens passam de uma página: o rodapé informa o total.
	assert.Contains(t, text, "Dra. Ana Lima")
}
