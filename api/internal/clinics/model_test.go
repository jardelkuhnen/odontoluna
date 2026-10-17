package clinics

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jardelkuhnen/odontoluna/api/internal/platform/httpx"
)

func ptr[T any](v T) *T { return &v }

func TestNormalize(t *testing.T) {
	t.Parallel()
	in := Data{
		LegalName:      ptr("  Clínica Sorriso Ltda  "),
		TradeName:      "  Clínica Sorriso ",
		DocumentType:   DocumentCNPJ,
		Document:       "11.222.333/0001-81",
		CROResponsible: ptr(" CRO-SP 12345 "),
		Email:          ptr(" Contato@Sorriso.COM "),
		Phone:          ptr("(11) 3456-7890"),
		ZipCode:        ptr("01310-100"),
		Street:         ptr(" Av. Paulista "),
		Number:         ptr("1000"),
		Complement:     ptr("   "),
		District:       ptr("Bela Vista"),
		City:           ptr("São Paulo"),
		State:          ptr("sp"),
		Timezone:       "America/Sao_Paulo",
	}

	got, err := normalize(in)

	require.NoError(t, err)
	assert.Equal(t, Data{
		LegalName:      ptr("Clínica Sorriso Ltda"),
		TradeName:      "Clínica Sorriso",
		DocumentType:   DocumentCNPJ,
		Document:       "11222333000181",
		CROResponsible: ptr("CRO-SP 12345"),
		Email:          ptr("contato@sorriso.com"),
		Phone:          ptr("551134567890"),
		ZipCode:        ptr("01310100"),
		Street:         ptr("Av. Paulista"),
		Number:         ptr("1000"),
		Complement:     nil,
		District:       ptr("Bela Vista"),
		City:           ptr("São Paulo"),
		State:          ptr("SP"),
		Timezone:       "America/Sao_Paulo",
	}, got)
}

func TestNormalizeOptionalNil(t *testing.T) {
	t.Parallel()
	got, err := normalize(Data{TradeName: "X", DocumentType: DocumentCPF, Document: "52998224725", Timezone: "America/Manaus"})
	require.NoError(t, err)
	assert.Equal(t, Data{TradeName: "X", DocumentType: DocumentCPF, Document: "52998224725", Timezone: "America/Manaus"}, got)
}

// Campo opcional vazio ou só com espaços é ausência: vira nil antes da
// validação de formato, em vez de erro.
func TestNormalizeBlankOptional(t *testing.T) {
	t.Parallel()
	for _, blank := range []string{"", "   "} {
		got, err := normalize(Data{
			TradeName: "X", DocumentType: DocumentCNPJ, Document: "11222333000181", Timezone: "America/Sao_Paulo",
			Email: ptr(blank), Phone: ptr(blank), ZipCode: ptr(blank), State: ptr(blank),
		})
		require.NoError(t, err, "%q", blank)
		assert.Equal(t, Data{TradeName: "X", DocumentType: DocumentCNPJ, Document: "11222333000181", Timezone: "America/Sao_Paulo"}, got)
	}
}

func TestNormalizeErrors(t *testing.T) {
	t.Parallel()
	valid := Data{TradeName: "X", DocumentType: DocumentCNPJ, Document: "11222333000181", Timezone: "America/Sao_Paulo"}
	tests := []struct {
		name   string
		change func(*Data)
		want   map[string]string
	}{
		{"nome fantasia em branco", func(d *Data) { d.TradeName = "   " }, map[string]string{"trade_name": "Campo obrigatório"}},
		{"CNPJ inválido", func(d *Data) { d.Document = "11.222.333/0001-82" }, map[string]string{"document": "CNPJ inválido"}},
		{"CPF no lugar de CNPJ", func(d *Data) { d.Document = "529.982.247-25" }, map[string]string{"document": "CNPJ inválido"}},
		{"CPF inválido", func(d *Data) { d.DocumentType, d.Document = DocumentCPF, "529.982.247-26" }, map[string]string{"document": "CPF inválido"}},
		{"CNPJ no lugar de CPF", func(d *Data) { d.DocumentType = DocumentCPF }, map[string]string{"document": "CPF inválido"}},
		{"fuso fora do Brasil", func(d *Data) { d.Timezone = "Europe/Madrid" }, map[string]string{"timezone": "Fuso horário inválido"}},
		{"fuso vazio", func(d *Data) { d.Timezone = "" }, map[string]string{"timezone": "Fuso horário inválido"}},
		{"tipo de documento desconhecido", func(d *Data) { d.DocumentType = "rg" }, map[string]string{"document_type": "Opção inválida"}},
		{"telefone inválido", func(d *Data) { d.Phone = ptr("(00) 1234-5678") }, map[string]string{"phone": "Telefone inválido"}},
		{"CEP inválido", func(d *Data) { d.ZipCode = ptr("1234-567") }, map[string]string{"zip_code": "CEP inválido"}},
		{"UF inválida", func(d *Data) { d.State = ptr("XX") }, map[string]string{"state": "UF inválida"}},
		{"e-mail inválido", func(d *Data) { d.Email = ptr(" contato ") }, map[string]string{"email": "E-mail inválido"}},
		{"vários campos", func(d *Data) { d.TradeName, d.Document, d.Timezone = "", "1", "UTC" }, map[string]string{
			"trade_name": "Campo obrigatório", "document": "CNPJ inválido", "timezone": "Fuso horário inválido",
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			d := valid
			tt.change(&d)
			got, err := normalize(d)
			assert.Equal(t, Data{}, got)
			assert.Equal(t, httpx.ValidationError(tt.want), err)
		})
	}
}

func TestNormalizeDocument(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name      string
		docType   DocumentType
		doc       string
		want      string
		wantField string
		wantMsg   string
	}{
		{"CNPJ com máscara", DocumentCNPJ, "11.222.333/0001-81", "11222333000181", "", ""},
		{"CNPJ alfanumérico", DocumentCNPJ, "12.abc.345/01de-35", "12ABC34501DE35", "", ""},
		{"CNPJ inválido", DocumentCNPJ, "11222333000180", "", "document", "CNPJ inválido"},
		{"CPF com máscara", DocumentCPF, "529.982.247-25", "52998224725", "", ""},
		{"CPF repetido", DocumentCPF, "111.111.111-11", "", "document", "CPF inválido"},
		{"tipo vazio", "", "11222333000181", "", "document_type", "Opção inválida"},
		{"tipo desconhecido", "rg", "52998224725", "", "document_type", "Opção inválida"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, field, msg := normalizeDocument(tt.docType, tt.doc)
			assert.Equal(t, tt.want, got)
			assert.Equal(t, tt.wantField, field)
			assert.Equal(t, tt.wantMsg, msg)
		})
	}
}

func TestTimezonesLoad(t *testing.T) {
	t.Parallel()
	for _, tz := range timezones {
		_, err := time.LoadLocation(tz)
		assert.NoError(t, err, tz)
	}
}

func TestNormalizeEmail(t *testing.T) {
	t.Parallel()
	tests := []struct {
		in, want string
		ok       bool
	}{
		{"Contato@Sorriso.COM", "contato@sorriso.com", true},
		{"a@b.co", "a@b.co", true},
		{"contato", "contato", false},
		{"contato@", "contato@", false},
		{"@sorriso.com", "@sorriso.com", false},
	}
	for _, tt := range tests {
		got, ok := normalizeEmail(tt.in)
		assert.Equal(t, tt.want, got, tt.in)
		assert.Equal(t, tt.ok, ok, tt.in)
	}
}
