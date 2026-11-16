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

type originResponse struct {
	QuoteNumber       *int32  `json:"quote_number"`
	InstallmentNumber *int32  `json:"installment_number"`
	InstallmentCount  *int32  `json:"installment_count"`
	PlanNumber        *int32  `json:"plan_number"`
	ProcedureName     *string `json:"procedure_name"`
}

type receivableResponse struct {
	Kind          Kind             `json:"kind"`
	QuoteID       *uuid.UUID       `json:"quote_id"`
	VisitChargeID *uuid.UUID       `json:"visit_charge_id"`
	PatientID     uuid.UUID        `json:"patient_id"`
	PatientName   string           `json:"patient_name"`
	Origin        originResponse   `json:"origin"`
	DueDate       string           `json:"due_date"`
	PaidOn        *string          `json:"paid_on"`
	Method        *payments.Method `json:"method"`
	Installments  *int32           `json:"installments"`
	AmountCents   int64            `json:"amount_cents"`
	OpenCents     int64            `json:"open_cents"`
	Status        Status           `json:"status"`
	Days          int              `json:"days"`
}

// paidOnText é a data do pagamento que quitou a conta; nil se está em aberto.
func paidOnText(r Row) *string {
	if r.PaidOn.IsZero() {
		return nil
	}
	s := r.PaidOn.Format(dateLayout)
	return &s
}

func toReceivables(rows []Row) []receivableResponse {
	out := make([]receivableResponse, len(rows))
	for i, r := range rows {
		out[i] = receivableResponse{
			Kind: r.Kind, QuoteID: r.QuoteID, VisitChargeID: r.VisitChargeID, PatientID: r.PatientID,
			PatientName: r.PatientName, Origin: originResponse(r.Origin), DueDate: r.DueDate.Format(dateLayout), PaidOn: paidOnText(r),
			Method: r.Method, Installments: r.Installments, AmountCents: int64(r.AmountCents),
			OpenCents: int64(r.OpenCents), Status: r.Status, Days: r.Days,
		}
	}
	return out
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

type bucketResponse struct {
	Band       Band  `json:"band"`
	Count      int64 `json:"count"`
	TotalCents int64 `json:"total_cents"`
}

// summaryResponse: os indicadores e aging não dependem dos filtros; groups
// segue o filtro. received_month_cents é o líquido pago no mês pelo dia do
// pagamento (de qualquer vencimento); planned_month_cents, o valor das contas
// com vencimento no mês; received_percent, um sobre o outro, e passa de 100
// quando entra conta atrasada.
type summaryResponse struct {
	OverdueCount       int64            `json:"overdue_count"`
	OverdueCents       int64            `json:"overdue_cents"`
	OverduePatients    int64            `json:"overdue_patients"`
	DueTodayCount      int64            `json:"due_today_count"`
	DueTodayCents      int64            `json:"due_today_cents"`
	DueTodayPatients   int64            `json:"due_today_patients"`
	Next7DaysCount     int64            `json:"next_7_days_count"`
	Next7DaysCents     int64            `json:"next_7_days_cents"`
	Next7DaysPatients  int64            `json:"next_7_days_patients"`
	ReceivedMonthCents int64            `json:"received_month_cents"`
	PlannedMonthCents  int64            `json:"planned_month_cents"`
	ReceivedPercent    int              `json:"received_percent"`
	Aging              []bucketResponse `json:"aging"`
	Groups             groupsResponse   `json:"groups"`
}

func toSummary(s Summary) summaryResponse {
	group := func(g GroupTotal) groupResponse {
		return groupResponse{Count: g.Count, TotalCents: int64(g.TotalCents)}
	}
	r := summaryResponse{
		OverdueCount: s.OverdueCount, OverdueCents: int64(s.OverdueCents), OverduePatients: s.OverduePatients,
		DueTodayCount: s.DueTodayCount, DueTodayCents: int64(s.DueTodayCents), DueTodayPatients: s.DueTodayPatients,
		Next7DaysCount: s.NextWeekCount, Next7DaysCents: int64(s.NextWeekCents), Next7DaysPatients: s.NextWeekPatients,
		ReceivedMonthCents: int64(s.ReceivedMonthCents),
		PlannedMonthCents:  int64(s.PlannedMonthCents), ReceivedPercent: s.ReceivedPercent,
		Aging: make([]bucketResponse, len(s.Aging)),
		Groups: groupsResponse{
			Overdue: group(s.Groups.Overdue), DueToday: group(s.Groups.DueToday),
			Upcoming: group(s.Groups.Upcoming), Paid: group(s.Groups.Paid),
		},
	}
	for i, b := range s.Aging {
		r.Aging[i] = bucketResponse{Band: b.Band, Count: b.Count, TotalCents: int64(b.TotalCents)}
	}
	return r
}
