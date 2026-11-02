package signatures

import (
	"bytes"
	"fmt"
	"image/png"

	"github.com/go-pdf/fpdf"

	"github.com/jardelkuhnen/odontoluna/api/internal/platform/br"
)

const (
	timeLayout  = "02/01/2006 15:04"
	declaration = "Declaro que recebi o atendimento descrito acima e as orientações registradas neste termo."
)

// signatureWidth é a largura da assinatura no PDF, em mm.
const signatureWidth = 80.0

// signatureHeight é a altura, em mm, da imagem de w×h pixels na largura fixa.
func signatureHeight(w, h int) float64 {
	return signatureWidth * float64(h) / float64(w)
}

// procedureLines são as linhas de "Procedimentos executados".
func procedureLines(ps []Procedure) []string {
	if len(ps) == 0 {
		return []string{"Nenhum procedimento registrado."}
	}
	out := make([]string, len(ps))
	for i, p := range ps {
		out[i] = fmt.Sprintf("- %s (%s)", p.Name, formatQuantity(p.Quantity))
	}
	return out
}

// guidanceText é o texto de "Orientações ao paciente".
func guidanceText(g string) string {
	if g == "" {
		return "Nenhuma orientação registrada."
	}
	return g
}

// RenderPDF monta o PDF do termo, com o hash do conteúdo no rodapé.
func RenderPDF(t Term) ([]byte, error) {
	pdf := fpdf.New("P", "mm", "A4", "")
	pdf.SetMargins(20, 20, 20)
	pdf.SetAutoPageBreak(true, 20)
	pdf.SetCreationDate(t.SignedAt)
	pdf.SetTitle("Termo de atendimento", true)
	tr := pdf.UnicodeTranslatorFromDescriptor("")
	pdf.AddPage()

	heading := func(s string) {
		pdf.Ln(4)
		pdf.SetFont("Helvetica", "B", 11)
		pdf.CellFormat(0, 7, tr(s), "", 1, "L", false, 0, "")
	}
	body := func(s string) {
		pdf.SetFont("Helvetica", "", 11)
		pdf.MultiCell(0, 5.5, tr(s), "", "L", false)
	}
	field := func(label, value string) {
		pdf.SetFont("Helvetica", "B", 11)
		pdf.CellFormat(38, 6, tr(label), "", 0, "L", false, 0, "")
		pdf.SetFont("Helvetica", "", 11)
		pdf.MultiCell(0, 6, tr(value), "", "L", false)
	}

	pdf.SetFont("Helvetica", "B", 16)
	pdf.CellFormat(0, 10, tr("Termo de atendimento"), "", 1, "L", false, 0, "")
	pdf.Ln(2)
	field("Clínica", t.Clinic)
	field("Paciente", t.Patient)
	field("Dentista", t.Dentist)
	field("Data e horário", fmt.Sprintf("%s às %s",
		t.StartsAt.In(br.SaoPaulo).Format(timeLayout), t.EndsAt.In(br.SaoPaulo).Format("15:04")))

	heading("Procedimentos executados")
	for _, line := range procedureLines(t.Procedures) {
		body(line)
	}

	heading("Orientações ao paciente")
	body(guidanceText(t.Guidance))

	pdf.Ln(6)
	body(declaration)

	heading("Assinatura do paciente ou responsável")
	cfg, err := png.DecodeConfig(bytes.NewReader(t.Image))
	if err != nil {
		return nil, fmt.Errorf("signatures: signature image: %w", err)
	}
	opts := fpdf.ImageOptions{ImageType: "PNG"}
	pdf.RegisterImageOptionsReader("signature", opts, bytes.NewReader(t.Image))
	pdf.ImageOptions("signature", pdf.GetX(), pdf.GetY()+1, signatureWidth, 0, false, opts, 0, "")
	pdf.Ln(signatureHeight(cfg.Width, cfg.Height) + 4)
	pdf.SetDrawColor(120, 120, 120)
	pdf.Line(pdf.GetX(), pdf.GetY(), pdf.GetX()+signatureWidth, pdf.GetY())

	pdf.Ln(2)
	pdf.SetFont("Helvetica", "", 9)
	pdf.MultiCell(0, 4.5, tr(fmt.Sprintf(
		"Assinado em %s (America/Sao_Paulo). Coletado por %s.\nHash SHA-256 do conteúdo: %s",
		t.SignedAt.In(br.SaoPaulo).Format("02/01/2006 15:04:05"), t.CollectedBy, t.Hash())), "", "L", false)

	var out bytes.Buffer
	if err := pdf.Output(&out); err != nil {
		return nil, fmt.Errorf("signatures: render pdf: %w", err)
	}
	return out.Bytes(), nil
}
