package payables

import (
	"time"

	"github.com/google/uuid"

	"github.com/jardelkuhnen/odontoluna/api/internal/platform/br"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/httpx"
)

const dateLayout = "2006-01-02"

// createRequest é o corpo de POST /payables. A categoria, a repetição e a
// forma são conferidas em Fields.normalize, junto com o PATCH.
type createRequest struct {
	Description string `json:"description" validate:"required"`
	Supplier    string `json:"supplier"`
	Category    string `json:"category" validate:"required"`
	AmountCents int64  `json:"amount_cents" validate:"gt=0,lte=100000000000"`
	DueDate     string `json:"due_date" validate:"required,datetime=2006-01-02"`
	Method      string `json:"method"`
	Recurrence  string `json:"recurrence"`
	Notes       string `json:"notes"`
}

// toFields supõe o request já validado.
func (r createRequest) toFields() Fields {
	due, _ := time.Parse(dateLayout, r.DueDate)
	return Fields{
		Description: r.Description, Supplier: r.Supplier, Category: r.Category,
		AmountCents: br.Cents(r.AmountCents), DueDate: due, Method: r.Method,
		Recurrence: r.Recurrence, Notes: r.Notes,
	}
}

// updateRequest é o corpo de PATCH /payables/{id}: o que não vier fica como
// está; fornecedor, forma e observações vazios apagam o valor.
type updateRequest struct {
	Description *string `json:"description"`
	Supplier    *string `json:"supplier"`
	Category    *string `json:"category"`
	AmountCents *int64  `json:"amount_cents" validate:"omitempty,gt=0,lte=100000000000"`
	DueDate     *string `json:"due_date" validate:"omitempty,datetime=2006-01-02"`
	Method      *string `json:"method"`
	Recurrence  *string `json:"recurrence"`
	Notes       *string `json:"notes"`
}

// toPatch supõe o request já validado.
func (r updateRequest) toPatch() Patch {
	p := Patch{
		Description: r.Description, Supplier: r.Supplier, Category: r.Category,
		Method: r.Method, Recurrence: r.Recurrence, Notes: r.Notes,
	}
	if r.AmountCents != nil {
		c := br.Cents(*r.AmountCents)
		p.AmountCents = &c
	}
	if r.DueDate != nil {
		due, _ := time.Parse(dateLayout, *r.DueDate)
		p.DueDate = &due
	}
	return p
}

type attachmentRequest struct {
	Name        string `json:"name" validate:"required"`
	ContentType string `json:"content_type" validate:"required"`
	SizeBytes   int64  `json:"size_bytes" validate:"required"`
}

type attachmentResponse struct {
	Name        string `json:"name"`
	ContentType string `json:"content_type"`
	SizeBytes   int64  `json:"size_bytes"`
}

type payableResponse struct {
	ID          uuid.UUID `json:"id"`
	Description string    `json:"description"`
	Supplier    *string   `json:"supplier"`
	Category    string    `json:"category"`
	AmountCents int64     `json:"amount_cents"`
	DueDate     string    `json:"due_date"`
	Method      *string   `json:"method"`
	Recurrence  string    `json:"recurrence"`
	Notes       *string   `json:"notes"`
	// Status é overdue, due_today, upcoming ou paid; Days é o atraso ou o
	// prazo em dias (0 na conta paga).
	Status     string              `json:"status"`
	Days       int                 `json:"days"`
	PaidAt     *string             `json:"paid_at"`
	PaidBy     *uuid.UUID          `json:"paid_by"`
	CreatedBy  uuid.UUID           `json:"created_by"`
	PreviousID *uuid.UUID          `json:"previous_id"`
	Attachment *attachmentResponse `json:"attachment"`
	CreatedAt  time.Time           `json:"created_at"`
}

