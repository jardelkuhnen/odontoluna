package patients

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jardelkuhnen/odontoluna/api/internal/platform/br"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/httpx"
)

func ptr[T any](v T) *T { return &v }

func date(y int, m time.Month, d int) time.Time { return time.Date(y, m, d, 0, 0, 0, 0, time.UTC) }

var refToday = date(2026, 9, 25)

func TestNormalize(t *testing.T) {
	t.Parallel()
	in := Data{
		FullName:   "  Maria da Silva  ",
		SocialName: ptr("   "),
		CPF:        ptr("529.982.247-25"),
		BirthDate:  ptr(date(1990, 5, 17)),
		Sex:        ptr(SexFemale),
		Phone:      ptr("(11) 98765-4321"),
		WhatsApp:   ptr("11 3456-7890"),
		Email:      ptr(" Maria@Example.COM "),
		ZipCode:    ptr("01310-100"),
		Street:     ptr(" Av. Paulista "),
		Number:     ptr("1000"),
		Complement: ptr(""),
		District:   ptr("Bela Vista"),
		City:       ptr("São Paulo"),
		State:      ptr("sp"),
		Notes:      ptr("  alergia a dipirona\n"),
	}

	got, err := normalize(in, refToday)

	require.NoError(t, err)
	assert.Equal(t, Data{
		FullName:   "Maria da Silva",
		SocialName: nil,
		CPF:        ptr("52998224725"),
		BirthDate:  ptr(date(1990, 5, 17)),
		Sex:        ptr(SexFemale),
		Phone:      ptr("5511987654321"),
		WhatsApp:   ptr("551134567890"),
		Email:      ptr("maria@example.com"),
		ZipCode:    ptr("01310100"),
		Street:     ptr("Av. Paulista"),
		Number:     ptr("1000"),
		Complement: nil,
		District:   ptr("Bela Vista"),
		City:       ptr("São Paulo"),
		State:      ptr("SP"),
		Notes:      ptr("alergia a dipirona"),
	}, got)
}

func TestNormalizeOnlyName(t *testing.T) {
	t.Parallel()
	got, err := normalize(Data{FullName: "Ana"}, refToday)

	require.NoError(t, err)
	assert.Equal(t, Data{FullName: "Ana"}, got)
}

func TestNormalizeInvalid(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		data Data
		want map[string]string
	}{
		{"nome em branco", Data{FullName: "   "}, map[string]string{"full_name": "Campo obrigatório"}},
		{"nascimento amanhã", Data{FullName: "Ana", BirthDate: ptr(refToday.AddDate(0, 0, 1))},
			map[string]string{"birth_date": "Data de nascimento inválida"}},
		{"nascimento antes de 1900", Data{FullName: "Ana", BirthDate: ptr(date(1899, 12, 31))},
			map[string]string{"birth_date": "Data de nascimento inválida"}},
		{"os dois", Data{FullName: "", BirthDate: ptr(refToday.AddDate(1, 0, 0))}, map[string]string{
			"full_name": "Campo obrigatório", "birth_date": "Data de nascimento inválida",
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			_, err := normalize(tt.data, refToday)

			var e *httpx.Error
			require.ErrorAs(t, err, &e)
			assert.Equal(t, 422, e.Status)
			assert.Equal(t, tt.want, e.Fields)
		})
	}
}

func TestNormalizeGuardian(t *testing.T) {
	t.Parallel()
	in := Data{
		FullName:              "Lucas",
		GuardianName:          ptr("  Mariana Prado "),
		GuardianCPF:           ptr("529.982.247-25"),
		GuardianPhone:         ptr("(11) 98765-4321"),
		GuardianRelationship:  ptr(" Mãe "),
		EmergencyContactName:  ptr("   "),
		EmergencyContactPhone: ptr("11 3456-7890"),
	}

	got, err := normalize(in, refToday)

	require.NoError(t, err)
	assert.Equal(t, ptr("Mariana Prado"), got.GuardianName)
	assert.Equal(t, ptr("52998224725"), got.GuardianCPF)
	assert.Equal(t, ptr("5511987654321"), got.GuardianPhone)
	assert.Equal(t, ptr("Mãe"), got.GuardianRelationship)
	assert.Nil(t, got.EmergencyContactName)
	assert.Equal(t, ptr("551134567890"), got.EmergencyContactPhone)
}

