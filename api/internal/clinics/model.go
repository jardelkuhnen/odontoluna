// Package clinics são os dados cadastrais da própria clínica (o tenant).
package clinics

import (
	"slices"
	"strings"
	"time"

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

// normalize limpa os campos (espaços, vazio vira nil, documentos na forma de
// br) e confere as regras que o DTO não cobre: documento conforme o tipo e
// fuso do Brasil.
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
	doc, msg := normalizeDocument(d.DocumentType, d.Document)
	if msg != "" {
		fields["document"] = msg
	}
	d.Document = doc
	if !slices.Contains(timezones, d.Timezone) {
		fields["timezone"] = "Fuso horário inválido"
	}
	d.Phone = apply(d.Phone, br.NormalizePhone)
	d.ZipCode = apply(d.ZipCode, br.NormalizeCEP)
	d.State = apply(d.State, br.NormalizeUF)
	if d.Email != nil {
		e := strings.ToLower(*d.Email)
		d.Email = &e
	}
	if len(fields) > 0 {
		return Data{}, httpx.ValidationError(fields)
	}
	return d, nil
}

// normalizeDocument valida o CNPJ ou o CPF conforme o tipo (já conferido no
// DTO). Com erro, devolve a mensagem.
func normalizeDocument(t DocumentType, doc string) (normalized, msg string) {
	if t == DocumentCPF {
		normalized, ok := br.NormalizeCPF(doc)
		if !ok {
			return "", "CPF inválido"
		}
		return normalized, ""
	}
	normalized, ok := br.NormalizeCNPJ(doc)
	if !ok {
		return "", "CNPJ inválido"
	}
	return normalized, ""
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

// apply normaliza com br; o formato já foi validado no DTO (tags phone, cep,
// uf).
func apply(s *string, normalize func(string) (string, bool)) *string {
	if s == nil {
		return nil
	}
	v, _ := normalize(*s)
	return &v
}