func toResponse(p Payable) payableResponse {
	r := payableResponse{
		ID: p.ID, Description: p.Description, Supplier: nonEmpty(p.Supplier), Category: p.Category,
		AmountCents: int64(p.AmountCents), DueDate: p.DueDate.Format(dateLayout), Method: nonEmpty(p.Method),
		Recurrence: p.Recurrence, Notes: nonEmpty(p.Notes), Status: p.Status, Days: p.Days,
		PaidBy: p.PaidBy, CreatedBy: p.CreatedBy, PreviousID: p.PreviousID, CreatedAt: p.CreatedAt.UTC(),
	}
	if p.PaidAt != nil {
		s := p.PaidAt.Format(dateLayout)
		r.PaidAt = &s
	}
	if a := p.Attachment; a != nil && a.Confirmed {
		r.Attachment = &attachmentResponse{Name: a.Name, ContentType: a.ContentType, SizeBytes: a.SizeBytes}
	}
	return r
}

func toResponses(ps []Payable) []payableResponse {
	out := make([]payableResponse, len(ps))
	for i, p := range ps {
		out[i] = toResponse(p)
	}
	return out
}

func nonEmpty(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

type groupResponse struct {
	Count      int64 `json:"count"`
	TotalCents int64 `json:"total_cents"`
}

type groupsResponse struct {
	Overdue  groupResponse `json:"overdue"`
	DueToday groupResponse `json:"due_today"`
	Upcoming groupResponse `json:"upcoming"`
	Paid     groupResponse `json:"paid"`
}

type categoryResponse struct {
	Category   string `json:"category"`
	TotalCents int64  `json:"total_cents"`
}

// summaryResponse: os indicadores e by_category não dependem dos filtros;
// groups segue o filtro. A soma de by_category é planned_month_cents.
type summaryResponse struct {
	OverdueCount      int64              `json:"overdue_count"`
	OverdueCents      int64              `json:"overdue_cents"`
	DueTodayCents     int64              `json:"due_today_cents"`
	Next7DaysCents    int64              `json:"next_7_days_cents"`
	PaidMonthCents    int64              `json:"paid_month_cents"`
	PlannedMonthCents int64              `json:"planned_month_cents"`
	Groups            groupsResponse     `json:"groups"`
	ByCategory        []categoryResponse `json:"by_category"`
}

func toSummary(s Summary) summaryResponse {
	group := func(g GroupTotal) groupResponse {
		return groupResponse{Count: g.Count, TotalCents: int64(g.TotalCents)}
	}
	r := summaryResponse{
		OverdueCount: s.OverdueCount, OverdueCents: int64(s.OverdueCents), DueTodayCents: int64(s.DueTodayCents),
		Next7DaysCents: int64(s.NextWeekCents), PaidMonthCents: int64(s.PaidMonthCents),
		PlannedMonthCents: int64(s.PlannedMonthCents),
		Groups: groupsResponse{
			Overdue: group(s.Groups.Overdue), DueToday: group(s.Groups.DueToday),
			Upcoming: group(s.Groups.Upcoming), Paid: group(s.Groups.Paid),
		},
		ByCategory: make([]categoryResponse, len(s.ByCategory)),
	}
	for i, c := range s.ByCategory {
		r.ByCategory[i] = categoryResponse{Category: c.Category, TotalCents: int64(c.TotalCents)}
	}
	return r
}

type uploadResponse struct {
	UploadURL string    `json:"upload_url"`
	ExpiresAt time.Time `json:"expires_at"`
}

type downloadResponse struct {
	Name      string    `json:"name"`
	URL       string    `json:"url"`
	ExpiresAt time.Time `json:"expires_at"`
}

// parseDisposition lê ?disposition= do anexo: inline exibe no navegador,
// attachment (o padrão) baixa. ok é falso para qualquer outro valor.
func parseDisposition(v string) (inline, ok bool) {
	switch v {
	case "", "attachment":
		return false, true
	case "inline":
		return true, true
	}
	return false, false
}

var errDisposition = httpx.ValidationError(map[string]string{"disposition": "Use inline ou attachment"})
