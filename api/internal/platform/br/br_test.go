package br

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

type normalizeCase struct {
	in, want string
	ok       bool
}

func runNormalize(t *testing.T, fn func(string) (string, bool), tests []normalizeCase) {
	t.Helper()
	for _, tt := range tests {
		t.Run(tt.in, func(t *testing.T) {
			t.Parallel()
			got, ok := fn(tt.in)
			assert.Equal(t, tt.ok, ok)
			if tt.ok {
				assert.Equal(t, tt.want, got)
			}
		})
	}
}

func TestDigits(t *testing.T) {
	t.Parallel()
	runNormalize(t, Digits, []normalizeCase{
		{"529.982.247-25", "52998224725", true},
		{"(11) 98765-4321", "11987654321", true},
		{"+55 11 3456", "55113456", true},
		{"123", "123", true},
		{"maria", "", false},
		{"maria 123", "", false},
		{"12a", "", false},
		{"", "", false},
		{" - ", "", false},
	})
}

func TestNormalizeCPF(t *testing.T) {
	t.Parallel()
	runNormalize(t, NormalizeCPF, []normalizeCase{
		{"529.982.247-25", "52998224725", true},
		{"52998224725", "52998224725", true},
		{"111.444.777-35", "11144477735", true},
		{" 390.533.447-05 ", "39053344705", true},
		{"123.456.789-09", "12345678909", true}, // primeiro dígito 0
		{"000.000.001-91", "00000000191", true}, // zeros à esquerda
		{"111.111.111-11", "", false},           // repetido: passa no DV, mas não vale
		{"000.000.000-00", "", false},
		{"999.999.999-99", "", false},
		{"529.982.247-24", "", false},  // segundo dígito errado
		{"529.982.247-15", "", false},  // primeiro dígito errado
		{"529.982.247-2", "", false},   // curto
		{"529.982.247-255", "", false}, // longo
		{"529.982.247-2a", "", false},  // letra
		{"529_982_247_25", "", false},  // separador desconhecido
		{"", "", false},
	})
}

func TestNormalizeCNPJ(t *testing.T) {
	t.Parallel()
	runNormalize(t, NormalizeCNPJ, []normalizeCase{
		{"11.222.333/0001-81", "11222333000181", true},
		{"11222333000181", "11222333000181", true},
		{"12.ABC.345/01DE-35", "12ABC34501DE35", true}, // alfanumérico (exemplo da Receita)
		{"12.abc.345/01de-35", "12ABC34501DE35", true}, // minúsculas viram maiúsculas
		{"45.723.174/0001-10", "45723174000110", true},
		{"11.444.777/0001-61", "11444777000161", true},
		{"9Z.8Y7.X6W/5V41-86", "9Z8Y7X6W5V4186", true}, // 9 e Z nos limites dos intervalos
		{"ZZ.999.999/0001-91", "ZZ999999000191", true}, // primeiro dígito 9 (resto 2)
		{"A9Z000000001-44", "A9Z00000000144", true},
		{"ZZ.999.999/0001-01", "", false},
		{"11.222.333/0001-82", "", false}, // segundo dígito errado
		{"11.222.333/0001-71", "", false}, // primeiro dígito errado
		{"12.ABC.345/01DE-36", "", false},
		{"12.ABC.345/01DE-3X", "", false}, // letra no dígito verificador
		{"00.000.000/0000-00", "", false}, // repetido
		{"11.111.111/1111-11", "", false},
		{"11.222.333/0001-8", "", false},  // curto
		{"12.AB#.345/01DE-35", "", false}, // caractere inválido
		{"", "", false},
	})
}

func TestCNPJDigitWeightsWrap(t *testing.T) {
	t.Parallel()
	// Soma cujo resto é 0 e 1: dígito 0.
	assert.Equal(t, byte('0'), cnpjDigit("000000000000"))
	assert.Equal(t, byte('8'), cnpjDigit("112223330001"))
	assert.Equal(t, byte('1'), cnpjDigit("1122233300018"))
}

