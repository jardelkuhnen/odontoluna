package signatures

import (
	"bytes"
	"compress/zlib"
	"io"
	"net/netip"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func auditedTerm(t *testing.T) Term {
	x := sampleTerm(t)
	x.Audit = Audit{
		DocumentID:    uuid.MustParse("11111111-1111-1111-1111-111111111111"),
		AppointmentID: uuid.MustParse("22222222-2222-2222-2222-222222222222"),
		UserID:        uuid.MustParse("33333333-3333-3333-3333-333333333333"),
		UserName:      "Rita Souza", UserRole: "reception", SessionID: "jti-abc",
		ClientIP: netip.MustParseAddr("203.0.113.7"), ClientPort: 51234,
		UserAgent: "Mozilla/5.0 (Linux; Android 14) AppleWebKit/537.36 Chrome/130.0.0.0 Mobile Safari/537.36",
		ConsentAt: time.Date(2026, 11, 1, 17, 30, 59, 0, time.UTC),
	}
	return x
}

func TestSummarizeUserAgent(t *testing.T) {
	t.Parallel()
	tests := []struct{ name, ua, want string }{
		{"chrome android", "Mozilla/5.0 (Linux; Android 14; Pixel 8) Chrome/130.0.6723.58 Mobile Safari/537.36", "Chrome 130 · Android"},
		{"safari iphone", "Mozilla/5.0 (iPhone; CPU iPhone OS 17_5 like Mac OS X) AppleWebKit/605.1.15 Version/17.5 Mobile/15E148 Safari/604.1", "Safari 17 · iOS"},
		{"chrome no ios", "Mozilla/5.0 (iPhone; CPU iPhone OS 17_5 like Mac OS X) CriOS/130.0.6723.37 Mobile/15E148", "Chrome 130 · iOS"},
		{"edge windows", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 Chrome/130.0.0.0 Safari/537.36 Edg/130.0.2849.46", "Edge 130 · Windows"},
		{"firefox linux", "Mozilla/5.0 (X11; Linux x86_64; rv:132.0) Gecko/20100101 Firefox/132.0", "Firefox 132 · Linux"},
		{"opera", "Mozilla/5.0 (Windows NT 10.0) Chrome/130.0.0.0 Safari/537.36 OPR/115.0.0.0", "Opera 115 · Windows"},
		{"chrome macos", "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) Chrome/130.0.0.0 Safari/537.36", "Chrome 130 · macOS"},
		{"ipad", "Mozilla/5.0 (iPad; CPU OS 17_5 like Mac OS X) Version/17.5 Safari/604.1", "Safari 17 · iOS"},
		{"chromeos", "Mozilla/5.0 (X11; CrOS x86_64 14541.0.0) Chrome/130.0.0.0 Safari/537.36", "Chrome 130 · ChromeOS"},
		{"navegador sem versão", "Firefox/ (Linux)", "Firefox · Linux"},
		{"desconhecido", "curl/8.0", "Navegador desconhecido"},
		{"vazio", "", "Navegador desconhecido"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.want, SummarizeUserAgent(tt.ua))
		})
	}
}

func TestFormatClient(t *testing.T) {
	t.Parallel()
	tests := []struct {
		ip   string
		port int
		want string
	}{
		{"203.0.113.7", 51234, "203.0.113.7:51234"},
		{"2001:db8::1", 40000, "[2001:db8::1]:40000"},
		{"203.0.113.7", 0, "203.0.113.7 (porta não informada)"},
		{"203.0.113.7", -1, "203.0.113.7 (porta não informada)"},
	}
	for _, tt := range tests {
		assert.Equal(t, tt.want, formatClient(netip.MustParseAddr(tt.ip), tt.port))
	}
}

func TestRoleLabel(t *testing.T) {
	t.Parallel()
	assert.Equal(t, "administrador", roleLabel("admin"))
	assert.Equal(t, "dentista", roleLabel("dentist"))
	assert.Equal(t, "recepção", roleLabel("reception"))
	assert.Equal(t, "outro", roleLabel("outro"))
}

func TestFooterLines(t *testing.T) {
	t.Parallel()
	x := auditedTerm(t)

	got := strings.Join(footerLines(x, "2", "5"), "\n")

	for _, want := range []string{
		"Página 2/5",
		"Documento 11111111-1111-1111-1111-111111111111",
		"Consulta 22222222-2222-2222-2222-222222222222",
		"Assinado em 01/11/2026 14:31:00 (America/Sao_Paulo)",
		"2026-11-01 17:31:00 (UTC)",
		"Rita Souza (recepção)",
		"usuário 33333333-3333-3333-3333-333333333333",
		"sessão jti-abc",
		"Origem 203.0.113.7:51234 · Chrome 130 · Android",
		`Aceite: "Li e concordo com o termo de atendimento." em 01/11/2026 14:30:59`,
		"modelo do termo " + TermVersion,
		"SHA-256 do conteúdo: " + x.Hash(),
		"SHA-256 da assinatura: " + x.ImageSHA256(),
	} {
		assert.Contains(t, got, want)
	}
}

func TestTermHashCoversTermVersionAndImage(t *testing.T) {
	t.Parallel()
	x := sampleTerm(t)
	assert.Equal(t, x.ImageSHA256(), sampleTerm(t).ImageSHA256())
	assert.Regexp(t, `^[0-9a-f]{64}$`, x.ImageSHA256())
	y := sampleTerm(t)
	y.Image = pngOf(t, 41, 20)
	assert.NotEqual(t, x.ImageSHA256(), y.ImageSHA256())
}

var streamRe = regexp.MustCompile(`(?s)stream\r?\n(.*?)\r?\nendstream`)

// pdfText junta o conteúdo descomprimido de todos os streams do PDF.
func pdfText(t *testing.T, pdf []byte) string {
	t.Helper()
	var b strings.Builder
	for _, m := range streamRe.FindAllSubmatch(pdf, -1) {
		r, err := zlib.NewReader(bytes.NewReader(m[1]))
		if err != nil {
			continue
		}
		data, err := io.ReadAll(r)
		require.NoError(t, err)
		b.Write(data)
	}
	return b.String()
}

func TestRenderPDFHasAuditFooterOnEveryPage(t *testing.T) {
	t.Parallel()
	x := auditedTerm(t)
	for i := 0; i < 60; i++ {
		x.Procedures = append(x.Procedures, Procedure{Name: "Procedimento", Quantity: 1})
	}

	pdf, err := RenderPDF(x)
	require.NoError(t, err)

	pages := len(regexp.MustCompile(`/Type /Page\b`).FindAll(pdf, -1))
	require.GreaterOrEqual(t, pages, 2, "o termo precisa ocupar mais de uma página")
	text := pdfText(t, pdf)
	assert.Equal(t, pages, strings.Count(text, "Documento 11111111-1111-1111-1111-111111111111"), "um rodapé por página")
	assert.Equal(t, pages, strings.Count(text, x.Hash()))
	assert.NotContains(t, text, "{nb}", "o total de páginas é resolvido")
	assert.Contains(t, text, "/"+string(rune('0'+pages)))
}
