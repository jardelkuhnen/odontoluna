package payables

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jardelkuhnen/odontoluna/api/internal/platform/httpx"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/storage"
)

func date(y int, m time.Month, d int) time.Time { return time.Date(y, m, d, 0, 0, 0, 0, time.UTC) }

func fieldsOf(t *testing.T, err error) map[string]string {
	t.Helper()
	var he *httpx.Error
	require.ErrorAs(t, err, &he)
	return he.Fields
}

func TestSituation(t *testing.T) {
	t.Parallel()
	today := date(2026, 11, 15)
	tests := []struct {
		name       string
		due        time.Time
		paid       bool
		wantStatus string
		wantDays   int
	}{
		{"venceu ontem", date(2026, 11, 14), false, StatusOverdue, 1},
		{"venceu há 3 dias", date(2026, 11, 12), false, StatusOverdue, 3},
		{"venceu no mês passado", date(2026, 10, 15), false, StatusOverdue, 31},
		{"vence hoje", today, false, StatusDueToday, 0},
		{"vence amanhã", date(2026, 11, 16), false, StatusUpcoming, 1},
		{"vence em 10 dias", date(2026, 11, 25), false, StatusUpcoming, 10},
		{"paga em dia", date(2026, 11, 20), true, StatusPaid, 0},
		{"paga vencida", date(2026, 11, 1), true, StatusPaid, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			status, days := situation(tt.due, tt.paid, today)
			assert.Equal(t, tt.wantStatus, status)
			assert.Equal(t, tt.wantDays, days)
		})
	}
}

func TestNextDueDate(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name       string
		due        time.Time
		recurrence string
		want       time.Time
		wantOK     bool
	}{
		{"sem repetição", date(2026, 11, 5), RecurrenceNone, time.Time{}, false},
		{"repetição desconhecida", date(2026, 11, 5), "daily", time.Time{}, false},
		{"semanal", date(2026, 11, 5), RecurrenceWeekly, date(2026, 11, 12), true},
		{"semanal vira o mês", date(2026, 11, 28), RecurrenceWeekly, date(2026, 12, 5), true},
		{"mensal", date(2026, 11, 5), RecurrenceMonthly, date(2026, 12, 5), true},
		{"mensal vira o ano", date(2026, 12, 10), RecurrenceMonthly, date(2027, 1, 10), true},
		{"mensal 31/01 vai a 28/02", date(2026, 1, 31), RecurrenceMonthly, date(2026, 2, 28), true},
		{"mensal 31/01 em bissexto vai a 29/02", date(2028, 1, 31), RecurrenceMonthly, date(2028, 2, 29), true},
		{"mensal 30/01 vai a 28/02", date(2026, 1, 30), RecurrenceMonthly, date(2026, 2, 28), true},
		{"mensal 29/01 em bissexto vai a 29/02", date(2028, 1, 29), RecurrenceMonthly, date(2028, 2, 29), true},
		{"mensal 31/03 vai a 30/04", date(2026, 3, 31), RecurrenceMonthly, date(2026, 4, 30), true},
		{"mensal dia 1", date(2026, 3, 1), RecurrenceMonthly, date(2026, 4, 1), true},
		{"mensal fim de mês longo", date(2026, 7, 31), RecurrenceMonthly, date(2026, 8, 31), true},
		{"anual", date(2026, 11, 5), RecurrenceYearly, date(2027, 11, 5), true},
		{"anual 29/02 vai a 28/02", date(2028, 2, 29), RecurrenceYearly, date(2029, 2, 28), true},
		{"anual 29/02 até o próximo bissexto", date(2024, 2, 29), RecurrenceYearly, date(2025, 2, 28), true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, ok := nextDueDate(tt.due, tt.recurrence)
			assert.Equal(t, tt.wantOK, ok)
			assert.True(t, tt.want.Equal(got), "want %s, got %s", tt.want, got)
		})
	}
}

