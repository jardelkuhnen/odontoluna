// Package patients é o cadastro de pacientes da clínica.
package patients

import (
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/jardelkuhnen/odontoluna/api/internal/platform/br"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/httpx"
)

type Sex string

const (
	SexFemale Sex = "female"
	SexMale   Sex = "male"
	SexOther  Sex = "other"
)

type Patient struct {
	ID       uuid.UUID
	ClinicID uuid.UUID
	Data
	ArchivedAt *time.Time
	CreatedAt  time.Time
	UpdatedAt  time.Time
}

// Data são os campos editáveis. Documentos, telefones, CEP e UF ficam na
// forma normalizada de br; campo vazio é nil.
type Data struct {
	FullName   string
	SocialName *string
	CPF        *string
	BirthDate  *time.Time // só a data, em UTC
	Sex        *Sex
	Phone      *string
	WhatsApp   *string
	Email      *string
	ZipCode    *string
	Street     *string
	Number     *string
	Complement *string
	District   *string
	City       *string
	State      *string
	Notes      *string
}

// ListFilter: Query busca por nome (sem acento, termos na ordem) ou, se só
// tiver dígitos e pontuação, por CPF, telefone e WhatsApp.
type ListFilter struct {
	Query    string
	Archived bool
	Page     httpx.Pagination
}

var (
	ErrPatientNotFound = httpx.NotFound("Paciente não encontrado")
	ErrDuplicateCPF    = httpx.Conflict("Já existe um paciente com este CPF nesta clínica")
)

// minBirthDate é o limite inferior aceito para data de nascimento.
var minBirthDate = time.Date(1900, 1, 1, 0, 0, 0, 0, time.UTC)

// normalize limpa os campos (espaços, vazio vira nil, documentos na forma de
// br) e confere as regras que o DTO não cobre. today é a data de hoje no
// fuso da clínica.
func normalize(d Data, today time.Time) (Data, error) {
	fields := map[string]string{}
	d.FullName = strings.TrimSpace(d.FullName)
	if d.FullName == "" {
		fields["full_name"] = "Campo obrigatório"
	}
	for _, p := range []**string{
		&d.SocialName, &d.CPF, &d.Phone, &d.WhatsApp, &d.Email, &d.ZipCode, &d.Street,
		&d.Number, &d.Complement, &d.District, &d.City, &d.State, &d.Notes,
	} {
		*p = clean(*p)
	}
	d.CPF = apply(d.CPF, br.NormalizeCPF)
	d.Phone = apply(d.Phone, br.NormalizePhone)
	d.WhatsApp = apply(d.WhatsApp, br.NormalizePhone)
	d.ZipCode = apply(d.ZipCode, br.NormalizeCEP)
	d.State = apply(d.State, br.NormalizeUF)
	if d.Email != nil {
		e := strings.ToLower(*d.Email)
		d.Email = &e
	}
	if d.BirthDate != nil && (d.BirthDate.After(today) || d.BirthDate.Before(minBirthDate)) {
		fields["birth_date"] = "Data de nascimento inválida"
	}
	if len(fields) > 0 {
		return Data{}, httpx.ValidationError(fields)
	}
	return d, nil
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

// apply normaliza com br; o formato já foi validado no DTO (tags cpf,
// phone, cep, uf).
func apply(s *string, normalize func(string) (string, bool)) *string {
	if s == nil {
		return nil
	}
	v, _ := normalize(*s)
	return &v
}

// today devolve a data de hoje no fuso, como meia-noite UTC (o formato das
// datas sem hora).
func today(now time.Time, loc *time.Location) time.Time {
	y, m, d := now.In(loc).Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

var likeEscaper = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)

// parseQuery transforma o termo de busca nos filtros da query: padrão LIKE
// do nome ("maria silva" → "%maria%silva%") ou os dígitos de um documento
// ou telefone.
func parseQuery(q string) (namePattern, digits string) {
	q = strings.TrimSpace(q)
	if q == "" {
		return "", ""
	}
	if d, ok := br.Digits(q); ok {
		return "", d
	}
	words := strings.Fields(q)
	for i, w := range words {
		words[i] = likeEscaper.Replace(w)
	}
	return "%" + strings.Join(words, "%") + "%", ""
}
