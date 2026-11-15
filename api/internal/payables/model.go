// Package payables são as contas a pagar da clínica (aluguel, folha,
// laboratório...): vencimento, situação, repetição, baixa e anexo. Não
// depende de nenhum outro domínio de negócio.
package payables

import (
	"bytes"
	"path"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/jardelkuhnen/odontoluna/api/internal/platform/br"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/httpx"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/storage"
)

// Categoria da conta (check de payables.category).
const (
	CategoryRent      = "rent"
	CategoryPayroll   = "payroll"
	CategoryTaxes     = "taxes"
	CategoryMaterials = "materials"
	CategoryLab       = "lab"
	CategoryUtilities = "utilities"
	CategoryOther     = "other"
)

// Repetição da conta (check de payables.recurrence).
const (
	RecurrenceNone    = "none"
	RecurrenceWeekly  = "weekly"
	RecurrenceMonthly = "monthly"
	RecurrenceYearly  = "yearly"
)

// Forma de pagamento prevista (check de payables.method); as mesmas de
// payments, sem importar aquele domínio.
const (
	MethodPix          = "pix"
	MethodCash         = "cash"
	MethodDebitCard    = "debit_card"
	MethodCreditCard   = "credit_card"
	MethodBoleto       = "boleto"
	MethodBankTransfer = "bank_transfer"
)

// Situação da conta em relação a hoje.
const (
	StatusOverdue  = "overdue"   // vencimento antes de hoje, em aberto
	StatusDueToday = "due_today" // vence hoje, em aberto
	StatusUpcoming = "upcoming"  // vence depois de hoje, em aberto
	StatusPaid     = "paid"
)

// Filtro de situação da lista (?status=).
const (
	FilterOpen    = "open"
	FilterOverdue = "overdue"
	FilterPaid    = "paid"
	FilterAll     = "all"
)

// Filtro de vencimento da lista (?due=): limita as contas a vencer.
const (
	Due7Days  = "7d"
	Due30Days = "30d"
	DueMonth  = "month"
	DueAll    = "all"
)

var (
	categories  = []string{CategoryRent, CategoryPayroll, CategoryTaxes, CategoryMaterials, CategoryLab, CategoryUtilities, CategoryOther}
	recurrences = []string{RecurrenceNone, RecurrenceWeekly, RecurrenceMonthly, RecurrenceYearly}
	methods     = []string{MethodPix, MethodCash, MethodDebitCard, MethodCreditCard, MethodBoleto, MethodBankTransfer}
)

// Tipos de anexo aceitos, conferidos pelo conteúdo (magic bytes). Mesmos
// tipos e limite dos documentos do paciente.
const (
	TypePDF  = "application/pdf"
	TypeJPEG = "image/jpeg"
	TypePNG  = "image/png"
	TypeHEIC = "image/heic"
)

const (
	// MaxAttachmentBytes é o limite do anexo.
	MaxAttachmentBytes int64 = 15 << 20
	// URLTTL é a validade das URLs de envio e de download do anexo.
	URLTTL = 5 * time.Minute

	maxTextLength  = 200
	maxNotesLength = 2000
	// maxAmountCents é o teto do valor (R$ 1 bilhão), o mesmo dos pagamentos.
	maxAmountCents = 100_000_000_000
	// sniffLen cobre o maior prefixo que detectContentType lê.
	sniffLen = 12
)

var (
	ErrPayableNotFound = httpx.NotFound("Conta a pagar não encontrada")
	// ErrNotOpen: alterar e arquivar só valem para conta em aberto.
	ErrNotOpen = httpx.Conflict("Só é possível alterar ou arquivar uma conta em aberto")
	// ErrAlreadyPaid e ErrNotPaid guardam a baixa e o desfazer contra clique duplo.
	ErrAlreadyPaid = httpx.Conflict("A conta já está paga")
	ErrNotPaid     = httpx.Conflict("A conta não está paga")
	// ErrAttachmentNotFound: a conta não tem anexo conferido.
	ErrAttachmentNotFound = httpx.NotFound("A conta não tem anexo")
	// errNotUploaded: a confirmação chegou antes do arquivo.
	errNotUploaded = httpx.Conflict("O arquivo ainda não foi enviado")
	errInvalidFile = httpx.Unprocessable("invalid_file", "O arquivo não corresponde ao tipo ou ao tamanho informado")
)