func TestToday(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		now  time.Time
		want time.Time
	}{
		{"meio-dia UTC", time.Date(2026, 11, 15, 12, 0, 0, 0, time.UTC), date(2026, 11, 15)},
		{"01h UTC ainda é o dia anterior em São Paulo", time.Date(2026, 11, 15, 1, 0, 0, 0, time.UTC), date(2026, 11, 14)},
		{"03h UTC já é o dia em São Paulo", time.Date(2026, 11, 15, 3, 0, 0, 0, time.UTC), date(2026, 11, 15)},
		{"02h59 UTC ainda é o anterior", time.Date(2026, 11, 15, 2, 59, 0, 0, time.UTC), date(2026, 11, 14)},
		{"virada do ano", time.Date(2027, 1, 1, 2, 0, 0, 0, time.UTC), date(2026, 12, 31)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.want, Today(tt.now))
		})
	}
}

func TestMonthBounds(t *testing.T) {
	t.Parallel()
	start, end := monthBounds(date(2026, 11, 15))
	assert.Equal(t, date(2026, 11, 1), start)
	assert.Equal(t, date(2026, 12, 1), end)
	start, end = monthBounds(date(2026, 12, 31))
	assert.Equal(t, date(2026, 12, 1), start)
	assert.Equal(t, date(2027, 1, 1), end)
}

func TestDueLimit(t *testing.T) {
	t.Parallel()
	today := date(2026, 11, 15)
	tests := []struct {
		name string
		due  string
		want *time.Time
	}{
		{"7 dias", Due7Days, ptr(date(2026, 11, 22))},
		{"30 dias", Due30Days, ptr(date(2026, 12, 15))},
		{"este mês", DueMonth, ptr(date(2026, 11, 30))},
		{"tudo", DueAll, nil},
		{"vazio", "", nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.want, dueLimit(tt.due, today))
		})
	}
	assert.Equal(t, ptr(date(2026, 2, 28)), dueLimit(DueMonth, date(2026, 2, 3)))
}

func ptr[T any](v T) *T { return &v }

