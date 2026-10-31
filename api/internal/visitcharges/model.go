// Package visitcharges é a cobrança de cada visita de manutenção: nasce
// quando a consulta é concluída, com o preço vigente no dia congelado, e é
// paga pelo livro de payments. Desconto pontual (cortesia) exige motivo.
package visitcharges

import (
	"fmt"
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
	ID             uuid.UUID
	ClinicID       uuid.UUID
	PatientID      uuid.UUID
	PatientName    string
	PlanID         uuid.UUID
	ItemID         uuid.UUID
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
type NewCharge struct {
	PatientID, PlanID, ItemID, SessionID, AppointmentID uuid.UUID
	AmountCents                                         br.Cents
	ChargeDate                                          time.Time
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
