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
	"fmt"
	"image/png"
	"strconv"
	"strings"
	"time"

	"github.com/jardelkuhnen/odontoluna/api/internal/platform/httpx"
)

// maxImageSide é o maior lado aceito da imagem da assinatura, em pixels.
const maxImageSide = 4000

var errInvalidImage = httpx.ValidationError(map[string]string{"signature.image": "Assinatura inválida"})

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
	img := sha256.Sum256(t.Image)
	line("signature_sha256", hex.EncodeToString(img[:]))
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
