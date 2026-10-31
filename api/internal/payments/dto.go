package payments

import (
	"time"

	"github.com/google/uuid"

	"github.com/jardelkuhnen/odontoluna/api/internal/platform/br"
	"github.com/jardelkuhnen/odontoluna/api/internal/visitcharges"
)

const dateLayout = "2006-01-02"

type paymentRequest struct {
	QuoteID       *string `json:"quote_id" validate:"omitempty,uuid"`
	VisitChargeID *string `json:"visit_charge_id" validate:"omitempty,uuid"`
	Method        string  `json:"method" validate:"required"`
	Installments  *int32  `json:"installments"`
	AmountCents   int64   `json:"amount_cents" validate:"gt=0,lte=100000000000"`
	PaidAt        string  `json:"paid_at" validate:"required,datetime=2006-01-02"`
}

// toInput supõe o request já validado.
func (r paymentRequest) toInput() Input {
	paidAt, _ := time.Parse(dateLayout, r.PaidAt)
	return Input{
		QuoteID: parseID(r.QuoteID), VisitChargeID: parseID(r.VisitChargeID), Method: Method(r.Method), Installments: r.Installments,
		AmountCents: br.Cents(r.AmountCents), PaidAt: paidAt,
	}
}

func parseID(s *string) *uuid.UUID {
	if s == nil {
		return nil
	}
	id := uuid.MustParse(*s)
	return &id
}

type refundRequest struct {
	AmountCents int64  `json:"amount_cents" validate:"gt=0,lte=100000000000"`
	Reason      string `json:"reason" validate:"required"`
}

type paymentResponse struct {
	ID            uuid.UUID  `json:"id"`
	PatientID     uuid.UUID  `json:"patient_id"`
	QuoteID       *uuid.UUID `json:"quote_id"`
	VisitChargeID *uuid.UUID `json:"visit_charge_id"`
	Kind          Kind       `json:"kind"`
	Method        Method     `json:"method"`
	Installments  *int32     `json:"installments"`
	AmountCents   int64      `json:"amount_cents"`
	PaidAt        string     `json:"paid_at"`
	RefundOfID    *uuid.UUID `json:"refund_of_id"`
	Reason        *string    `json:"reason"`
	CreatedBy     uuid.UUID  `json:"created_by"`
	CreatedAt     time.Time  `json:"created_at"`
}

func toResponse(p Payment) paymentResponse {
	return paymentResponse{
		ID: p.ID, PatientID: p.PatientID, QuoteID: p.QuoteID, VisitChargeID: p.VisitChargeID, Kind: p.Kind, Method: p.Method,
		Installments: p.Installments, AmountCents: int64(p.AmountCents), PaidAt: p.PaidAt.Format(dateLayout),
		RefundOfID: p.RefundOfID, Reason: p.Reason, CreatedBy: p.CreatedBy, CreatedAt: p.CreatedAt.UTC(),
	}
}

type balanceResponse struct {
	TotalCents    int64 `json:"total_cents"`
	PaidCents     int64 `json:"paid_cents"`
	RefundedCents int64 `json:"refunded_cents"`
	DueCents      int64 `json:"due_cents"`
}

type quoteBalanceResponse struct {
	QuoteID uuid.UUID `json:"quote_id"`
	Number  int32     `json:"number"`
	balanceResponse
}

func toBalance(b Balance) balanceResponse {
	return balanceResponse{
		TotalCents: int64(b.TotalCents), PaidCents: int64(b.PaidCents),
		RefundedCents: int64(b.RefundedCents), DueCents: int64(b.DueCents),
	}
}

type statementResponse struct {
	Payments     []paymentResponse       `json:"payments"`
	Quotes       []quoteBalanceResponse  `json:"quotes"`
	VisitCharges []visitcharges.Response `json:"visit_charges"`
}

func toStatement(s Statement) statementResponse {
	out := statementResponse{
		Payments:     make([]paymentResponse, len(s.Payments)),
		Quotes:       make([]quoteBalanceResponse, len(s.Quotes)),
		VisitCharges: visitcharges.ToResponses(s.VisitCharges),
	}
	for i, p := range s.Payments {
		out.Payments[i] = toResponse(p)
	}
	for i, b := range s.Quotes {
		out.Quotes[i] = quoteBalanceResponse{QuoteID: b.QuoteID, Number: b.Number, balanceResponse: toBalance(b)}
	}
	return out
}