func TestNormalizeCEP(t *testing.T) {
	t.Parallel()
	runNormalize(t, NormalizeCEP, []normalizeCase{
		{"01310-100", "01310100", true},
		{"01310100", "01310100", true},
		{"01.310-100", "01310100", true},
		{"00000-000", "", false},
		{"01310-10", "", false},
		{"01310-1000", "", false},
		{"0131O-100", "", false}, // letra O
		{"", "", false},
	})
}

func TestNormalizeUF(t *testing.T) {
	t.Parallel()
	runNormalize(t, NormalizeUF, []normalizeCase{
		{"SP", "SP", true},
		{"sp", "SP", true},
		{" df ", "DF", true},
		{"AC", "AC", true},
		{"TO", "TO", true},
		{"XX", "", false},
		{"S", "", false},
		{"SPX", "", false},
		{"", "", false},
	})
	assert.Len(t, ufs, 27)
}

func TestNormalizePhone(t *testing.T) {
	t.Parallel()
	runNormalize(t, NormalizePhone, []normalizeCase{
		{"(11) 98765-4321", "5511987654321", true},
		{"11987654321", "5511987654321", true},
		{"+55 11 98765-4321", "5511987654321", true},
		{"5511987654321", "5511987654321", true},
		{"(11) 3456-7890", "551134567890", true},    // fixo
		{"(21) 2345-6789", "552123456789", true},    // fixo começando por 2
		{"(51) 5345-6789", "555153456789", true},    // fixo começando por 5
		{"551134567890", "551134567890", true},      // fixo com país
		{"(55) 99999-8888", "5555999998888", true},  // DDD 55 (RS) sem país
		{"55 55 99999-8888", "5555999998888", true}, // DDD 55 com país
		{"(11) 88765-4321", "", false},              // 9 dígitos sem começar por 9
		{"(11) 6456-7890", "", false},               // fixo começando por 6
		{"(11) 1456-7890", "", false},               // fixo começando por 1
		{"(20) 98765-4321", "", false},              // DDD inexistente
		{"(10) 98765-4321", "", false},
		{"(11) 98765-432", "", false},   // curto
		{"(11) 98765-43210", "", false}, // longo sem país
		{"+1 415 555 2671", "", false},  // outro país
		{"(11) 9876a-4321", "", false},
		{"", "", false},
	})
}

func TestSum(t *testing.T) {
	t.Parallel()
	assert.Equal(t, Cents(0), Sum())
	assert.Equal(t, Cents(150), Sum(100, 50))
	assert.Equal(t, Cents(25), Sum(100, -75))
}

func TestPercent(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name        string
		value       Cents
		basisPoints int64
		want        Cents
	}{
		{"10% de R$ 19,95 arredonda 199,5 para cima", 1995, 1000, 200},
		{"10% de R$ 19,94 arredonda 199,4 para baixo", 1994, 1000, 199},
		{"12,5% de R$ 100,00", 10000, 1250, 1250},
		{"33,33% de R$ 10,00", 1000, 3333, 333},
		{"0,01% de R$ 50,00 = meio centavo, para cima", 5000, 1, 1},
		{"0,01% de R$ 49,99 = menos de meio centavo", 4999, 1, 0},
		{"100%", 1995, 10000, 1995},
		{"0%", 1995, 0, 0},
		{"zero", 0, 1500, 0},
		{"negativo arredonda para longe do zero", -1995, 1000, -200},
		{"negativo abaixo de meio", -1994, 1000, -199},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.want, tt.value.Percent(tt.basisPoints))
		})
	}
}

