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

func TestNormalizeBirthDateLimits(t *testing.T) {
	t.Parallel()
	for _, d := range []time.Time{refToday, date(1900, 1, 1)} {
		_, err := normalize(Data{FullName: "Ana", BirthDate: &d}, refToday)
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

	empty := patientRequest{FullName: "Ana", BirthDate: ptr(""), Sex: ptr("")}.toData()
	assert.Nil(t, empty.BirthDate)
	assert.Nil(t, empty.Sex)
}

func TestToResponse(t *testing.T) {
	t.Parallel()
	loc := time.FixedZone("-03", -3*60*60)
	created := time.Date(2026, 9, 25, 9, 30, 0, 0, loc)
	archived := time.Date(2026, 9, 25, 22, 0, 0, 0, loc)
	p := Patient{Data: Data{FullName: "Ana", BirthDate: ptr(date(1990, 5, 17))}, CreatedAt: created, UpdatedAt: created, ArchivedAt: &archived}

	res := toResponse(p)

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
