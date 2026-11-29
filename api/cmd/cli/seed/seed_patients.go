package seed

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/jardelkuhnen/odontoluna/api/internal/db"
	"github.com/jardelkuhnen/odontoluna/api/internal/patients"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/httpx"
)

// Pacientes fictícios em pt-BR (inspirados em backend/app/seeds/demo_data.py
// do DentalPin). Os CPFs são gerados: base de 9 dígitos + dígitos
// verificadores, por isso válidos e sem relação com pessoas reais.
type demoPatient struct {
	name, cpfBase, birth, phone string
	sex                         patients.Sex
	zip, street, number         string
	district, city, state       string
	email, notes                string
}

var demoPatients = []demoPatient{
	{"Ana Beatriz Martins", "123456789", "1988-03-14", "11987654321", patients.SexFemale, "01310100", "Avenida Paulista", "1578", "Bela Vista", "São Paulo", "SP", "ana.martins@example.com", "Prefere horários à tarde."},
	{"Carlos Eduardo Pereira", "234567891", "1975-11-02", "11976543210", patients.SexMale, "04538132", "Avenida Brigadeiro Faria Lima", "3477", "Itaim Bibi", "São Paulo", "SP", "carlos.pereira@example.com", "Alergia a penicilina."},
	{"Fernanda Lima Ribeiro", "345678912", "1992-07-21", "21998765432", patients.SexFemale, "22041001", "Rua Barata Ribeiro", "370", "Copacabana", "Rio de Janeiro", "RJ", "fernanda.ribeiro@example.com", ""},
	{"João Pedro Santos", "456789123", "2001-01-30", "31991234567", patients.SexMale, "30130010", "Avenida Afonso Pena", "1500", "Centro", "Belo Horizonte", "MG", "joao.santos@example.com", ""},
	{"Luciana Ferreira Gomes", "567891234", "1969-09-09", "41988887777", patients.SexFemale, "80010000", "Rua XV de Novembro", "700", "Centro", "Curitiba", "PR", "luciana.gomes@example.com", "Hipertensa; confirmar medicação antes de anestesia."},
	{"Marcos Vinícius Oliveira", "678912345", "1983-05-17", "51997776655", patients.SexMale, "90010150", "Rua dos Andradas", "1234", "Centro Histórico", "Porto Alegre", "RS", "marcos.oliveira@example.com", ""},
	{"Patrícia Alves Barbosa", "789123456", "1995-12-25", "61996665544", patients.SexFemale, "70070010", "SQS 308 Bloco A", "101", "Asa Sul", "Brasília", "DF", "patricia.barbosa@example.com", ""},
	{"Rafael Souza Cardoso", "891234567", "1979-04-08", "71995554433", patients.SexMale, "40020000", "Avenida Sete de Setembro", "2000", "Barra", "Salvador", "BA", "rafael.cardoso@example.com", "Bruxismo; usa placa."},
	{"Camila Rodrigues Dias", "912345678", "2010-08-19", "81994443322", patients.SexFemale, "50030230", "Rua da Aurora", "295", "Boa Vista", "Recife", "PE", "", "Menor de idade; acompanhada pela mãe."},
	{"Gustavo Henrique Teixeira", "135792468", "1958-02-03", "85993332211", patients.SexMale, "60060440", "Avenida Duque de Caxias", "850", "Centro", "Fortaleza", "CE", "gustavo.teixeira@example.com", "Diabético."},
	{"Isabela Moreira Castro", "246813579", "1990-10-11", "62992221100", patients.SexFemale, "74003010", "Avenida Goiás", "400", "Setor Central", "Goiânia", "GO", "isabela.castro@example.com", ""},
	{"Thiago Nunes Araújo", "357924681", "1986-06-27", "92991110099", patients.SexMale, "69010001", "Avenida Eduardo Ribeiro", "620", "Centro", "Manaus", "AM", "thiago.araujo@example.com", ""},
	{"Beatriz Cavalcanti Freitas", "468135792", "1972-03-05", "48990009988", patients.SexFemale, "88010000", "Rua Felipe Schmidt", "515", "Centro", "Florianópolis", "SC", "beatriz.freitas@example.com", "Ansiedade no consultório; agendar com folga."},
	{"Leonardo Batista Correia", "579246813", "1999-09-14", "27989998877", patients.SexMale, "29055000", "Avenida Nossa Senhora da Penha", "1100", "Santa Lúcia", "Vitória", "ES", "leonardo.correia@example.com", ""},
	{"Sofia Mendes Carvalho", "681357924", "2016-11-23", "19988887766", patients.SexFemale, "13015000", "Rua Barão de Jaguara", "900", "Centro", "Campinas", "SP", "", "Primeira visita de odontopediatria."},
}

