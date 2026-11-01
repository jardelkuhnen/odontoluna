package visitcharges

import (
	"time"

	"github.com/google/uuid"
)

const dateLayout = "2006-01-02"

type discountRequest struct {
	DiscountCents int64  `json:"discount_cents" validate:"gte=0,lte=100000000"`
	Reason        string `json:"reason" validate:"required"`
}

// Response é a cobrança como a API a devolve; o extrato do paciente a reusa.
type Response struct {
	ID             uuid.UUID  `json:"id"`
	PatientID      uuid.UUID  `json:"patient_id"`
	PatientName    string     `json:"patient_name"`
	Kind           Kind       `json:"kind"`
	PlanID         *uuid.UUID `json:"plan_id"`
	ItemID         *uuid.UUID `json:"item_id"`
	ProcedureID    uuid.UUID  `json:"procedure_id"`
	ProcedureName  string     `json:"procedure_name"`
	SessionID      *uuid.UUID `json:"session_id"`
	AppointmentID  uuid.UUID  `json:"appointment_id"`
	AmountCents    int64      `json:"amount_cents"`
	DiscountCents  int64      `json:"discount_cents"`
	DiscountReason *string    `json:"discount_reason"`
	ChargeDate     string     `json:"charge_date"`
	Status         Status     `json:"status"`
	PaidCents      int64      `json:"paid_cents"`
	RefundedCents  int64      `json:"refunded_cents"`
	DueCents       int64      `json:"due_cents"`
	CancelledAt    *time.Time `json:"cancelled_at"`
	CancelReason   *string    `json:"cancel_reason"`
	CreatedAt      time.Time  `json:"created_at"`
}

func ToResponse(c Charge) Response {
	r := Response{
		ID: c.ID, PatientID: c.PatientID, PatientName: c.PatientName, Kind: c.Kind, PlanID: c.PlanID, ItemID: c.ItemID,
		ProcedureID: c.ProcedureID, ProcedureName: c.ProcedureName,
		SessionID: c.SessionID, AppointmentID: c.AppointmentID, AmountCents: int64(c.AmountCents),
		DiscountCents: int64(c.DiscountCents), DiscountReason: c.DiscountReason, ChargeDate: c.ChargeDate.Format(dateLayout),
		Status: c.Status, PaidCents: int64(c.PaidCents), RefundedCents: int64(c.RefundedCents), DueCents: int64(c.DueCents),
		CancelReason: c.CancelReason, CreatedAt: c.CreatedAt.UTC(),
	}
	if c.CancelledAt != nil {
		t := c.CancelledAt.UTC()
		r.CancelledAt = &t
	}
	return r
}

func ToResponses(cs []Charge) []Response {
	out := make([]Response, len(cs))
	for i, c := range cs {
		out[i] = ToResponse(c)
	}
	return out
}

// PreviewResponse é uma linha da prévia da cobrança, mostrada ao concluir.
type PreviewResponse struct {
	ProcedureID   uuid.UUID  `json:"procedure_id"`
	ProcedureName string     `json:"procedure_name"`
	Quantity      float64    `json:"quantity"`
	Covered       Covered    `json:"covered"`
	QuoteID       *uuid.UUID `json:"quote_id"`
	QuoteNumber   *int32     `json:"quote_number"`
	AmountCents   int64      `json:"amount_cents"`
}

func toPreviewResponses(items []PreviewItem) []PreviewResponse {
	out := make([]PreviewResponse, len(items))
	for i, it := range items {
		out[i] = PreviewResponse{
			ProcedureID: it.ProcedureID, ProcedureName: it.ProcedureName, Quantity: it.Quantity, Covered: it.Covered,
			QuoteID: it.QuoteID, QuoteNumber: it.QuoteNumber, AmountCents: int64(it.AmountCents),
		}
	}
	return out
}