func TestDay(t *testing.T) {
	t.Parallel()
	manaus := mustLoad("America/Manaus")
	tests := []struct {
		name      string
		at        time.Time
		loc       *time.Location
		wantStart string
		wantEnd   string
	}{
		{"meio do dia", time.Date(2026, 9, 25, 15, 0, 0, 0, time.UTC), SaoPaulo,
			"2026-09-25T03:00:00Z", "2026-09-26T03:00:00Z"},
		{"01:00 UTC ainda é o dia anterior em São Paulo", time.Date(2026, 9, 26, 1, 0, 0, 0, time.UTC), SaoPaulo,
			"2026-09-25T03:00:00Z", "2026-09-26T03:00:00Z"},
		{"meia-noite local exata", time.Date(2026, 9, 26, 3, 0, 0, 0, time.UTC), SaoPaulo,
			"2026-09-26T03:00:00Z", "2026-09-27T03:00:00Z"},
		{"virada de ano", time.Date(2027, 1, 1, 2, 59, 0, 0, time.UTC), SaoPaulo,
			"2026-12-31T03:00:00Z", "2027-01-01T03:00:00Z"},
		{"outro fuso (Manaus, UTC-4)", time.Date(2026, 9, 25, 15, 0, 0, 0, time.UTC), manaus,
			"2026-09-25T04:00:00Z", "2026-09-26T04:00:00Z"},
		{"início do horário de verão de 2018: sem meia-noite, dia com 23 h", time.Date(2018, 11, 4, 12, 0, 0, 0, time.UTC), SaoPaulo,
			"2018-11-04T03:00:00Z", "2018-11-05T02:00:00Z"},
		{"véspera do horário de verão termina na virada", time.Date(2018, 11, 3, 12, 0, 0, 0, time.UTC), SaoPaulo,
			"2018-11-03T03:00:00Z", "2018-11-04T03:00:00Z"},
		{"fim do horário de verão de 2019: dia com 25 h", time.Date(2019, 2, 16, 12, 0, 0, 0, time.UTC), SaoPaulo,
			"2019-02-16T02:00:00Z", "2019-02-17T03:00:00Z"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			start, end := Day(tt.at, tt.loc)
			assert.Equal(t, tt.wantStart, start.Format(time.RFC3339))
			assert.Equal(t, tt.wantEnd, end.Format(time.RFC3339))
			assert.Equal(t, time.UTC, start.Location())
			assert.Equal(t, time.UTC, end.Location())
		})
	}
}

func TestMonth(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name      string
		at        time.Time
		wantStart string
		wantEnd   string
	}{
		{"meio do mês", time.Date(2026, 9, 15, 12, 0, 0, 0, time.UTC), "2026-09-01T03:00:00Z", "2026-10-01T03:00:00Z"},
		{"02:00 UTC do dia 1 ainda é o mês anterior", time.Date(2026, 10, 1, 2, 0, 0, 0, time.UTC), "2026-09-01T03:00:00Z", "2026-10-01T03:00:00Z"},
		{"dezembro vira janeiro", time.Date(2026, 12, 31, 12, 0, 0, 0, time.UTC), "2026-12-01T03:00:00Z", "2027-01-01T03:00:00Z"},
		{"fevereiro bissexto", time.Date(2028, 2, 29, 12, 0, 0, 0, time.UTC), "2028-02-01T03:00:00Z", "2028-03-01T03:00:00Z"},
		{"mês do início do horário de verão de 2018", time.Date(2018, 11, 20, 12, 0, 0, 0, time.UTC), "2018-11-01T03:00:00Z", "2018-12-01T02:00:00Z"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			start, end := Month(tt.at, SaoPaulo)
			assert.Equal(t, tt.wantStart, start.Format(time.RFC3339))
			assert.Equal(t, tt.wantEnd, end.Format(time.RFC3339))
			assert.Equal(t, time.UTC, start.Location())
		})
	}
}

func TestMustLoadPanics(t *testing.T) {
	t.Parallel()
	assert.Panics(t, func() { mustLoad("America/Nao_Existe") })
}
