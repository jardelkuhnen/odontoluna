package quotes

import (
	"net/url"
	"time"

	"github.com/google/uuid"

	"github.com/jardelkuhnen/odontoluna/api/internal/platform/br"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/httpx"
)

const dateLayout = "2006-01-02"

// quoteRequest serve para criar e para substituir (PUT). Não há campos de
// subtotal, total nem preço do item: o service os calcula. O desconto é
// limitado ao preço máximo do catálogo (R$ 1.000.000,00).
type quoteRequest struct {
	PatientID     string        `json:"patient_id" validate:"required,uuid"`
	DentistID     string        `json:"dentist_id" validate:"required,uuid"`
	ValidUntil    *string       `json:"valid_until" validate:"omitempty,datetime=2006-01-02"`
	Notes         *string       `json:"notes" validate:"omitempty,max=2000"`
	DiscountCents int64         `json:"discount_cents" validate:"gte=0,lte=100000000000"`
	Items         []itemRequest `json:"items" validate:"max=100,dive"`
}

type itemRequest struct {
	ProcedureID   string  `json:"procedure_id" validate:"required,uuid"`
	Description   *string `json:"description" validate:"omitempty,max=200"`
	Tooth         *string `json:"tooth" validate:"omitempty,max=2"`
	Quantity      int32   `json:"quantity" validate:"gte=1,lte=999"`
	DiscountCents int64   `json:"discount_cents" validate:"gte=0,lte=100000000000"`
}

// toData supõe o request já validado (ids são UUID e a data tem o formato
// certo).
func (r quoteRequest) toData() Data {
	d := Data{
		PatientID:     uuid.MustParse(r.PatientID),
		DentistID:     uuid.MustParse(r.DentistID),
		Notes:         r.Notes,
		DiscountCents: br.Cents(r.DiscountCents),
		Items:         make([]ItemData, len(r.Items)),
	}
	if r.ValidUntil != nil && *r.ValidUntil != "" {
		t, _ := time.Parse(dateLayout, *r.ValidUntil)
		d.ValidUntil = &t
	}
	for i, it := range r.Items {
		d.Items[i] = ItemData{
			ProcedureID: uuid.MustParse(it.ProcedureID), Description: it.Description, Tooth: it.Tooth,
			Quantity: it.Quantity, DiscountCents: br.Cents(it.DiscountCents),
		}
	}
	return d
}

type rejectRequest struct {
	Reason string `json:"reason" validate:"required"`
}

type quoteResponse struct {
	ID              uuid.UUID      `json:"id"`
	Number          int32          `json:"number"`
	PatientID       uuid.UUID      `json:"patient_id"`
	PatientName     string         `json:"patient_name"`
	DentistID       uuid.UUID      `json:"dentist_id"`
	DentistName     *string        `json:"dentist_name"`
	PlanID          *uuid.UUID     `json:"plan_id"`
	Status          Status         `json:"status"`
	SubtotalCents   int64          `json:"subtotal_cents"`
	DiscountCents   int64          `json:"discount_cents"`
	TotalCents      int64          `json:"total_cents"`
	ValidUntil      *string        `json:"valid_until"`
	Notes           *string        `json:"notes"`
	PresentedAt     *time.Time     `json:"presented_at"`
	DecidedAt       *time.Time     `json:"decided_at"`
	RejectionReason *string        `json:"rejection_reason"`
	CreatedAt       time.Time      `json:"created_at"`
	UpdatedAt       time.Time      `json:"updated_at"`
	Items           []itemResponse `json:"items,omitempty"`
}

type itemResponse struct {
	ID             uuid.UUID  `json:"id"`
	ProcedureID    uuid.UUID  `json:"procedure_id"`
	PlanItemID     *uuid.UUID `json:"plan_item_id"`
	Informational  bool       `json:"informational"`
	Description    string     `json:"description"`
	Tooth          *string    `json:"tooth"`
	Quantity       int32      `json:"quantity"`
	UnitPriceCents int64      `json:"unit_price_cents"`
	DiscountCents  int64      `json:"discount_cents"`
	TotalCents     int64      `json:"total_cents"`
	Position       int32      `json:"position"`
}

// toResponse: instantes em UTC e valid_until como YYYY-MM-DD (AGENTS.md §8).
func toResponse(q Quote) quoteResponse {
	res := quoteResponse{
		ID: q.ID, Number: q.Number, PatientID: q.PatientID, PatientName: q.PatientName,
		DentistID: q.DentistID, DentistName: q.DentistName, PlanID: q.PlanID, Status: q.Status,
		SubtotalCents: int64(q.SubtotalCents), DiscountCents: int64(q.DiscountCents),
		TotalCents: int64(q.TotalCents), Notes: q.Notes, RejectionReason: q.RejectionReason,
		PresentedAt: utc(q.PresentedAt), DecidedAt: utc(q.DecidedAt),
		CreatedAt: q.CreatedAt.UTC(), UpdatedAt: q.UpdatedAt.UTC(),
	}
	if q.ValidUntil != nil {
		s := q.ValidUntil.Format(dateLayout)
		res.ValidUntil = &s
	}
	for _, it := range q.Items {
		res.Items = append(res.Items, itemResponse{
			ID: it.ID, ProcedureID: it.ProcedureID, PlanItemID: it.PlanItemID, Informational: it.Informational,
			Description: it.Description, Tooth: it.Tooth, Quantity: it.Quantity, UnitPriceCents: int64(it.UnitPriceCents),
			DiscountCents: int64(it.DiscountCents), TotalCents: int64(it.TotalCents), Position: it.Position,
		})
	}
	return res
}

func toResponses(qs []Quote) []quoteResponse {
	out := make([]quoteResponse, len(qs))
	for i, q := range qs {
		out[i] = toResponse(q)
	}
	return out
}

func utc(t *time.Time) *time.Time {
	if t == nil {
		return nil
	}
	u := t.UTC()
	return &u
}

// parseFilter lê patient_id e status da query; valor inválido é erro de
// validação (422). A paginação é lida à parte.
func parseFilter(v url.Values) (ListFilter, error) {
	var f ListFilter
	fields := map[string]string{}
	if s := v.Get("patient_id"); s != "" {
		id, err := uuid.Parse(s)
		if err != nil {
			fields["patient_id"] = "Identificador inválido"
		} else {
			f.PatientID = &id
		}
	}
	if s := Status(v.Get("status")); s != "" {
		if !s.valid() {
			fields["status"] = "Estado inválido"
		} else {
			f.Status = &s
		}
	}
	if len(fields) > 0 {
		return ListFilter{}, httpx.ValidationError(fields)
	}
	return f, nil
}
