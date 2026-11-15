package receivables

import (
	"time"

	"github.com/google/uuid"

	"github.com/jardelkuhnen/odontoluna/api/internal/payments"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/br"
)

const dateLayout = "2006-01-02"

type replaceRequest struct {
	Installments []installmentRequest `json:"installments" validate:"required,max=60,dive"` // até 60 parcelas
}

// installmentRequest só confere o formato; as regras de negócio (sequência,
// ordem, valor e soma) ficam em checkInstallments.
type installmentRequest struct {
	Number      int32   `json:"number"`
	DueDate     string  `json:"due_date" validate:"required,datetime=2006-01-02"`
	AmountCents int64   `json:"amount_cents" validate:"lte=100000000000"`
	Method      *string `json:"method" validate:"omitempty,oneof=pix cash debit_card credit_card boleto bank_transfer"`
}

// toInputs supõe o request já validado.
func (r replaceRequest) toInputs() []InstallmentInput {
	out := make([]InstallmentInput, len(r.Installments))
	for i, p := range r.Installments {
		due, _ := time.Parse(dateLayout, p.DueDate)
		out[i] = InstallmentInput{Number: p.Number, DueDate: due, AmountCents: br.Cents(p.AmountCents)}
		if p.Method != nil {
			m := payments.Method(*p.Method)
			out[i].Method = &m
		}
	}
	return out
}

type installmentResponse struct {
	ID          uuid.UUID        `json:"id"`
	Number      int32            `json:"number"`
	DueDate     string           `json:"due_date"`
	AmountCents int64            `json:"amount_cents"`
	Method      *payments.Method `json:"method"`
	PaidCents   int64            `json:"paid_cents"`
	OpenCents   int64            `json:"open_cents"`
	Status      Status           `json:"status"`
	Days        int              `json:"days"`
}

func toResponses(list []InstallmentView) []installmentResponse {
	out := make([]installmentResponse, len(list))
	for i, v := range list {
		out[i] = installmentResponse{
			ID: v.ID, Number: v.Number, DueDate: v.DueDate.Format(dateLayout), AmountCents: int64(v.AmountCents),
			Method: v.Method, PaidCents: int64(v.PaidCents), OpenCents: int64(v.OpenCents), Status: v.Status, Days: v.Days,
		}
	}
	return out
}