func TestNewFilter(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name                string
		status, due, cat, q string
		want                Filter
		wantFields          []string
	}{
		{"padrões", "", "", "", "", Filter{Status: FilterOpen, Due: Due30Days}, nil},
		{"tudo informado", "all", "month", "rent", "  luz ", Filter{Status: FilterAll, Due: DueMonth, Category: "rent", Q: "luz"}, nil},
		{"vencidas", "overdue", "7d", "", "", Filter{Status: FilterOverdue, Due: Due7Days}, nil},
		{"pagas", "paid", "all", "", "", Filter{Status: FilterPaid, Due: DueAll}, nil},
		{"situação inválida", "late", "", "", "", Filter{}, []string{"status"}},
		{"vencimento inválido", "", "90d", "", "", Filter{}, []string{"due"}},
		{"categoria inválida", "", "", "food", "", Filter{}, []string{"category"}},
		{"tudo inválido", "x", "y", "z", "", Filter{}, []string{"status", "due", "category"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := newFilter(tt.status, tt.due, tt.cat, tt.q)
			if tt.wantFields != nil {
				fields := fieldsOf(t, err)
				assert.Len(t, fields, len(tt.wantFields))
				for _, f := range tt.wantFields {
					assert.Contains(t, fields, f)
				}
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func validFields() Fields {
	return Fields{Description: "Aluguel", Category: CategoryRent, AmountCents: 350000, DueDate: date(2026, 11, 5)}
}

func TestFieldsNormalize(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name       string
		mutate     func(*Fields)
		wantField  string
		wantRecurr string
	}{
		{"válido", func(*Fields) {}, "", RecurrenceNone},
		{"repetição mensal", func(f *Fields) { f.Recurrence = RecurrenceMonthly }, "", RecurrenceMonthly},
		{"forma válida", func(f *Fields) { f.Method = MethodPix }, "", RecurrenceNone},
		{"descrição vazia", func(f *Fields) { f.Description = "   " }, "description", ""},
		{"descrição de 200", func(f *Fields) { f.Description = strings.Repeat("é", 200) }, "", RecurrenceNone},
		{"descrição de 201", func(f *Fields) { f.Description = strings.Repeat("é", 201) }, "description", ""},
		{"fornecedor de 200", func(f *Fields) { f.Supplier = strings.Repeat("a", 200) }, "", RecurrenceNone},
		{"fornecedor de 201", func(f *Fields) { f.Supplier = strings.Repeat("a", 201) }, "supplier", ""},
		{"observação de 2000", func(f *Fields) { f.Notes = strings.Repeat("a", 2000) }, "", RecurrenceNone},
		{"observação de 2001", func(f *Fields) { f.Notes = strings.Repeat("a", 2001) }, "notes", ""},
		{"categoria inválida", func(f *Fields) { f.Category = "food" }, "category", ""},
		{"categoria vazia", func(f *Fields) { f.Category = "" }, "category", ""},
		{"valor zero", func(f *Fields) { f.AmountCents = 0 }, "amount_cents", ""},
		{"valor negativo", func(f *Fields) { f.AmountCents = -1 }, "amount_cents", ""},
		{"valor no teto", func(f *Fields) { f.AmountCents = maxAmountCents }, "", RecurrenceNone},
		{"valor acima do teto", func(f *Fields) { f.AmountCents = maxAmountCents + 1 }, "amount_cents", ""},
		{"sem vencimento", func(f *Fields) { f.DueDate = time.Time{} }, "due_date", ""},
		{"forma inválida", func(f *Fields) { f.Method = "cheque" }, "method", ""},
		{"repetição inválida", func(f *Fields) { f.Recurrence = "daily" }, "recurrence", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := validFields()
			tt.mutate(&f)
			got, err := f.normalize()
			if tt.wantField != "" {
				assert.Contains(t, fieldsOf(t, err), tt.wantField)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.wantRecurr, got.Recurrence)
		})
	}
}

func TestFieldsNormalizeTrims(t *testing.T) {
	t.Parallel()
	f := validFields()
	f.Description, f.Supplier, f.Notes = "  Aluguel ", " Imobiliária ", " pago por PIX "
	got, err := f.normalize()
	require.NoError(t, err)
	assert.Equal(t, "Aluguel", got.Description)
	assert.Equal(t, "Imobiliária", got.Supplier)
	assert.Equal(t, "pago por PIX", got.Notes)
}

func TestPatchApply(t *testing.T) {
	t.Parallel()
	base := Fields{
		Description: "Aluguel", Supplier: "Imob", Category: CategoryRent, AmountCents: 100,
		DueDate: date(2026, 11, 5), Method: MethodPix, Recurrence: RecurrenceMonthly, Notes: "obs",
	}
	assert.Equal(t, base, Patch{}.apply(base), "patch vazio não muda nada")

	cents := brCents(250)
	due := date(2026, 12, 1)
	got := Patch{
		Description: ptr("Luz"), Supplier: ptr(""), Category: ptr(CategoryUtilities), AmountCents: &cents,
		DueDate: &due, Method: ptr(""), Recurrence: ptr(RecurrenceNone), Notes: ptr(""),
	}.apply(base)
	assert.Equal(t, Fields{
		Description: "Luz", Category: CategoryUtilities, AmountCents: 250, DueDate: due, Recurrence: RecurrenceNone,
	}, got)
}

func TestDetectContentType(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		head   []byte
		want   string
		wantOK bool
	}{
		{"pdf", []byte("%PDF-1.7\n"), TypePDF, true},
		{"jpeg", []byte{0xFF, 0xD8, 0xFF, 0xE0}, TypeJPEG, true},
		{"png", []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1A, '\n', 0}, TypePNG, true},
		{"heic", append([]byte{0, 0, 0, 24}, []byte("ftypheic")...), TypeHEIC, true},
		{"mif1", append([]byte{0, 0, 0, 24}, []byte("ftypmif1")...), TypeHEIC, true},
		{"ftyp de mp4", append([]byte{0, 0, 0, 24}, []byte("ftypisom")...), "", false},
		{"ftyp curto", append([]byte{0, 0, 0, 24}, []byte("ftyphei")...), "", false},
		{"texto", []byte("hello world!"), "", false},
		{"vazio", nil, "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, ok := detectContentType(tt.head)
			assert.Equal(t, tt.wantOK, ok)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestValidateObject(t *testing.T) {
	t.Parallel()
	pdf := Attachment{ContentType: TypePDF, SizeBytes: 100}
	head := []byte("%PDF-1.7\n")
	tests := []struct {
		name    string
		a       Attachment
		obj     storage.Object
		wantErr bool
	}{
		{"confere", pdf, storage.Object{Size: 100, Head: head}, false},
		{"tamanho diferente", pdf, storage.Object{Size: 101, Head: head}, true},
		{"tipo diferente", pdf, storage.Object{Size: 100, Head: []byte{0xFF, 0xD8, 0xFF}}, true},
		{"conteúdo desconhecido", pdf, storage.Object{Size: 100, Head: []byte("zzzzzzzzzzzz")}, true},
		{"no limite", Attachment{ContentType: TypePDF, SizeBytes: MaxAttachmentBytes}, storage.Object{Size: MaxAttachmentBytes, Head: head}, false},
		{"acima do limite", Attachment{ContentType: TypePDF, SizeBytes: MaxAttachmentBytes + 1}, storage.Object{Size: MaxAttachmentBytes + 1, Head: head}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			err := validateObject(tt.a, tt.obj)
			if tt.wantErr {
				assert.ErrorIs(t, err, errInvalidFile)
				return
			}
			assert.NoError(t, err)
		})
	}
}

func TestValidateUpload(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name        string
		contentType string
		size        int64
		wantFields  []string
	}{
		{"pdf", TypePDF, 1, nil},
		{"jpeg", TypeJPEG, 1000, nil},
		{"png no limite", TypePNG, MaxAttachmentBytes, nil},
		{"heic", TypeHEIC, 1000, nil},
		{"tipo inválido", "text/plain", 10, []string{"content_type"}},
		{"tamanho zero", TypePDF, 0, []string{"size_bytes"}},
		{"tamanho negativo", TypePDF, -1, []string{"size_bytes"}},
		{"acima do limite", TypePDF, MaxAttachmentBytes + 1, []string{"size_bytes"}},
		{"tudo inválido", "x", 0, []string{"content_type", "size_bytes"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			err := validateUpload(tt.contentType, tt.size)
			if tt.wantFields == nil {
				assert.NoError(t, err)
				return
			}
			fields := fieldsOf(t, err)
			assert.Len(t, fields, len(tt.wantFields))
			for _, f := range tt.wantFields {
				assert.Contains(t, fields, f)
			}
		})
	}
}

func TestCleanName(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		in      string
		want    string
		wantErr bool
	}{
		{"simples", "boleto.pdf", "boleto.pdf", false},
		{"apara", "  boleto.pdf ", "boleto.pdf", false},
		{"remove diretório", "../../etc/passwd", "passwd", false},
		{"remove diretório do Windows", `C:\docs\nota.pdf`, "nota.pdf", false},
		{"remove controle", "no\x00ta\n.pdf", "nota.pdf", false},
		{"vazio", "   ", "", true},
		{"ponto", ".", "", true},
		{"só barra", "/", "", true},
		{"só controle", "\x00\x01", "", true},
		{"200 caracteres", strings.Repeat("é", 200), strings.Repeat("é", 200), false},
		{"201 caracteres", strings.Repeat("é", 201), "", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := cleanName(tt.in)
			if tt.wantErr {
				assert.Contains(t, fieldsOf(t, err), "name")
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestParseDisposition(t *testing.T) {
	t.Parallel()
	tests := []struct {
		in         string
		wantInline bool
		wantOK     bool
	}{
		{"", false, true}, {"attachment", false, true}, {"inline", true, true}, {"other", false, false},
	}
	for _, tt := range tests {
		inline, ok := parseDisposition(tt.in)
		assert.Equal(t, tt.wantInline, inline, tt.in)
		assert.Equal(t, tt.wantOK, ok, tt.in)
	}
}

func TestObjectKey(t *testing.T) {
	t.Parallel()
	clinic, id := newUUID(1), newUUID(2)
	key := objectKey(clinic, id)
	assert.Equal(t, clinic.String()+"/payables/"+id.String(), key)
	assert.False(t, bytes.Contains([]byte(key), []byte("..")))
}
