// Package payments é o livro de recebimentos de um orçamento aceito:
// pagamentos, estornos parciais e o saldo devedor. Registros nunca são
// editados nem apagados; corrigir é lançar um estorno.
package payments

import (
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/jardelkuhnen/odontoluna/api/internal/platform/br"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/httpx"
	"github.com/jardelkuhnen/odontoluna/api/internal/visitcharges"
)

type Kind string

const (
	KindPayment Kind = "payment"
	KindRefund  Kind = "refund"
)

type Method string

const (
	MethodPix          Method = "pix"
	MethodCash         Method = "cash"
	MethodDebitCard    Method = "debit_card"
	MethodCreditCard   Method = "credit_card"
	MethodBoleto       Method = "boleto"
	MethodBankTransfer Method = "bank_transfer"
)

// Payment é um lançamento do livro: pagamento ou estorno. RefundOfID, Reason
// só existem no estorno; Installments só no pagamento em crédito.
type Payment struct {
	ID            uuid.UUID
	ClinicID      uuid.UUID
	PatientID     uuid.UUID
	QuoteID       *uuid.UUID // orçamento ou cobrança de visita: exatamente um
	VisitChargeID *uuid.UUID
	Kind          Kind
	Method        Method
	Installments  *int32
	AmountCents   br.Cents
	PaidAt        time.Time
	RefundOfID    *uuid.UUID
	Reason        *string
	CreatedBy     uuid.UUID
	CreatedAt     time.Time
}

// Balance é a posição financeira de um orçamento. DueCents sobe com o
// estorno: o valor devolvido volta a ser devido.
type Balance struct {
	QuoteID       uuid.UUID
	Number        int32 // só no extrato
	TotalCents    br.Cents
	PaidCents     br.Cents
	RefundedCents br.Cents
	DueCents      br.Cents
}

// Statement é o extrato do paciente: lançamentos, saldo dos orçamentos
// aceitos e cobranças de visita.
type Statement struct {
	Payments     []Payment
	Quotes       []Balance
	VisitCharges []visitcharges.Charge
}

// Input é o pagamento como o cliente o envia.
type Input struct {
	QuoteID       *uuid.UUID
	VisitChargeID *uuid.UUID
	Method        Method
	Installments  *int32
	AmountCents   br.Cents
	PaidAt        time.Time
}

var (
	ErrPaymentNotFound  = httpx.NotFound("Pagamento não encontrado")
	ErrQuoteNotAccepted = httpx.Conflict("Só orçamento aceito recebe pagamento")
	ErrNotRefundable    = httpx.Conflict("Estorno não pode ser estornado")
	ErrExceedsDue       = httpx.Unprocessable("amount_exceeds_due", "O valor é maior que o saldo devedor do orçamento")
	ErrExceedsPaid      = httpx.Unprocessable("amount_exceeds_paid", "O valor é maior que o ainda estornável deste pagamento")
)

var methods = []Method{MethodPix, MethodCash, MethodDebitCard, MethodCreditCard, MethodBoleto, MethodBankTransfer}

func (m Method) valid() bool { return slices.Contains(methods, m) }

// newBalance calcula o saldo: devido = total - pago + estornado.
func newBalance(total, paid, refunded br.Cents) Balance {
	return Balance{TotalCents: total, PaidCents: paid, RefundedCents: refunded, DueCents: total - paid + refunded}
}

// checkInstallments confere forma de pagamento e parcelas: parcelas só no
// cartão de crédito, de 1 a 24 (crédito sem parcelas vale 1).
func checkInstallments(m Method, n *int32) (*int32, error) {
	if !m.valid() {
		return nil, httpx.ValidationError(map[string]string{"method": "Forma de pagamento inválida"})
	}
	if m != MethodCreditCard {
		if n != nil {
			return nil, httpx.ValidationError(map[string]string{"installments": "Parcelas só valem para cartão de crédito"})
		}
		return nil, nil
	}
	if n == nil {
		one := int32(1)
		return &one, nil
	}
	if *n < 1 || *n > 24 {
		return nil, httpx.ValidationError(map[string]string{"installments": "Deve estar entre 1 e 24"})
	}
	return n, nil
}

// checkTarget: o pagamento é de um orçamento ou de uma cobrança de visita,
// nunca dos dois nem de nenhum.
func checkTarget(quoteID, chargeID *uuid.UUID) error {
	if (quoteID == nil) == (chargeID == nil) {
		return httpx.ValidationError(map[string]string{"quote_id": "Informe quote_id ou visit_charge_id, só um dos dois"})
	}
	return nil
}

// checkPayment: o pagamento não passa do saldo devedor.
func checkPayment(amount, due br.Cents) error {
	if amount > due {
		return ErrExceedsDue
	}
	return nil
}

// checkRefund: o estorno não passa do que o pagamento ainda tem a devolver
// (valor pago menos os estornos anteriores).
func checkRefund(amount, paid, alreadyRefunded br.Cents) error {
	if amount > paid-alreadyRefunded {
		return ErrExceedsPaid
	}
	return nil
}

// cleanReason valida o motivo do estorno: sem espaços das pontas, não vazio.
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

// maxReasonLength é o tamanho máximo do motivo do estorno, em caracteres.
const maxReasonLength = 500

// today é a data de hoje no fuso da clínica, como data sem hora (UTC 00:00).
func today(now time.Time) time.Time {
	y, m, d := now.In(br.SaoPaulo).Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}