// Payable é uma conta a pagar. Datas sem hora ficam à meia-noite UTC.
type Payable struct {
	ID          uuid.UUID
	ClinicID    uuid.UUID
	Description string
	// Supplier, Method e Notes são vazios quando não informados.
	Supplier    string
	Category    string
	AmountCents br.Cents
	DueDate     time.Time
	Method      string
	Recurrence  string
	Notes       string
	// Attachment é o anexo; nil sem anexo.
	Attachment *Attachment
	// PaidAt é nulo enquanto a conta está em aberto.
	PaidAt     *time.Time
	PaidBy     *uuid.UUID
	CreatedBy  uuid.UUID
	PreviousID *uuid.UUID
	CreatedAt  time.Time
	UpdatedAt  time.Time
	// Status e Days são a situação em relação a hoje (preenchidos pelo
	// service): Days é o atraso ou o prazo em dias, 0 na conta paga.
	Status string
	Days   int
}

// Attachment é o anexo de uma conta. Confirmed é falso enquanto o arquivo
// enviado não foi conferido; só o anexo confirmado é visível e baixável.
type Attachment struct {
	Name        string
	ContentType string
	SizeBytes   int64
	Confirmed   bool
}

// Open diz se a conta está em aberto.
func (p Payable) Open() bool { return p.PaidAt == nil }

// Fields são os dados que o usuário informa ao criar ou alterar uma conta.
type Fields struct {
	Description string
	Supplier    string
	Category    string
	AmountCents br.Cents
	DueDate     time.Time
	Method      string
	Recurrence  string
	Notes       string
}

// normalize apara os textos e confere os campos; devolve os campos limpos.
func (f Fields) normalize() (Fields, error) {
	f.Description = strings.TrimSpace(f.Description)
	f.Supplier = strings.TrimSpace(f.Supplier)
	f.Notes = strings.TrimSpace(f.Notes)
	if f.Recurrence == "" {
		f.Recurrence = RecurrenceNone
	}
	fields := map[string]string{}
	switch n := utf8.RuneCountInString(f.Description); {
	case n == 0:
		fields["description"] = "Campo obrigatório"
	case n > maxTextLength:
		fields["description"] = "Deve ter no máximo 200 caracteres"
	}
	if utf8.RuneCountInString(f.Supplier) > maxTextLength {
		fields["supplier"] = "Deve ter no máximo 200 caracteres"
	}
	if utf8.RuneCountInString(f.Notes) > maxNotesLength {
		fields["notes"] = "Deve ter no máximo 2000 caracteres"
	}
	if !contains(categories, f.Category) {
		fields["category"] = "Categoria inválida"
	}
	if f.AmountCents <= 0 || f.AmountCents > maxAmountCents {
		fields["amount_cents"] = "Informe um valor maior que zero"
	}
	if f.DueDate.IsZero() {
		fields["due_date"] = "Campo obrigatório"
	}
	if f.Method != "" && !contains(methods, f.Method) {
		fields["method"] = "Forma de pagamento inválida"
	}
	if !contains(recurrences, f.Recurrence) {
		fields["recurrence"] = "Repetição inválida"
	}
	if len(fields) > 0 {
		return Fields{}, httpx.ValidationError(fields)
	}
	return f, nil
}

func contains(list []string, v string) bool {
	for _, s := range list {
		if s == v {
			return true
		}
	}
	return false
}

// Filter é o filtro da lista, da exportação e dos totais por grupo.
type Filter struct {
	Status   string
	Due      string
	Category string
	Q        string
}

// newFilter aplica os padrões (em aberto, próximos 30 dias) e confere os
// valores.
func newFilter(status, due, category, q string) (Filter, error) {
	f := Filter{Status: status, Due: due, Category: category, Q: strings.TrimSpace(q)}
	if f.Status == "" {
		f.Status = FilterOpen
	}
	if f.Due == "" {
		f.Due = Due30Days
	}
	fields := map[string]string{}
	if !contains([]string{FilterOpen, FilterOverdue, FilterPaid, FilterAll}, f.Status) {
		fields["status"] = "Situação inválida"
	}
	if !contains([]string{Due7Days, Due30Days, DueMonth, DueAll}, f.Due) {
		fields["due"] = "Vencimento inválido"
	}
	if f.Category != "" && !contains(categories, f.Category) {
		fields["category"] = "Categoria inválida"
	}
	if len(fields) > 0 {
		return Filter{}, httpx.ValidationError(fields)
	}
	return f, nil
}

