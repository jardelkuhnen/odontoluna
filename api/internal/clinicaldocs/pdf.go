package clinicaldocs

import (
	"bytes"
	"fmt"
	"strings"
	"time"

	"github.com/go-pdf/fpdf"
	"github.com/google/uuid"

	"github.com/jardelkuhnen/odontoluna/api/internal/clinics"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/br"
)

// prescriptionDoc é tudo o que o PDF do receituário imprime.
type prescriptionDoc struct {
	DocumentID  uuid.UUID
	Clinic      clinics.Clinic
	Patient     string
	BirthDate   *time.Time
	DentistName string
	DentistCRO  string
	Items       []PrescriptionItem
	Notes       string
	IssuedAt    time.Time
}

var months = [...]string{
	"janeiro", "fevereiro", "março", "abril", "maio", "junho",
	"julho", "agosto", "setembro", "outubro", "novembro", "dezembro",
}

// longDate escreve "29 de novembro de 2026", no fuso da clínica (São Paulo).
func longDate(t time.Time) string {
	t = t.In(br.SaoPaulo)
	return fmt.Sprintf("%d de %s de %d", t.Day(), months[t.Month()-1], t.Year())
}

// formatDocument escreve o CNPJ (00.000.000/0000-00) ou o CPF
// (000.000.000-00); valor fora do tamanho segue como veio.
func formatDocument(typ clinics.DocumentType, d string) string {
	switch {
	case typ == clinics.DocumentCNPJ && len(d) == 14:
		return fmt.Sprintf("CNPJ %s.%s.%s/%s-%s", d[:2], d[2:5], d[5:8], d[8:12], d[12:])
	case typ == clinics.DocumentCPF && len(d) == 11:
		return fmt.Sprintf("CPF %s.%s.%s-%s", d[:3], d[3:6], d[6:9], d[9:])
	}
	return d
}

// formatPhone escreve (11) 98765-4321 ou (11) 3456-7890, sem o código do
// país; valor fora do tamanho segue como veio.
func formatPhone(p string) string {
	if (len(p) == 12 || len(p) == 13) && strings.HasPrefix(p, "55") {
		p = p[2:]
	}
	switch len(p) {
	case 11:
		return fmt.Sprintf("(%s) %s-%s", p[:2], p[2:7], p[7:])
	case 10:
		return fmt.Sprintf("(%s) %s-%s", p[:2], p[2:6], p[6:])
	}
	return p
}

// joinNonEmpty junta só as partes não vazias.
func joinNonEmpty(sep string, parts ...string) string {
	var kept []string
	for _, p := range parts {
		if p != "" {
			kept = append(kept, p)
		}
	}
	return strings.Join(kept, sep)
}

