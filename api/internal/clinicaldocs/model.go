// Package clinicaldocs emite os documentos clínicos da clínica (receituário,
// atestado, termo de consentimento; ADR 0015): registro estruturado em
// clinical_documents mais o PDF, guardado no histórico de documentos do
// paciente. Hoje só o receituário simples.
package clinicaldocs

import (
	"fmt"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/jardelkuhnen/odontoluna/api/internal/platform/httpx"
)

// Tipos de documento clínico (espelham o check de clinical_documents.kind).
// Atestado e termo de consentimento entram nas próximas fatias.
const KindPrescription = "prescription"

// SubtypeSimple é o receituário simples; o de controle especial vem depois.
const SubtypeSimple = "simple"

// prescriptionLabel é o rótulo do PDF no histórico do paciente.
const prescriptionLabel = "Receituário simples"

// Limites do receituário.
const (
	maxItems        = 20
	maxItemLength   = 200
	maxInstructions = 500
	maxNotes        = 1000
)

var (
	// ErrDentistWithoutCRO: o receituário só sai com nome e CRO do dentista;
	// sem CRO nenhum PDF é gerado.
	ErrDentistWithoutCRO = httpx.Unprocessable("dentist_without_cro",
		"O dentista não tem CRO cadastrado. Cadastre o CRO em Equipe antes de emitir.")
	errNotDentist = httpx.ValidationError(map[string]string{"dentist_id": "O emissor deve ser um dentista ativo da clínica"})
	errNoDentist  = httpx.ValidationError(map[string]string{"dentist_id": "Informe o dentista emissor"})
)

// PrescriptionItem é um medicamento prescrito.
type PrescriptionItem struct {
	Medication   string `json:"medication"`
	Dosage       string `json:"dosage"`
	Quantity     string `json:"quantity"`
	Instructions string `json:"instructions"`
}

// PrescriptionInput é o que o cliente informa. DentistID nil é o próprio
// dentista que emite.
type PrescriptionInput struct {
	PatientID     uuid.UUID
	AppointmentID *uuid.UUID
	DentistID     *uuid.UUID
	Items         []PrescriptionItem
	Notes         string
}

// Prescription é o receituário emitido. DocumentID é o PDF no histórico de
// documentos do paciente.
type Prescription struct {
	ID            uuid.UUID
	ClinicID      uuid.UUID
	PatientID     uuid.UUID
	DocumentID    uuid.UUID
	AppointmentID *uuid.UUID
	DentistID     uuid.UUID
	DentistName   string
	DentistCRO    string
	Items         []PrescriptionItem
	Notes         string
	IssuedAt      time.Time
}

// prescriptionContent é o content (jsonb) do receituário.
type prescriptionContent struct {
	Items []PrescriptionItem `json:"items"`
	Notes string             `json:"notes"`
}

// normalize limpa e valida os itens e as observações. Cada campo vazio ou
// longo demais vira um erro por campo ("items[0].medication").
func (in PrescriptionInput) normalize() (PrescriptionInput, error) {
	fields := map[string]string{}
	if len(in.Items) == 0 {
		fields["items"] = "Informe ao menos um medicamento"
	}
	if len(in.Items) > maxItems {
		fields["items"] = fmt.Sprintf("No máximo %d medicamentos", maxItems)
	}
	items := make([]PrescriptionItem, 0, len(in.Items))
	for i, it := range in.Items {
		it = PrescriptionItem{
			Medication: oneLine(it.Medication), Dosage: oneLine(it.Dosage),
			Quantity: oneLine(it.Quantity), Instructions: oneLine(it.Instructions),
		}
		key := fmt.Sprintf("items[%d].", i)
		for _, f := range []struct {
			name, value string
			required    bool
			max         int
		}{
			{"medication", it.Medication, true, maxItemLength},
			{"dosage", it.Dosage, true, maxItemLength},
			{"quantity", it.Quantity, true, maxItemLength},
			{"instructions", it.Instructions, false, maxInstructions},
		} {
			switch n := utf8.RuneCountInString(f.value); {
			case n == 0 && f.required:
				fields[key+f.name] = "Campo obrigatório"
			case n > f.max:
				fields[key+f.name] = fmt.Sprintf("Deve ter no máximo %d caracteres", f.max)
			}
		}
		items = append(items, it)
	}
	in.Items = items
	in.Notes = cleanText(in.Notes)
	if utf8.RuneCountInString(in.Notes) > maxNotes {
		fields["notes"] = fmt.Sprintf("Deve ter no máximo %d caracteres", maxNotes)
	}
	if len(fields) > 0 {
		return in, httpx.ValidationError(fields)
	}
	return in, nil
}

// oneLine junta o texto numa linha só: espaços e quebras repetidos viram um
// espaço, e caracteres de controle somem.
func oneLine(s string) string {
	return strings.Join(strings.Fields(strings.Map(dropControl, s)), " ")
}

// cleanText tira os caracteres de controle e os espaços das pontas, mantendo
// as quebras de linha.
func cleanText(s string) string {
	return strings.TrimSpace(strings.Map(func(r rune) rune {
		if r == '\n' {
			return r
		}
		return dropControl(r)
	}, strings.ReplaceAll(s, "\r\n", "\n")))
}

func dropControl(r rune) rune {
	if unicode.IsControl(r) && !unicode.IsSpace(r) {
		return -1
	}
	return r
}
