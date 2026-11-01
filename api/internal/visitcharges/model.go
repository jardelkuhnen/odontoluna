// Package visitcharges é a cobrança do que se faz numa consulta: a visita de
// manutenção de um plano e o procedimento de consulta avulsa. Nasce quando a
// consulta é concluída, com o preço vigente no dia congelado, e é paga pelo
// livro de payments. Desconto pontual (cortesia) exige motivo.
package visitcharges

import (
	"fmt"
	"math"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/jardelkuhnen/odontoluna/api/internal/platform/br"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/httpx"
)

type Status string

// Espelham o check de visit_charges.status.
const (
	StatusOpen      Status = "open"
	StatusPaid      Status = "paid"
	StatusCourtesy  Status = "courtesy"
	StatusCancelled Status = "cancelled"
)

// Kind é a origem da cobrança.
type Kind string

// Espelham o check de visit_charges.kind.
const (
	// KindMaintenance é a sessão de manutenção de um plano (plano, item e sessão).
	KindMaintenance Kind = "maintenance"
	// KindProcedure é o procedimento registrado numa consulta avulsa.
	KindProcedure Kind = "procedure"
)

func (s Status) valid() bool {
	switch s {
	case StatusOpen, StatusPaid, StatusCourtesy, StatusCancelled:
		return true
	}
	return false
}

// Charge é a cobrança de uma visita, com a posição financeira calculada.
// DueCents é o que ainda falta receber: zero na cortesia e na cancelada.
type Charge struct {
	ID          uuid.UUID
	ClinicID    uuid.UUID
	PatientID   uuid.UUID
	PatientName string
	Kind        Kind
	// PlanID e ItemID só existem na manutenção.
	PlanID         *uuid.UUID
	ItemID         *uuid.UUID
	ProcedureID    uuid.UUID
	ProcedureName  string
	SessionID      *uuid.UUID
	AppointmentID  uuid.UUID
	AmountCents    br.Cents
	DiscountCents  br.Cents
	DiscountReason *string
	ChargeDate     time.Time
	Status         Status
	CancelledAt    *time.Time
	CancelReason   *string
	PaidCents      br.Cents
	RefundedCents  br.Cents
	DueCents       br.Cents
	CreatedAt      time.Time
}

// NewCharge é a cobrança a criar; o valor é o preço vigente em ChargeDate.
// Plano, item e sessão são da manutenção; a avulsa os deixa nulos.
type NewCharge struct {
	Kind                      Kind
	PatientID, AppointmentID  uuid.UUID
	ProcedureID               uuid.UUID
	PlanID, ItemID, SessionID *uuid.UUID
	AmountCents               br.Cents
	ChargeDate                time.Time
}

// lineAmount é o valor de uma linha de procedimento: preço do catálogo vezes
// a quantidade, arredondado ao centavo.
func lineAmount(priceCents int64, quantity float64) br.Cents {
	return br.Cents(math.Round(float64(priceCents) * quantity))
}

// ListFilter filtra a listagem; campos nulos não filtram.
type ListFilter struct {
	PatientID *uuid.UUID
	PlanID    *uuid.UUID
	Status    *Status
}

var (
	ErrChargeNotFound  = httpx.NotFound("Cobrança não encontrada")
	ErrChargeCancelled = httpx.Unprocessable("charge_cancelled", "A cobrança está cancelada")
	ErrChargePaid      = httpx.Conflict("A cobrança tem pagamento; estorne o pagamento antes")
	ErrDiscountAbove   = httpx.Unprocessable("discount_exceeds_amount", "O desconto é maior que o valor da cobrança")
	ErrDiscountPaid    = httpx.Unprocessable("discount_below_paid", "O desconto deixaria a cobrança paga a mais; estorne antes")
)

// netPaid é o que a cobrança recebeu: pagamentos menos estornos.
func netPaid(paid, refunded br.Cents) br.Cents { return paid - refunded }

// dueCents é o que falta receber: valor menos desconto menos o recebido.
// Cortesia e cancelada não têm nada a receber.
func dueCents(s Status, amount, discount, paid, refunded br.Cents) br.Cents {
	if s == StatusCourtesy || s == StatusCancelled {
		return 0
	}
	return amount - discount - netPaid(paid, refunded)
}

// settledStatus é o status de uma cobrança ativa: cortesia com 100% de
// desconto, paga quando o recebido cobre o valor com desconto, senão aberta.
func settledStatus(amount, discount, paid, refunded br.Cents) Status {
	switch {
	case discount >= amount:
		return StatusCourtesy
	case netPaid(paid, refunded) >= amount-discount:
		return StatusPaid
	}
	return StatusOpen
}

// checkDiscount confere o desconto: não passa do valor e não deixa o
// recebido acima do que passa a ser devido.
func checkDiscount(amount, discount, paid, refunded br.Cents) error {
	if discount > amount {
		return ErrDiscountAbove
	}
	if netPaid(paid, refunded) > amount-discount {
		return ErrDiscountPaid
	}
	return nil
}

// maxReasonLength é o tamanho máximo do motivo do desconto, em caracteres.
const maxReasonLength = 500

// cleanReason valida o motivo: sem espaços das pontas, não vazio.
func cleanReason(s string) (string, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return "", httpx.ValidationError(map[string]string{"reason": "Campo obrigatório"})
	}
	if utf8.RuneCountInString(s) > maxReasonLength {
		return "", httpx.ValidationError(map[string]string{"reason": fmt.Sprintf("Deve ter no máximo %d caracteres", maxReasonLength)})
	}
	return s, nil
}

// Covered diz por que uma linha da consulta não gera cobrança.
type Covered string

const (
	CoveredByPlan  Covered = "plan"  // sessão de item de plano, coberta pelo orçamento do plano
	CoveredByQuote Covered = "quote" // saldo de item de orçamento avulso aceito
)

// PreviewItem é uma linha do que a conclusão da consulta cobraria: coberta
// (Covered preenchido, valor zero) ou a cobrar pelo preço do catálogo.
type PreviewItem struct {
	ProcedureID   uuid.UUID
	ProcedureName string
	Quantity      float64
	Covered       Covered
	QuoteID       *uuid.UUID
	QuoteNumber   *int32
	AmountCents   br.Cents
}

type previewQuote struct {
	id     uuid.UUID
	number int32
}

// previewCovered devolve it como linha coberta de quantity unidades.
func previewCovered(it PreviewItem, by Covered, q *previewQuote, quantity float64) PreviewItem {
	it.Quantity, it.Covered = quantity, by
	if q != nil {
		it.QuoteID, it.QuoteNumber = &q.id, &q.number
	}
	return it
}