// Today devolve a data de hoje em America/Sao_Paulo, à meia-noite UTC.
func Today(now time.Time) time.Time {
	y, m, d := now.In(br.SaoPaulo).Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

// monthBounds devolve o primeiro dia do mês de today e o do mês seguinte.
func monthBounds(today time.Time) (start, end time.Time) {
	y, m, _ := today.Date()
	return time.Date(y, m, 1, 0, 0, 0, 0, time.UTC), time.Date(y, m+1, 1, 0, 0, 0, 0, time.UTC)
}

// dueLimit é o último vencimento que o filtro ?due= deixa passar entre as
// contas a vencer; nil não limita.
func dueLimit(due string, today time.Time) *time.Time {
	var limit time.Time
	switch due {
	case Due7Days:
		limit = today.AddDate(0, 0, 7)
	case Due30Days:
		limit = today.AddDate(0, 0, 30)
	case DueMonth:
		_, end := monthBounds(today)
		limit = end.AddDate(0, 0, -1)
	default:
		return nil
	}
	return &limit
}

// situation devolve a situação da conta em relação a today e os dias de
// atraso (conta vencida) ou de prazo (a vencer); 0 na paga e na que vence
// hoje. due e today são datas à meia-noite UTC.
func situation(due time.Time, paid bool, today time.Time) (status string, days int) {
	if paid {
		return StatusPaid, 0
	}
	diff := int(due.Sub(today).Hours() / 24)
	switch {
	case diff < 0:
		return StatusOverdue, -diff
	case diff == 0:
		return StatusDueToday, 0
	}
	return StatusUpcoming, diff
}

// nextDueDate é o vencimento da conta seguinte de uma conta com repetição;
// false para RecurrenceNone. No mensal e no anual o dia é limitado ao último
// dia do mês (31/01 gera 28/02 ou 29/02; 29/02 gera 28/02).
func nextDueDate(due time.Time, recurrence string) (time.Time, bool) {
	switch recurrence {
	case RecurrenceWeekly:
		return due.AddDate(0, 0, 7), true
	case RecurrenceMonthly:
		return addMonthsClamped(due, 1), true
	case RecurrenceYearly:
		return addMonthsClamped(due, 12), true
	}
	return time.Time{}, false
}

func addMonthsClamped(d time.Time, months int) time.Time {
	y, m, day := d.Date()
	first := time.Date(y, m+time.Month(months), 1, 0, 0, 0, 0, time.UTC)
	last := first.AddDate(0, 1, -1).Day()
	return first.AddDate(0, 0, min(day, last)-1)
}

// objectKey é a chave do anexo no bucket: nunca contém o nome original.
func objectKey(clinicID, id uuid.UUID) string {
	return clinicID.String() + "/payables/" + id.String()
}

// detectContentType reconhece PDF, JPEG, PNG e HEIC pelos primeiros bytes.
func detectContentType(head []byte) (string, bool) {
	switch {
	case bytes.HasPrefix(head, []byte("%PDF-")):
		return TypePDF, true
	case bytes.HasPrefix(head, []byte{0xFF, 0xD8, 0xFF}):
		return TypeJPEG, true
	case bytes.HasPrefix(head, []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1A, '\n'}):
		return TypePNG, true
	case len(head) >= 12 && bytes.Equal(head[4:8], []byte("ftyp")):
		switch string(head[8:12]) {
		case "heic", "heix", "heim", "heis", "hevc", "hevx", "mif1", "msf1":
			return TypeHEIC, true
		}
	}
	return "", false
}

// validateObject confere o arquivo enviado com o que foi declarado: tamanho
// exato e tipo pelo conteúdo, não pela extensão nem pelo Content-Type.
func validateObject(a Attachment, obj storage.Object) error {
	if obj.Size != a.SizeBytes || obj.Size > MaxAttachmentBytes {
		return errInvalidFile
	}
	if got, ok := detectContentType(obj.Head); !ok || got != a.ContentType {
		return errInvalidFile
	}
	return nil
}

// validateUpload confere o que o cliente declara antes de emitir a URL.
func validateUpload(contentType string, size int64) error {
	fields := map[string]string{}
	if !contains([]string{TypePDF, TypeJPEG, TypePNG, TypeHEIC}, contentType) {
		fields["content_type"] = "Aceitos: PDF, JPG, PNG e HEIC"
	}
	if size <= 0 || size > MaxAttachmentBytes {
		fields["size_bytes"] = "Deve ter entre 1 byte e 15 MB"
	}
	if len(fields) > 0 {
		return httpx.ValidationError(fields)
	}
	return nil
}

// cleanName deixa só o nome do arquivo: sem diretório, sem caracteres de
// controle e com até maxTextLength caracteres.
func cleanName(name string) (string, error) {
	name = strings.ReplaceAll(name, `\`, "/")
	name = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, path.Base(strings.TrimSpace(name)))
	name = strings.TrimSpace(name)
	if name == "" || name == "." || name == "/" {
		return "", httpx.ValidationError(map[string]string{"name": "Campo obrigatório"})
	}
	if utf8.RuneCountInString(name) > maxTextLength {
		return "", httpx.ValidationError(map[string]string{"name": "Deve ter no máximo 200 caracteres"})
	}
	return name, nil
}