func TestNormalizeMinorGuardian(t *testing.T) {
	t.Parallel()
	minor := ptr(refToday.AddDate(-18, 0, 1)) // faz 18 anos amanhã
	tests := []struct {
		name string
		data Data
		want map[string]string // nil: válido
	}{
		{"menor sem responsável", Data{FullName: "Lucas", BirthDate: minor}, map[string]string{
			"guardian_name": "Obrigatório para paciente menor de 18 anos",
			"guardian_cpf":  "Informe o CPF ou o telefone do responsável",
		}},
		{"menor só com nome", Data{FullName: "Lucas", BirthDate: minor, GuardianName: ptr("Mariana")},
			map[string]string{"guardian_cpf": "Informe o CPF ou o telefone do responsável"}},
		{"menor só com contato", Data{FullName: "Lucas", BirthDate: minor, GuardianPhone: ptr("11987654321")},
			map[string]string{"guardian_name": "Obrigatório para paciente menor de 18 anos"}},
		{"menor com nome em branco", Data{FullName: "Lucas", BirthDate: minor, GuardianName: ptr("  "), GuardianCPF: ptr("52998224725")},
			map[string]string{"guardian_name": "Obrigatório para paciente menor de 18 anos"}},
		{"menor com nome e CPF", Data{FullName: "Lucas", BirthDate: minor, GuardianName: ptr("Mariana"), GuardianCPF: ptr("52998224725")}, nil},
		{"menor com nome e telefone", Data{FullName: "Lucas", BirthDate: minor, GuardianName: ptr("Mariana"), GuardianPhone: ptr("11987654321")}, nil},
		{"faz 18 hoje", Data{FullName: "Ana", BirthDate: ptr(refToday.AddDate(-18, 0, 0))}, nil},
		{"sem nascimento", Data{FullName: "Ana"}, nil},
		{"nascimento inválido não cobra responsável", Data{FullName: "Ana", BirthDate: ptr(refToday.AddDate(0, 0, 1))},
			map[string]string{"birth_date": "Data de nascimento inválida"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			_, err := normalize(tt.data, refToday)
			if tt.want == nil {
				assert.NoError(t, err)
				return
			}
			var e *httpx.Error
			require.ErrorAs(t, err, &e)
			assert.Equal(t, tt.want, e.Fields)
		})
	}
}

func TestAge(t *testing.T) {
	t.Parallel()
	tests := []struct {
		birth, today time.Time
		want         int
	}{
		{date(2008, 9, 25), date(2026, 9, 25), 18},
		{date(2008, 9, 26), date(2026, 9, 25), 17},
		{date(2008, 10, 1), date(2026, 9, 25), 17},
		{date(2008, 8, 30), date(2026, 9, 25), 18},
		{date(2026, 9, 25), date(2026, 9, 25), 0},
		{date(2008, 2, 29), date(2026, 2, 28), 17},
		{date(2008, 2, 29), date(2026, 3, 1), 18},
	}
	for _, tt := range tests {
		assert.Equal(t, tt.want, age(tt.birth, tt.today), "%s em %s", tt.birth.Format(dateLayout), tt.today.Format(dateLayout))
	}
	assert.False(t, isMinor(nil, refToday))
	assert.True(t, isMinor(ptr(date(2008, 9, 26)), refToday))
	assert.False(t, isMinor(ptr(date(2008, 9, 25)), refToday))
}

func TestNormalizeBirthDateLimits(t *testing.T) {
	t.Parallel()
	for _, d := range []time.Time{refToday, date(1900, 1, 1)} {
		// Nascido hoje é menor: precisa de responsável.
		_, err := normalize(Data{FullName: "Ana", BirthDate: &d, GuardianName: ptr("Mãe"), GuardianPhone: ptr("11987654321")}, refToday)
		assert.NoError(t, err, d)
	}
}

func TestToday(t *testing.T) {
	t.Parallel()
	// 01:30 UTC de 26/09 ainda é 25/09 em São Paulo.
	assert.Equal(t, date(2026, 9, 25), today(time.Date(2026, 9, 26, 1, 30, 0, 0, time.UTC), br.SaoPaulo))
	assert.Equal(t, date(2026, 9, 26), today(time.Date(2026, 9, 26, 3, 0, 0, 0, time.UTC), br.SaoPaulo))
}

