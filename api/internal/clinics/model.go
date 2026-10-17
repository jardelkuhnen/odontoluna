// Package clinics são os dados cadastrais da própria clínica (o tenant).
package clinics

import (
	"slices"
	"strings"
	"time"

	"github.com/go-playground/validator/v10"
	"github.com/google/uuid"

	"github.com/jardelkuhnen/odontoluna/api/internal/platform/br"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/httpx"
)

type DocumentType string

const (
	DocumentCNPJ DocumentType = "cnpj"
	DocumentCPF  DocumentType = "cpf"
)

type Clinic struct {
	ID uuid.UUID
	Data
	CreatedAt time.Time
	UpdatedAt time.Time
}

// Data são os campos editáveis. Documento, telefone, CEP e UF ficam na forma
// normalizada de br; campo opcional vazio é nil.
type Data struct {
	LegalName      *string
	TradeName      string
	DocumentType   DocumentType
	Document       string
	CROResponsible *string
	Email          *string
	Phone          *string
	ZipCode        *string
	Street         *string
	Number         *string
	Complement     *string
	District       *string
	City           *string
	State          *string
	Timezone       string
}

var ErrClinicNotFound = httpx.NotFound("Clínica não encontrada")

// timezones são os fusos IANA do Brasil (tzdata, zone1970.tab).
var timezones = []string{
	"America/Noronha", "America/Belem", "America/Fortaleza", "America/Recife",
	"America/Araguaina", "America/Maceio", "America/Bahia", "America/Sao_Paulo",
	"America/Campo_Grande", "America/Cuiaba", "America/Santarem", "America/Porto_Velho",
	"America/Boa_Vista", "America/Manaus", "America/Eirunepe", "America/Rio_Branco",
}

// normalize limpa os campos (espaços das pontas; vazio ou só espaços vira
// nil) e só então valida e normaliza com br o que sobrou: documento conforme
// o tipo, telefone, CEP, UF, e-mail e fuso do Brasil. Por isso o DTO não
// valida esses formatos: "" ou "  " num campo opcional é ausência, não erro.
func normalize(d Data) (Data, error) {
	fields := map[string]string{}
	d.TradeName = strings.TrimSpace(d.TradeName)
	if d.TradeName == "" {
		fields["trade_name"] = "Campo obrigatório"
	}
	for _, p := range []**string{
		&d.LegalName, &d.CROResponsible, &d.Email, &d.Phone, &d.ZipCode, &d.Street,
		&d.Number, &d.Complement, &d.District, &d.City, &d.State,
	} {
		*p = clean(*p)
	}
	doc, field, msg := normalizeDocument(d.DocumentType, d.Document)
	if msg != "" {
		fields[field] = msg
	}
	d.Document = doc
	if !slices.Contains(timezones, d.Timezone) {
		fields["timezone"] = "Fuso horário inválido"
	}
	d.Phone = format(fields, "phone", "Telefone inválido", d.Phone, br.NormalizePhone)
	d.ZipCode = format(fields, "zip_code", "CEP inválido", d.ZipCode, br.NormalizeCEP)
	d.State = format(fields, "state", "UF inválida", d.State, br.NormalizeUF)
	d.Email = format(fields, "email", "E-mail inválido", d.Email, normalizeEmail)
	if len(fields) > 0 {
		return Data{}, httpx.ValidationError(fields)
	}
	return d, nil
}

// normalizeDocument valida o CNPJ ou o CPF conforme o tipo. Com erro,
// devolve o campo e a mensagem.
func normalizeDocument(t DocumentType, doc string) (normalized, field, msg string) {
	var ok bool
	switch t {
	case DocumentCNPJ:
		normalized, ok = br.NormalizeCNPJ(doc)
		msg = "CNPJ inválido"
	case DocumentCPF:
		normalized, ok = br.NormalizeCPF(doc)
		msg = "CPF inválido"
	default:
		return "", "document_type", "Opção inválida"
	}
	if !ok {
		return "", "document", msg
	}
	return normalized, "", ""
}

// clean tira espaços das pontas; texto vazio vira nil.
func clean(s *string) *string {
	if s == nil {
		return nil
	}
	v := strings.TrimSpace(*s)
	if v == "" {
		return nil
	}
	return &v
}

// format normaliza o campo opcional já limpo com fn; valor inválido registra
// msg em fields[field].
func format(fields map[string]string, field, msg string, s *string, fn func(string) (string, bool)) *string {
	if s == nil {
		return nil
	}
	v, ok := fn(*s)
	if !ok {
		fields[field] = msg
		return nil
	}
	return &v
}

// emailValidator aplica a mesma regra da tag email do httpx.Bind.
var emailValidator = validator.New()

// normalizeEmail devolve o e-mail em minúsculas e se ele é válido.
func normalizeEmail(s string) (string, bool) {
	e := strings.ToLower(s)
	return e, emailValidator.Var(e, "email") == nil
}
