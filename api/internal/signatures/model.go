// Package signatures é o termo de atendimento que o paciente assina na tela
// ao concluir a consulta: a API monta o PDF (texto, assinatura, data e hora,
// quem coletou e o hash SHA-256 do conteúdo) e o guarda como documento do
// paciente, imutável. Reabrir a consulta marca o termo como de consulta
// reaberta; ele nunca é apagado.
package signatures

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"image/png"
	"net/netip"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/jardelkuhnen/odontoluna/api/internal/platform/httpx"
)

// maxImageSide é o maior lado aceito da imagem da assinatura, em pixels.
const maxImageSide = 4000

// ErrAuditNotFound: o documento não existe na clínica ou não é um termo assinado.
var ErrAuditNotFound = httpx.NotFound("Termo não encontrado")

var errClientUnknown = errors.New("signatures: client ip unavailable")

var errInvalidImage = httpx.ValidationError(map[string]string{"signature.image": "Assinatura inválida"})

// TermVersion identifica o texto do termo apresentado ao paciente (prova de
// qual texto foi assinado). Mudou o texto de declaration ou ConsentText: nova versão.
const TermVersion = "2026-11-02.1"

// ConsentText é o texto exato da caixa "li e concordo" da tela de assinatura
// (web/app/components/signature/SignatureScreen.vue); o aceite é guardado
// junto com ele.
const ConsentText = "Li e concordo com o termo de atendimento."

// Audit é a origem da assinatura: quem a conduziu, de onde e com qual
// aceite. Alimenta o rodapé do PDF e a tabela signature_audits.
type Audit struct {
	DocumentID, AppointmentID uuid.UUID
	UserID                    uuid.UUID
	UserName, UserRole        string
	// SessionID é o jti do access token usado na assinatura.
	SessionID string
	ClientIP  netip.Addr
	// ClientPort é 0 quando o proxy não informou a porta de origem.
	ClientPort int
	UserAgent  string
	ConsentAt  time.Time
}

// Procedure é uma linha de "procedimentos executados".
type Procedure struct {
	Name     string
	Quantity float64
}

// Term é o conteúdo do termo. Os instantes são os do atendimento e o da
// assinatura; a exibição usa o fuso America/Sao_Paulo.
type Term struct {
	Clinic, Patient, Dentist string
	CollectedBy              string
	StartsAt, EndsAt         time.Time
	SignedAt                 time.Time
	Procedures               []Procedure
	// Guidance são as orientações repassadas ao paciente (texto livre).
	Guidance string
	// Image é o PNG da assinatura.
	Image []byte
	Audit Audit
}

// ImageSHA256 é o SHA-256 (hex) da imagem da assinatura.
func (t Term) ImageSHA256() string {
	sum := sha256.Sum256(t.Image)
	return hex.EncodeToString(sum[:])
}

// Hash é o SHA-256 (hex) do conteúdo: todos os campos do termo e a imagem da
// assinatura, em ordem fixa. Mudar qualquer campo muda o hash.
func (t Term) Hash() string {
	var b strings.Builder
	line := func(k, v string) { fmt.Fprintf(&b, "%s=%d:%s\n", k, len(v), v) }
	line("clinic", t.Clinic)
	line("patient", t.Patient)
	line("dentist", t.Dentist)
	line("collected_by", t.CollectedBy)
	line("starts_at", t.StartsAt.UTC().Format(time.RFC3339))
	line("ends_at", t.EndsAt.UTC().Format(time.RFC3339))
	line("signed_at", t.SignedAt.UTC().Format(time.RFC3339))
	for _, p := range t.Procedures {
		line("procedure", p.Name+"|"+formatQuantity(p.Quantity))
	}
	line("guidance", t.Guidance)
	line("term_version", TermVersion)
	line("signature_sha256", t.ImageSHA256())
	sum := sha256.Sum256([]byte(b.String()))
	return hex.EncodeToString(sum[:])
}

// validateImage confere que a assinatura é um PNG legível e de tamanho razoável.
func validateImage(img []byte) error {
	cfg, err := png.DecodeConfig(bytes.NewReader(img))
	if err != nil || !imageSizeOK(cfg.Width, cfg.Height) {
		return errInvalidImage
	}
	return nil
}

// imageSizeOK: os dois lados entre 1 e maxImageSide pixels.
func imageSizeOK(w, h int) bool {
	return w >= 1 && h >= 1 && w <= maxImageSide && h <= maxImageSide
}

// formatQuantity escreve a quantidade em pt-BR: "2", "1,5".
func formatQuantity(q float64) string {
	return strings.Replace(strconv.FormatFloat(q, 'f', -1, 64), ".", ",", 1)
}

var (
	browsers = []struct{ token, name string }{
		{"Edg/", "Edge"}, {"EdgA/", "Edge"}, {"EdgiOS/", "Edge"}, {"OPR/", "Opera"},
		{"Firefox/", "Firefox"}, {"FxiOS/", "Firefox"}, {"CriOS/", "Chrome"},
		{"Chrome/", "Chrome"}, {"Version/", "Safari"},
	}
	systems = []struct{ token, name string }{
		{"Android", "Android"}, {"iPhone", "iOS"}, {"iPad", "iOS"}, {"Windows", "Windows"},
		{"Mac OS X", "macOS"}, {"CrOS", "ChromeOS"}, {"Linux", "Linux"},
	}
)

// SummarizeUserAgent resume o user agent para o PDF: "Chrome 130 · Android".
// O completo fica na tabela de auditoria. Navegador ou sistema não
// reconhecido sai como "Navegador desconhecido" / omitido.
func SummarizeUserAgent(ua string) string {
	browser := "Navegador desconhecido"
	for _, b := range browsers {
		if i := strings.Index(ua, b.token); i >= 0 {
			browser = b.name
			if v := majorVersion(ua[i+len(b.token):]); v != "" {
				browser += " " + v
			}
			break
		}
	}
	for _, o := range systems {
		if strings.Contains(ua, o.token) {
			return browser + " · " + o.name
		}
	}
	return browser
}

var leadingDigits = regexp.MustCompile(`^\d+`)

// majorVersion devolve os dígitos iniciais de "130.0.0.0 Safari/...".
func majorVersion(s string) string { return leadingDigits.FindString(s) }