func TestParseQuery(t *testing.T) {
	t.Parallel()
	tests := []struct {
		q, wantName, wantDigits string
	}{
		{"", "", ""},
		{"   ", "", ""},
		{"maria", "%maria%", ""},
		{"  Maria   Silva ", "%Maria%Silva%", ""},
		{"joão", "%joão%", ""},
		{"50%", "%50\\%%", ""},
		{"a_b", "%a\\_b%", ""},
		{`c:\x`, `%c:\\x%`, ""},
		{"maria 123", "%maria%123%", ""},
		{"529.982.247-25", "", "52998224725"},
		{"52998224725", "", "52998224725"},
		{"(11) 98765-4321", "", "11987654321"},
		{"4321", "", "4321"},
	}
	for _, tt := range tests {
		t.Run(tt.q, func(t *testing.T) {
			t.Parallel()
			name, digits := parseQuery(tt.q)
			assert.Equal(t, tt.wantName, name)
			assert.Equal(t, tt.wantDigits, digits)
		})
	}
}

func TestSexConversion(t *testing.T) {
	t.Parallel()
	assert.Nil(t, sexToDB(nil))
	assert.Nil(t, sexFromDB(nil))
	assert.Equal(t, ptr("male"), sexToDB(ptr(SexMale)))
	assert.Equal(t, ptr(SexOther), sexFromDB(ptr("other")))
}

func TestRequestToData(t *testing.T) {
	t.Parallel()
	req := patientRequest{FullName: "Ana", BirthDate: ptr("1990-05-17"), Sex: ptr("male"), CPF: ptr("529.982.247-25")}

	d := req.toData()

	assert.Equal(t, ptr(date(1990, 5, 17)), d.BirthDate)
	assert.Equal(t, ptr(SexMale), d.Sex)
	assert.Equal(t, ptr("529.982.247-25"), d.CPF, "normalizar é papel do service")

	g := patientRequest{
		FullName: "Lucas", GuardianName: ptr("M"), GuardianCPF: ptr("1"), GuardianPhone: ptr("2"),
		GuardianRelationship: ptr("Mãe"), EmergencyContactName: ptr("R"), EmergencyContactPhone: ptr("3"),
	}.toData()
	assert.Equal(t, []*string{ptr("M"), ptr("1"), ptr("2"), ptr("Mãe"), ptr("R"), ptr("3")},
		[]*string{g.GuardianName, g.GuardianCPF, g.GuardianPhone, g.GuardianRelationship, g.EmergencyContactName, g.EmergencyContactPhone})

	empty := patientRequest{FullName: "Ana", BirthDate: ptr(""), Sex: ptr("")}.toData()
	assert.Nil(t, empty.BirthDate)
	assert.Nil(t, empty.Sex)
}

func TestToResponse(t *testing.T) {
	t.Parallel()
	loc := time.FixedZone("-03", -3*60*60)
	created := time.Date(2026, 9, 25, 9, 30, 0, 0, loc)
	archived := time.Date(2026, 9, 25, 22, 0, 0, 0, loc)
	p := Patient{Data: Data{
		FullName: "Ana", BirthDate: ptr(date(1990, 5, 17)), GuardianName: ptr("M"), GuardianCPF: ptr("1"),
		GuardianPhone: ptr("2"), GuardianRelationship: ptr("Mãe"), EmergencyContactName: ptr("R"), EmergencyContactPhone: ptr("3"),
	}, CreatedAt: created, UpdatedAt: created, ArchivedAt: &archived}

	res := toResponse(p)

	assert.Equal(t, []*string{ptr("M"), ptr("1"), ptr("2"), ptr("Mãe"), ptr("R"), ptr("3")},
		[]*string{res.GuardianName, res.GuardianCPF, res.GuardianPhone, res.GuardianRelationship, res.EmergencyContactName, res.EmergencyContactPhone})

	assert.Equal(t, ptr("1990-05-17"), res.BirthDate)
	assert.Equal(t, time.UTC, res.CreatedAt.Location())
	assert.Equal(t, time.UTC, res.UpdatedAt.Location())
	assert.Equal(t, time.UTC, res.ArchivedAt.Location())
	assert.True(t, res.CreatedAt.Equal(created))
	assert.True(t, res.ArchivedAt.Equal(archived))
	assert.Nil(t, toResponse(Patient{}).BirthDate)
	assert.Nil(t, toResponse(Patient{}).ArchivedAt)
}

func TestParseArchived(t *testing.T) {
	t.Parallel()
	for in, want := range map[string]bool{"": false, "false": false, "true": true, "1": true, "0": false} {
		got, err := parseArchived(in)
		require.NoError(t, err, in)
		assert.Equal(t, want, got, in)
	}
	_, err := parseArchived("sim")
	var e *httpx.Error
	require.ErrorAs(t, err, &e)
	assert.Equal(t, map[string]string{"archived": "Deve ser true ou false"}, e.Fields)
}