// demoGuardian é o responsável legal e o contato de emergência de um
// paciente demo (exigido para menor de 18 anos).
type demoGuardian struct {
	name, relationship, cpfBase, phone string
	emergencyName, emergencyPhone      string
}

// demoGuardians, pelo nome do paciente: os menores de idade e um adulto só
// com contato de emergência.
var demoGuardians = map[string]demoGuardian{
	"Camila Rodrigues Dias":  {"Renata Rodrigues Dias", "Mãe", "975318642", "81994443322", "Paulo Dias", "81993332211"},
	"Sofia Mendes Carvalho":  {"André Mendes Carvalho", "Pai", "864213579", "19988887766", "Helena Mendes Carvalho", "19977776655"},
	"Luciana Ferreira Gomes": {"", "", "", "", "Roberto Gomes", "41987776655"},
}

// cpfDigit é o dígito verificador do CPF: pesos decrescentes a partir de
// len+1 até 2, resto de (soma*10)/11, com 10 virando 0.
func cpfDigit(d string) byte {
	sum, weight := 0, len(d)+1
	for i := range len(d) {
		sum += int(d[i]-'0') * weight
		weight--
	}
	return byte('0' + sum*10%11%10)
}

// cpfFromBase completa uma base de 9 dígitos com os dois verificadores.
func cpfFromBase(base string) string {
	d := base + string(cpfDigit(base))
	return d + string(cpfDigit(d))
}

func (p demoPatient) data() (patients.Data, error) {
	birth, err := time.Parse(time.DateOnly, p.birth)
	if err != nil {
		return patients.Data{}, fmt.Errorf("birth date of %s: %w", p.name, err)
	}
	cpf, sex := cpfFromBase(p.cpfBase), p.sex
	d := patients.Data{
		FullName: p.name, CPF: &cpf, BirthDate: &birth, Sex: &sex,
		Phone: &p.phone, WhatsApp: &p.phone,
		ZipCode: &p.zip, Street: &p.street, Number: &p.number,
		District: &p.district, City: &p.city, State: &p.state,
	}
	// Vazio vira nil no service.
	d.Email, d.Notes = &p.email, &p.notes
	if g, ok := demoGuardians[p.name]; ok {
		d.GuardianName, d.GuardianRelationship, d.GuardianPhone = &g.name, &g.relationship, &g.phone
		d.EmergencyContactName, d.EmergencyContactPhone = &g.emergencyName, &g.emergencyPhone
		if g.cpfBase != "" {
			cpf := cpfFromBase(g.cpfBase)
			d.GuardianCPF = &cpf
		}
	}
	return d, nil
}

// seedPatients cria os pacientes demo que ainda não existem na clínica
// (identificados pelo CPF, ativos ou arquivados).
func seedPatients(ctx context.Context, q *db.Queries, clinicID uuid.UUID) error {
	svc := patients.NewService(patients.NewRepository(q))
	for _, p := range demoPatients {
		d, err := p.data()
		if err != nil {
			return err
		}
		found, err := hasCPF(ctx, svc, clinicID, *d.CPF)
		if err != nil {
			return err
		}
		if found {
			continue
		}
		if _, err := svc.Create(ctx, clinicID, d); err != nil {
			return fmt.Errorf("create patient %s: %w", p.name, err)
		}
	}
	return nil
}

// hasCPF busca antes de criar: um insert duplicado abortaria a transação.
func hasCPF(ctx context.Context, svc *patients.Service, clinicID uuid.UUID, cpf string) (bool, error) {
	for _, archived := range []bool{false, true} {
		_, total, err := svc.List(ctx, clinicID, patients.ListFilter{
			Query: cpf, Archived: archived, Page: httpx.Pagination{Page: 1, PageSize: 1},
		})
		if err != nil {
			return false, fmt.Errorf("find patient by cpf: %w", err)
		}
		if total > 0 {
			return true, nil
		}
	}
	return false, nil
}
