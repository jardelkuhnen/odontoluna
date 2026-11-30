// Package documents são os documentos do paciente (exames, raio-X, RG,
// termos): metadados no Postgres, arquivo em object storage privado, acesso
// por URL pré-assinada de curta duração.
package documents

import (
	"bytes"
	"path"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/jardelkuhnen/odontoluna/api/internal/platform/auth"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/br"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/httpx"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/storage"
)

// Categorias: definem quem enxerga o documento.
const (
	CategoryClinical       = "clinical"       // exames, raio-X, fotos
	CategoryAdministrative = "administrative" // RG, carteirinha, termos
	// CategoryVisitTerm é o termo de atendimento assinado ao concluir a
	// consulta: gerado pela API, nunca enviado nem excluído pelo cliente.
	CategoryVisitTerm = "visit_term"
	// CategoryIssued é o PDF de um documento clínico emitido (receita,
	// atestado, termo; ADR 0015): gerado pela API, visível a admin e dentista,
	// nunca enviado nem excluído pelo cliente.
	CategoryIssued = "issued"
)

// Estados do documento.
const (
	StatusPending   = "pending"   // URL de envio emitida, arquivo ainda não conferido
	StatusAvailable = "available" // arquivo conferido
)

// Ações do log de acesso.
const (
	ActionDownload = "download"
	ActionDelete   = "delete"
)

// Tipos de arquivo aceitos, conferidos pelo conteúdo (magic bytes).
const (
	TypePDF  = "application/pdf"
	TypeJPEG = "image/jpeg"
	TypePNG  = "image/png"
	TypeHEIC = "image/heic"
)

const (
	// MaxSizeBytes é o limite por arquivo.
	MaxSizeBytes int64 = 15 << 20
	// URLTTL é a validade das URLs de envio e de download.
	URLTTL = 5 * time.Minute

	maxNameLength = 200
	// sniffLen cobre o maior prefixo que detectContentType lê.
	sniffLen = 12
)

var (
	ErrDocumentNotFound = httpx.NotFound("Documento não encontrado")
	// ErrSignedImmutable: o termo assinado na consulta e o documento clínico
	// emitido nunca são excluídos.
	ErrSignedImmutable = httpx.Conflict("Este documento não pode ser excluído")
	// errNotUploaded: a confirmação chegou antes do arquivo.
	errNotUploaded = httpx.Conflict("O arquivo ainda não foi enviado")
	errInvalidFile = httpx.Unprocessable("invalid_file", "O arquivo não corresponde ao tipo ou ao tamanho informado")
)

type Document struct {
	ID          uuid.UUID
	ClinicID    uuid.UUID
	PatientID   uuid.UUID
	Category    string
	Name        string
	ContentType string
	SizeBytes   int64
	Status      string
	UploadedBy  uuid.UUID
	// UploadedByName é o nome de quem enviou; vazio quando o Document vem
	// de Create (envio ainda não confirmado).
	UploadedByName string
	CreatedAt      time.Time
	UpdatedAt      time.Time
	// AppointmentID, ContentSHA256 e ReopenedAt só existem no termo assinado
	// ao concluir a consulta (imutável). ReopenedAt marca o termo cuja
	// consulta foi reaberta.
	AppointmentID *uuid.UUID
	// AppointmentStartsAt é o horário da consulta do termo; vem nas leituras.
	AppointmentStartsAt *time.Time
	ContentSHA256       string
	ReopenedAt          *time.Time
}

// Signed diz se é o termo assinado de uma consulta.
func (d Document) Signed() bool { return d.AppointmentID != nil }

// objectKey é a chave do arquivo no bucket: nunca contém o nome original.
func objectKey(clinicID, patientID, id uuid.UUID) string {
	return clinicID.String() + "/" + patientID.String() + "/" + id.String()
}

// Generated diz se a API gera o documento: o cliente não envia nem exclui.
func (d Document) Generated() bool { return d.Signed() || d.Category == CategoryIssued }

// visibleCategories são as categorias que o papel enxerga: admin e dentista
// tudo; recepção os administrativos e os termos de atendimento (AGENTS.md §7).
func visibleCategories(role auth.Role) []string {
	switch role {
	case auth.Admin, auth.Dentist:
		return []string{CategoryClinical, CategoryAdministrative, CategoryVisitTerm, CategoryIssued}
	case auth.Reception:
		return []string{CategoryAdministrative, CategoryVisitTerm}
	}
	return nil
}

