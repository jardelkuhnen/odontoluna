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
	// Responsável legal: exigido para menor de 18 anos (nome e CPF ou
	// telefone). Contato de emergência é sempre opcional.
	GuardianName          *string
	GuardianCPF           *string
	GuardianPhone         *string
	GuardianRelationship  *string
	EmergencyContactName  *string
	EmergencyContactPhone *string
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
		&d.GuardianName, &d.GuardianCPF, &d.GuardianPhone, &d.GuardianRelationship,
		&d.EmergencyContactName, &d.EmergencyContactPhone,
	} {
		*p = clean(*p)
	}
	d.CPF = apply(d.CPF, br.NormalizeCPF)
	d.Phone = apply(d.Phone, br.NormalizePhone)
	d.WhatsApp = apply(d.WhatsApp, br.NormalizePhone)
	d.ZipCode = apply(d.ZipCode, br.NormalizeCEP)
	d.State = apply(d.State, br.NormalizeUF)
	d.GuardianCPF = apply(d.GuardianCPF, br.NormalizeCPF)
	d.GuardianPhone = apply(d.GuardianPhone, br.NormalizePhone)
	d.EmergencyContactPhone = apply(d.EmergencyContactPhone, br.NormalizePhone)
	if d.Email != nil {
		e := strings.ToLower(*d.Email)
		d.Email = &e
	}
	if d.BirthDate != nil && (d.BirthDate.After(today) || d.BirthDate.Before(minBirthDate)) {
		fields["birth_date"] = "Data de nascimento inválida"
	} else if isMinor(d.BirthDate, today) {
		if d.GuardianName == nil {
			fields["guardian_name"] = "Obrigatório para paciente menor de 18 anos"
		}
		if d.GuardianCPF == nil && d.GuardianPhone == nil {
			fields["guardian_cpf"] = "Informe o CPF ou o telefone do responsável"
		}
	}
	if len(fields) > 0 {
		return Data{}, httpx.ValidationError(fields)
	}
	return d, nil
}

// adultAge é a maioridade civil (Código Civil, art. 5º).
const adultAge = 18

// age é a idade em anos completos em today (datas sem hora, em UTC).
func age(birth, today time.Time) int {
	years := today.Year() - birth.Year()
	if today.Month() < birth.Month() || (today.Month() == birth.Month() && today.Day() < birth.Day()) {
		years--
	}
	return years
}

// isMinor diz se o paciente tem menos de 18 anos em today. Sem data de
// nascimento não dá para saber: não é menor.
func isMinor(birth *time.Time, today time.Time) bool {
	return birth != nil && age(*birth, today) < adultAge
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
