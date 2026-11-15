// Package receivables é o lado "a receber" do financeiro: o que os pacientes
// devem. Não há tabela de conta a receber: o domínio lê parcelas de orçamento
// aceito (a única tabela dele, quote_installments) e o livro de payments.
// O valor pago de cada parcela é calculado, não gravado (docs/adr/0013).
package receivables

import (
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/jardelkuhnen/odontoluna/api/internal/payments"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/br"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/httpx"
)

// Status é a situação de uma conta a receber em relação a hoje.
type Status string

const (
	StatusOverdue  Status = "overdue"   // vencimento antes de hoje, com valor em aberto
	StatusDueToday Status = "due_today" // vence hoje, com valor em aberto
	StatusUpcoming Status = "upcoming"  // vence depois de hoje, com valor em aberto
	StatusPaid     Status = "paid"      // nada em aberto
)

// Installment é uma parcela de orçamento aceito. Method é a forma de
// pagamento prevista; nil se não foi definida.
type Installment struct {
	ID          uuid.UUID
	QuoteID     uuid.UUID
	Number      int32
	DueDate     time.Time // data sem hora (UTC 00:00)
	AmountCents br.Cents
	Method      *payments.Method
}

// InstallmentView é a parcela com o que já foi pago, o que falta e a situação.
// Days é o atraso (Overdue) ou o prazo (Upcoming) em dias; zero nas demais.
type InstallmentView struct {
	Installment
	PaidCents br.Cents
	OpenCents br.Cents
	Status    Status
	Days      int
}

// InstallmentInput é uma parcela como o cliente a define.
type InstallmentInput struct {
	Number      int32
	DueDate     time.Time
	AmountCents br.Cents
	Method      *payments.Method
}

var ErrQuoteNotAccepted = httpx.Conflict("Só orçamento aceito tem parcelas")

// allocate quita as parcelas em ordem: a primeira recebe até o valor dela, o
// que sobra vai para a seguinte, e assim por diante. netPaid é o total pago
// do orçamento já descontados os estornos. Devolve o valor pago de cada
// parcela, na ordem recebida (a de número menor primeiro).
func allocate(amounts []br.Cents, netPaid br.Cents) []br.Cents {
	paid := make([]br.Cents, len(amounts))
	left := max(netPaid, 0)
	for i, amount := range amounts {
		paid[i] = min(amount, left)
		left -= paid[i]
	}
	return paid
}

// classify diz a situação de uma conta com vencimento due e valor em aberto
// open, e os dias de atraso ou de prazo. due e today são datas sem hora
// (UTC 00:00); today vem de dateOf.
func classify(due, today time.Time, open br.Cents) (Status, int) {
	if open <= 0 {
		return StatusPaid, 0
	}
	days := int(due.Sub(today) / (24 * time.Hour))
	switch {
	case days < 0:
		return StatusOverdue, -days
	case days == 0:
		return StatusDueToday, 0
	}
	return StatusUpcoming, days
}

// dateOf é a data de t no fuso da clínica, como data sem hora (UTC 00:00).
func dateOf(t time.Time) time.Time {
	y, m, d := t.In(br.SaoPaulo).Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

// view junta as parcelas (em ordem de número) ao total líquido pago.
func view(list []Installment, netPaid br.Cents, now time.Time) []InstallmentView {
	amounts := make([]br.Cents, len(list))
	for i, in := range list {
		amounts[i] = in.AmountCents
	}
	paid := allocate(amounts, netPaid)
	today := dateOf(now)
	out := make([]InstallmentView, len(list))
	for i, in := range list {
		open := in.AmountCents - paid[i]
		status, days := classify(in.DueDate, today, open)
		out[i] = InstallmentView{Installment: in, PaidCents: paid[i], OpenCents: open, Status: status, Days: days}
	}
	return out
}

// checkInstallments valida a troca das parcelas de um orçamento de valor
// total: ao menos uma, números 1..n em sequência, vencimento preenchido e
// não anterior ao da parcela anterior, valores maiores que zero e soma igual
// ao total. O erro traz um campo por problema, como installments[1].due_date.
func checkInstallments(in []InstallmentInput, total br.Cents) error {
	if len(in) == 0 {
		return httpx.ValidationError(map[string]string{"installments": "Informe ao menos uma parcela"})
	}
	fields := map[string]string{}
	var sum br.Cents
	for i, p := range in {
		key := fmt.Sprintf("installments[%d].", i)
		if p.Number != int32(i+1) {
			fields[key+"number"] = fmt.Sprintf("Deve ser %d", i+1)
		}
		switch {
		case p.DueDate.IsZero():
			fields[key+"due_date"] = "Campo obrigatório"
		case i > 0 && p.DueDate.Before(in[i-1].DueDate):
			fields[key+"due_date"] = "Não pode ser anterior ao vencimento da parcela anterior"
		}
		if p.AmountCents <= 0 {
			fields[key+"amount_cents"] = "Deve ser maior que zero"
		}
		sum += p.AmountCents
	}
	if sum != total {
		fields["installments"] = "A soma das parcelas deve ser igual ao total do orçamento"
	}
	if len(fields) > 0 {
		return httpx.ValidationError(fields)
	}
	return nil
}