// listCategories são as categorias da listagem: as do papel, ou só a pedida
// em ?category=. Categoria que o papel não enxerga dá lista vazia; valor que
// não é categoria é 422.
func listCategories(role auth.Role, category string) ([]string, error) {
	visible := visibleCategories(role)
	if category == "" {
		return visible, nil
	}
	switch category {
	case CategoryClinical, CategoryAdministrative, CategoryVisitTerm, CategoryIssued:
	default:
		return nil, httpx.ValidationError(map[string]string{"category": "Categoria inválida"})
	}
	if !slices.Contains(visible, category) {
		return []string{}, nil
	}
	return []string{category}, nil
}

// signedTermName é o nome do termo: data e hora do atendimento no fuso da clínica.
func signedTermName(at time.Time) string {
	return "Termo de atendimento " + at.In(br.SaoPaulo).Format("02/01/2006 15:04")
}

// issuedName é o nome do PDF emitido: o rótulo do documento e a data e hora
// da emissão no fuso da clínica.
func issuedName(label string, at time.Time) string {
	return label + " " + at.In(br.SaoPaulo).Format("02/01/2006 15:04")
}

func canAccess(role auth.Role, category string) bool {
	for _, c := range visibleCategories(role) {
		if c == category {
			return true
		}
	}
	return false
}

// detectContentType reconhece PDF, JPEG, PNG e HEIC pelos primeiros bytes.
func detectContentType(head []byte) (string, bool) {
	switch {
	case bytes.HasPrefix(head, []byte("%PDF-")):
		return TypePDF, true
	case bytes.HasPrefix(head, []byte{0xFF, 0xD8, 0xFF}):
		return TypeJPEG, true
	case bytes.HasPrefix(head, []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1A, '\n'}):
		return TypePNG, true
	case len(head) >= 12 && bytes.Equal(head[4:8], []byte("ftyp")):
		switch string(head[8:12]) {
		case "heic", "heix", "heim", "heis", "hevc", "hevx", "mif1", "msf1":
			return TypeHEIC, true
		}
	}
	return "", false
}

// validateObject confere o arquivo enviado com o que foi declarado: tamanho
// exato e tipo pelo conteúdo, não pela extensão nem pelo Content-Type.
func validateObject(d Document, obj storage.Object) error {
	if obj.Size != d.SizeBytes || obj.Size > MaxSizeBytes {
		return errInvalidFile
	}
	if got, ok := detectContentType(obj.Head); !ok || got != d.ContentType {
		return errInvalidFile
	}
	return nil
}

// validateUpload confere o que o cliente declara antes de emitir a URL.
func validateUpload(contentType string, size int64) error {
	fields := map[string]string{}
	switch contentType {
	case TypePDF, TypeJPEG, TypePNG, TypeHEIC:
	default:
		fields["content_type"] = "Aceitos: PDF, JPG, PNG e HEIC"
	}
	if size <= 0 || size > MaxSizeBytes {
		fields["size_bytes"] = "Deve ter entre 1 byte e 15 MB"
	}
	if len(fields) > 0 {
		return httpx.ValidationError(fields)
	}
	return nil
}

// cleanName deixa só o nome do arquivo: sem diretório, sem caracteres de
// controle e com até maxNameLength caracteres.
func cleanName(name string) (string, error) {
	name = strings.ReplaceAll(name, `\`, "/")
	name = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, path.Base(strings.TrimSpace(name)))
	name = strings.TrimSpace(name)
	if name == "" || name == "." || name == "/" {
		return "", httpx.ValidationError(map[string]string{"name": "Campo obrigatório"})
	}
	if utf8.RuneCountInString(name) > maxNameLength {
		return "", httpx.ValidationError(map[string]string{"name": "Deve ter no máximo 200 caracteres"})
	}
	return name, nil
}

// parseDisposition lê ?disposition= do download: inline exibe no navegador,
// attachment (o padrão) baixa. ok é falso para qualquer outro valor.
func parseDisposition(v string) (inline, ok bool) {
	switch v {
	case "", "attachment":
		return false, true
	case "inline":
		return true, true
	}
	return false, false
}
