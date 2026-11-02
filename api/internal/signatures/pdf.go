package signatures

import (
	"bytes"
	"fmt"
	"image/png"
	"net/netip"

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

// footerHeight é a altura reservada ao rodapé de auditoria, em mm.
const footerHeight = 46.0

// footerTop é onde o rodapé começa, em mm a partir do fim da página.
const footerTop = -42.0

// formatClient escreve a origem: "203.0.113.7:51234", "[2001:db8::1]:40000"
// ou, sem porta informada pelo proxy, só o IP.
func formatClient(ip netip.Addr, port int) string {
	if port <= 0 {
		return ip.String() + " (porta não informada)"
	}
	return netip.AddrPortFrom(ip, uint16(port)).String()
}

// footerLines são as linhas do rodapé de auditoria, repetido em todas as
// páginas. page e pages são "3" e "5" (o total vem do alias do fpdf).
func footerLines(t Term, page, pages string) []string {
	a := t.Audit
	return []string{
		fmt.Sprintf("Página %s/%s · Documento %s · Consulta %s", page, pages, a.DocumentID, a.AppointmentID),
		fmt.Sprintf("Assinado em %s (America/Sao_Paulo) · %s (UTC) · horário do servidor",
			t.SignedAt.In(br.SaoPaulo).Format("02/01/2006 15:04:05"), t.SignedAt.UTC().Format("2006-01-02 15:04:05")),
		fmt.Sprintf("Conduzido por %s (%s) · usuário %s · sessão %s", a.UserName, roleLabel(a.UserRole), a.UserID, a.SessionID),
		fmt.Sprintf("Origem %s · %s", formatClient(a.ClientIP, a.ClientPort), SummarizeUserAgent(a.UserAgent)),
		fmt.Sprintf("Aceite: \"%s\" em %s (America/Sao_Paulo) · modelo do termo %s",
			ConsentText, a.ConsentAt.In(br.SaoPaulo).Format("02/01/2006 15:04:05"), TermVersion),
		"SHA-256 do conteúdo: " + t.Hash(),
		"SHA-256 da assinatura: " + t.ImageSHA256(),
	}
}

func roleLabel(role string) string {
	switch role {
	case "admin":
		return "administrador"
	case "dentist":
		return "dentista"
	case "reception":
		return "recepção"
	}
	return role
}

// RenderPDF monta o PDF do termo, com o rodapé de auditoria em todas as
// páginas. O hash do PDF final não entra nele (mudaria o arquivo); fica em
// signature_audits.
func RenderPDF(t Term) ([]byte, error) {
	pdf := fpdf.New("P", "mm", "A4", "")
	pdf.SetMargins(20, 20, 20)
	pdf.SetAutoPageBreak(true, footerHeight)
	pdf.AliasNbPages("{nb}")
	pdf.SetCreationDate(t.SignedAt)
	pdf.SetTitle("Termo de atendimento", true)
	tr := pdf.UnicodeTranslatorFromDescriptor("")
	pdf.SetFooterFunc(func() {
		pdf.SetY(footerTop)
		pdf.SetDrawColor(180, 180, 180)
		pdf.Line(20, pdf.GetY(), 190, pdf.GetY())
		pdf.SetFont("Helvetica", "", 7)
		pdf.SetTextColor(90, 90, 90)
		for _, l := range footerLines(t, fmt.Sprint(pdf.PageNo()), "{nb}") {
			pdf.MultiCell(0, 3.4, tr(l), "", "L", false)
		}
		pdf.SetTextColor(0, 0, 0)
	})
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

	var out bytes.Buffer
	if err := pdf.Output(&out); err != nil {
		return nil, fmt.Errorf("signatures: render pdf: %w", err)
	}
	return out.Bytes(), nil
}