// deref devolve o texto do campo opcional, vazio quando ausente.
func deref(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

// addressLine junta os campos de endereço que existem: "Rua X, 10 · Centro ·
// Cidade/UF · CEP 00000-000".
func addressLine(c clinics.Clinic) string {
	city := deref(c.City)
	if uf := deref(c.State); city != "" && uf != "" {
		city += "/" + uf
	}
	zip := ""
	if z := deref(c.ZipCode); len(z) == 8 {
		zip = "CEP " + z[:5] + "-" + z[5:]
	}
	return joinNonEmpty(" · ",
		joinNonEmpty(", ", deref(c.Street), deref(c.Number)),
		deref(c.Complement), deref(c.District), city, zip)
}

// headerLines são as linhas sob o nome da clínica: documento, endereço,
// telefone e e-mail, as que existirem.
func headerLines(c clinics.Clinic) []string {
	lines := []string{formatDocument(c.DocumentType, c.Document)}
	if a := addressLine(c); a != "" {
		lines = append(lines, a)
	}
	phone := ""
	if p := deref(c.Phone); p != "" {
		phone = formatPhone(p)
	}
	if contact := joinNonEmpty(" · ", phone, deref(c.Email)); contact != "" {
		lines = append(lines, contact)
	}
	return lines
}

// patientLine é a linha do paciente: o nome e, se houver, a data de nascimento.
func patientLine(name string, birth *time.Time) string {
	if birth == nil {
		return name
	}
	return name + " (nascimento " + birth.UTC().Format("02/01/2006") + ")"
}

// croLabel escreve o registro: "CRO-SP 48123" já traz o prefixo; "48123" ganha.
func croLabel(cro string) string {
	if strings.HasPrefix(strings.ToUpper(cro), "CRO") {
		return cro
	}
	return "CRO " + cro
}

// footerLine é o rodapé de cada página; page e pages são "1" e "2" (o total
// vem do alias do fpdf).
func footerLine(id uuid.UUID, issuedAt time.Time, page, pages string) string {
	return fmt.Sprintf("Página %s/%s · Documento %s · Emitido em %s (America/Sao_Paulo)",
		page, pages, id, issuedAt.In(br.SaoPaulo).Format("02/01/2006 15:04"))
}

// renderPrescription monta o PDF A4 do receituário simples: clínica, paciente,
// itens numerados, observações e o espaço de assinatura com nome e CRO.
func renderPrescription(d prescriptionDoc) ([]byte, error) {
	pdf := fpdf.New("P", "mm", "A4", "")
	pdf.SetMargins(20, 20, 20)
	pdf.SetAutoPageBreak(true, 20)
	pdf.AliasNbPages("{nb}")
	pdf.SetCreationDate(d.IssuedAt)
	pdf.SetTitle("Receituário", true)
	tr := pdf.UnicodeTranslatorFromDescriptor("")
	pdf.SetFooterFunc(func() {
		pdf.SetY(-15)
		pdf.SetFont("Helvetica", "", 7)
		pdf.SetTextColor(90, 90, 90)
		pdf.CellFormat(0, 4, tr(footerLine(d.DocumentID, d.IssuedAt, fmt.Sprint(pdf.PageNo()), "{nb}")), "", 0, "C", false, 0, "")
		pdf.SetTextColor(0, 0, 0)
	})
	pdf.AddPage()

	pdf.SetFont("Helvetica", "B", 15)
	pdf.CellFormat(0, 8, tr(d.Clinic.TradeName), "", 1, "C", false, 0, "")
	pdf.SetFont("Helvetica", "", 9)
	for _, l := range headerLines(d.Clinic) {
		pdf.CellFormat(0, 4.5, tr(l), "", 1, "C", false, 0, "")
	}
	pdf.SetDrawColor(180, 180, 180)
	pdf.Ln(2)
	pdf.Line(20, pdf.GetY(), 190, pdf.GetY())
	pdf.Ln(6)

	pdf.SetFont("Helvetica", "B", 16)
	pdf.CellFormat(0, 9, tr("RECEITUÁRIO"), "", 1, "C", false, 0, "")
	pdf.Ln(3)

	pdf.SetFont("Helvetica", "B", 11)
	pdf.CellFormat(24, 6, tr("Paciente:"), "", 0, "L", false, 0, "")
	pdf.SetFont("Helvetica", "", 11)
	pdf.MultiCell(0, 6, tr(patientLine(d.Patient, d.BirthDate)), "", "L", false)
	pdf.Ln(4)

	for i, it := range d.Items {
		pdf.SetFont("Helvetica", "B", 11)
		pdf.MultiCell(0, 6, tr(fmt.Sprintf("%d. %s - %s", i+1, it.Medication, it.Dosage)), "", "L", false)
		pdf.SetFont("Helvetica", "", 10.5)
		pdf.MultiCell(0, 5.5, tr("Quantidade: "+it.Quantity), "", "L", false)
		if it.Instructions != "" {
			pdf.MultiCell(0, 5.5, tr("Uso: "+it.Instructions), "", "L", false)
		}
		pdf.Ln(3)
	}

	if d.Notes != "" {
		pdf.Ln(2)
		pdf.SetFont("Helvetica", "B", 11)
		pdf.CellFormat(0, 6, tr("Observações"), "", 1, "L", false, 0, "")
		pdf.SetFont("Helvetica", "", 10.5)
		pdf.MultiCell(0, 5.5, tr(d.Notes), "", "L", false)
	}

	// A assinatura não pode ficar sozinha no topo de outra página.
	if pdf.GetY() > 230 {
		pdf.AddPage()
	}
	pdf.Ln(8)
	pdf.SetFont("Helvetica", "", 10.5)
	pdf.CellFormat(0, 6, tr(longDate(d.IssuedAt)), "", 1, "R", false, 0, "")
	pdf.Ln(14)
	pdf.SetDrawColor(120, 120, 120)
	x := pdf.GetX() + 95
	pdf.Line(x, pdf.GetY(), 190, pdf.GetY())
	pdf.SetX(x)
	pdf.SetFont("Helvetica", "B", 10.5)
	pdf.CellFormat(0, 6, tr(d.DentistName), "", 1, "C", false, 0, "")
	pdf.SetX(x)
	pdf.SetFont("Helvetica", "", 10)
	pdf.CellFormat(0, 5, tr("Cirurgião-dentista · "+croLabel(d.DentistCRO)), "", 1, "C", false, 0, "")

	var out bytes.Buffer
	if err := pdf.Output(&out); err != nil {
		return nil, fmt.Errorf("clinicaldocs: render prescription: %w", err)
	}
	return out.Bytes(), nil
}
