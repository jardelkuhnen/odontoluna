// Package quotes é o orçamento: proposta de tratamento de um paciente, com
// itens do catálogo, desconto e um ciclo de decisão (rascunho, apresentado,
// aceito ou recusado).
package quotes

import (
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/jardelkuhnen/odontoluna/api/internal/platform/br"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/httpx"
)

type Status string

const (
	StatusDraft     Status = "draft"
	StatusPresented Status = "presented"
	StatusAccepted  Status = "accepted"
	StatusRejected  Status = "rejected"
)

func (s Status) valid() bool {
	return slices.Contains([]Status{StatusDraft, StatusPresented, StatusAccepted, StatusRejected}, s)
}

// Quote é o orçamento. Items vem preenchido só em Get, Create e Update; a
// lista devolve os orçamentos sem itens.
type Quote struct {
	ID            uuid.UUID
	ClinicID      uuid.UUID
	Number        int32
	PatientID     uuid.UUID
	PatientName   string
	DentistID     uuid.UUID
	DentistName   *string // nil se o dentista não é mais da clínica
	Status        Status
	SubtotalCents br.Cents
	DiscountCents br.Cents
	TotalCents    br.Cents
	ValidUntil    *time.Time
	Notes         *string
	PresentedAt   *time.Time
	DecidedAt     *time.Time
	// PlanID é o plano de tratamento de onde o orçamento foi gerado; nil se
	// foi criado à mão.
	PlanID *uuid.UUID
	// RejectionReason só existe em orçamento recusado.
	RejectionReason *string
	CreatedAt       time.Time
	UpdatedAt       time.Time
	Items           []Item
}

// Item é uma linha do orçamento. UnitPriceCents é o preço do catálogo no
// momento em que o item foi gravado.
type Item struct {
	ID          uuid.UUID
	ProcedureID uuid.UUID
	// PlanItemID é o item do plano que originou a linha, se houver.
	PlanItemID *uuid.UUID
	// Informational é a linha que só informa (manutenção por visita): não
	// entra no subtotal.
	Informational  bool
	Description    string
	Tooth          *string // FDI
	Quantity       int32
	UnitPriceCents br.Cents
	DiscountCents  br.Cents
	TotalCents     br.Cents
	Position       int32
}

// Data são os campos editáveis do orçamento. Subtotal e total nunca vêm do
// cliente: o service os calcula.
type Data struct {
	PatientID     uuid.UUID
	DentistID     uuid.UUID
	ValidUntil    *time.Time
	Notes         *string
	DiscountCents br.Cents
	Items         []ItemData
}

// ItemData é o item como o cliente o envia. Description vazia usa o nome do
// procedimento; o preço vem do catálogo.
type ItemData struct {
	ProcedureID   uuid.UUID
	Description   *string
	Tooth         *string
	Quantity      int32
	DiscountCents br.Cents
}

// ListFilter: Status e PatientID nil não filtram.
type ListFilter struct {
	PatientID *uuid.UUID
	Status    *Status
	Page      httpx.Pagination
}

var (
	ErrQuoteNotFound     = httpx.NotFound("Orçamento não encontrado")
	ErrNotEditable       = httpx.Conflict("Só é possível editar orçamento em rascunho")
	ErrInvalidTransition = httpx.Conflict("Esta ação não é permitida no estado atual do orçamento")
	ErrPlanManaged       = httpx.Conflict("Este orçamento é gerado pelo plano de tratamento; edite o plano")
	ErrEmptyQuote        = httpx.Unprocessable("empty_quote", "Adicione ao menos um item antes de apresentar o orçamento")
)

// Action é uma mudança de estado pedida pelo usuário.
type Action string

const (
	ActionPresent Action = "present"
	ActionAccept  Action = "accept"
	ActionReject  Action = "reject"
	ActionReopen  Action = "reopen"
)

// transitions: de quais estados cada ação parte e aonde chega. Orçamento
// aceito não sai do estado: é imutável.
var transitions = map[Action]struct {
	from []Status
	to   Status
}{
	ActionPresent: {[]Status{StatusDraft}, StatusPresented},
	ActionAccept:  {[]Status{StatusPresented}, StatusAccepted},
	ActionReject:  {[]Status{StatusPresented}, StatusRejected},
	ActionReopen:  {[]Status{StatusPresented, StatusRejected}, StatusDraft},
}

// maxReasonLength é o tamanho máximo do motivo da recusa, em caracteres.
const maxReasonLength = 500

// decision são os campos do orçamento que uma ação muda.
type decision struct {
	Status          Status
	PresentedAt     *time.Time
	DecidedAt       *time.Time
	RejectionReason *string
}

// decide aplica a ação ao orçamento no estado atual. reason só vale para
// ActionReject, onde é obrigatório (sem espaços das pontas, até
// maxReasonLength caracteres). Reabrir apaga as datas e o motivo.
func decide(cur decision, a Action, reason string, now time.Time) (decision, error) {
	t, ok := transitions[a]
	if !ok || !slices.Contains(t.from, cur.Status) {
		return decision{}, ErrInvalidTransition
	}
	next := decision{Status: t.to}
	switch a {
	case ActionPresent:
		next.PresentedAt = &now
	case ActionAccept:
		next.PresentedAt, next.DecidedAt = cur.PresentedAt, &now
	case ActionReject:
		reason = strings.TrimSpace(reason)
		if reason == "" {
			return decision{}, httpx.ValidationError(map[string]string{"reason": "Campo obrigatório"})
		}
		if utf8.RuneCountInString(reason) > maxReasonLength {
			return decision{}, httpx.ValidationError(map[string]string{"reason": fmt.Sprintf("Deve ter no máximo %d caracteres", maxReasonLength)})
		}
		next.PresentedAt, next.DecidedAt, next.RejectionReason = cur.PresentedAt, &now, &reason
	}
	return next, nil
}

// totals devolve o subtotal (soma dos itens, sem as linhas informativas) e o total (subtotal menos o
// desconto do orçamento). Desconto acima do subtotal é erro de validação.
func totals(items []Item, discount br.Cents) (subtotal, total br.Cents, err error) {
	for _, it := range items {
		if !it.Informational {
			subtotal += it.TotalCents
		}
	}
	if discount > subtotal {
		return 0, 0, httpx.ValidationError(map[string]string{"discount_cents": "Não pode ser maior que o subtotal"})
	}
	return subtotal, subtotal - discount, nil
}

// lineTotal é quantidade × preço unitário menos o desconto do item, que não
// passa do valor bruto da linha.
func lineTotal(quantity int32, unitPrice, discount br.Cents) (br.Cents, bool) {
	gross := br.Cents(quantity) * unitPrice
	if discount > gross {
		return 0, false
	}
	return gross - discount, true
}

// ValidTooth confere um dente na notação FDI: quadrantes 1–4 (permanentes,
// dentes 1–8) e 5–8 (decíduos, dentes 1–5).
func ValidTooth(s string) bool {
	if len(s) != 2 {
		return false
	}
	q, n := s[0], s[1]
	switch {
	case q >= '1' && q <= '4':
		return n >= '1' && n <= '8'
	case q >= '5' && q <= '8':
		return n >= '1' && n <= '5'
	}
	return false
}

// Clean tira espaços das pontas; texto vazio vira nil.
func Clean(s *string) *string {
	if s == nil {
		return nil
	}
	v := strings.TrimSpace(*s)
	if v == "" {
		return nil
	}
	return &v
}
