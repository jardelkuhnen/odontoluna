package payables

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/jardelkuhnen/odontoluna/api/internal/db"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/br"
)

type Repository struct {
	q *db.Queries
}

func NewRepository(q *db.Queries) *Repository {
	return &Repository{q: q}
}

func (r *Repository) Create(ctx context.Context, clinicID, createdBy uuid.UUID, f Fields) (Payable, error) {
	row, err := r.q.CreatePayable(ctx, db.CreatePayableParams{
		ClinicID: clinicID, Description: f.Description, Supplier: optional(f.Supplier), Category: f.Category,
		AmountCents: int64(f.AmountCents), DueDate: f.DueDate, Method: optional(f.Method),
		Recurrence: f.Recurrence, Notes: optional(f.Notes), CreatedBy: createdBy,
	})
	return toModel(row), err
}

// CreateNext grava a conta seguinte da repetição de prev, com o vencimento
// due. Se prev já tem uma seguinte (baixa desfeita e refeita), não cria outra.
func (r *Repository) CreateNext(ctx context.Context, prev Payable, due time.Time, createdBy uuid.UUID) error {
	_, err := r.q.CreateNextPayable(ctx, db.CreateNextPayableParams{
		ClinicID: prev.ClinicID, Description: prev.Description, Supplier: optional(prev.Supplier),
		Category: prev.Category, AmountCents: int64(prev.AmountCents), DueDate: due,
		Method: optional(prev.Method), Recurrence: prev.Recurrence, Notes: optional(prev.Notes),
		CreatedBy: createdBy, PreviousID: &prev.ID,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	return err
}

// Get devolve a conta não arquivada da clínica.
func (r *Repository) Get(ctx context.Context, clinicID, id uuid.UUID) (Payable, error) {
	row, err := r.q.GetPayable(ctx, db.GetPayableParams{ID: id, ClinicID: clinicID})
	return one(row, err, ErrPayableNotFound)
}

// Update grava os campos de uma conta em aberto; conta paga é ErrNotOpen.
func (r *Repository) Update(ctx context.Context, clinicID, id uuid.UUID, f Fields) (Payable, error) {
	row, err := r.q.UpdatePayable(ctx, db.UpdatePayableParams{
		ID: id, ClinicID: clinicID, Description: f.Description, Supplier: optional(f.Supplier),
		Category: f.Category, AmountCents: int64(f.AmountCents), DueDate: f.DueDate,
		Method: optional(f.Method), Recurrence: f.Recurrence, Notes: optional(f.Notes),
	})
	return one(row, err, ErrNotOpen)
}

// Archive arquiva uma conta em aberto; conta paga é ErrNotOpen.
func (r *Repository) Archive(ctx context.Context, clinicID, id uuid.UUID) error {
	n, err := r.q.ArchivePayable(ctx, db.ArchivePayableParams{ID: id, ClinicID: clinicID})
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrNotOpen
	}
	return nil
}

// Pay marca a conta em aberto como paga em paidAt; conta já paga é ErrAlreadyPaid.
func (r *Repository) Pay(ctx context.Context, clinicID, id, paidBy uuid.UUID, paidAt time.Time) (Payable, error) {
	row, err := r.q.PayPayable(ctx, db.PayPayableParams{ID: id, ClinicID: clinicID, PaidAt: &paidAt, PaidBy: &paidBy})
	return one(row, err, ErrAlreadyPaid)
}

// Unpay reabre a conta paga; conta em aberto é ErrNotPaid.
func (r *Repository) Unpay(ctx context.Context, clinicID, id uuid.UUID) (Payable, error) {
	row, err := r.q.UnpayPayable(ctx, db.UnpayPayableParams{ID: id, ClinicID: clinicID})
	return one(row, err, ErrNotPaid)
}

// SetAttachment registra o anexo como pendente de envio.
func (r *Repository) SetAttachment(ctx context.Context, clinicID, id uuid.UUID, a Attachment) (Payable, error) {
	row, err := r.q.SetPayableAttachment(ctx, db.SetPayableAttachmentParams{
		ID: id, ClinicID: clinicID, Name: &a.Name, ContentType: &a.ContentType, SizeBytes: &a.SizeBytes,
	})
	return one(row, err, ErrPayableNotFound)
}

func (r *Repository) ConfirmAttachment(ctx context.Context, clinicID, id uuid.UUID) (Payable, error) {
	row, err := r.q.ConfirmPayableAttachment(ctx, db.ConfirmPayableAttachmentParams{ID: id, ClinicID: clinicID})
	return one(row, err, ErrAttachmentNotFound)
}

func (r *Repository) ClearAttachment(ctx context.Context, clinicID, id uuid.UUID) error {
	return r.q.ClearPayableAttachment(ctx, db.ClearPayableAttachmentParams{ID: id, ClinicID: clinicID})
}

// scope é o que as consultas de lista recebem de Filter, de hoje e do mês.
type scope struct {
	Filter     Filter
	Today      time.Time
	MonthStart time.Time
	MonthEnd   time.Time
}

func (s scope) dueLimit() *time.Time { return dueLimit(s.Filter.Due, s.Today) }

// List devolve a página da lista filtrada; limit nulo devolve tudo.
func (r *Repository) List(ctx context.Context, clinicID uuid.UUID, s scope, limit *int32, offset int32) ([]Payable, error) {
	rows, err := r.q.ListPayables(ctx, db.ListPayablesParams{
		ClinicID: clinicID, Category: s.Filter.Category, Q: s.Filter.Q, Status: s.Filter.Status,
		Today: s.Today, DueLimit: s.dueLimit(), MonthStart: s.MonthStart, MonthEnd: s.MonthEnd,
		PageLimit: limit, PageOffset: offset,
	})
	if err != nil {
		return nil, err
	}
	out := make([]Payable, len(rows))
	for i, row := range rows {
		out[i] = toModel(row)
	}
	return out, nil
}

// Groups devolve quantidade e soma de cada grupo do conjunto filtrado.
func (r *Repository) Groups(ctx context.Context, clinicID uuid.UUID, s scope) (Groups, error) {
	rows, err := r.q.PayableGroups(ctx, db.PayableGroupsParams{
		ClinicID: clinicID, Category: s.Filter.Category, Q: s.Filter.Q, Status: s.Filter.Status,
		Today: s.Today, DueLimit: s.dueLimit(), MonthStart: s.MonthStart, MonthEnd: s.MonthEnd,
	})
	if err != nil {
		return Groups{}, err
	}
	var g Groups
	for _, row := range rows {
		total := GroupTotal{Count: row.Total, TotalCents: br.Cents(row.TotalCents)}
		switch row.Grp {
		case StatusOverdue:
			g.Overdue = total
		case StatusDueToday:
			g.DueToday = total
		case StatusUpcoming:
			g.Upcoming = total
		case StatusPaid:
			g.Paid = total
		}
	}
	return g, nil
}

// Indicators devolve os indicadores do painel, que não dependem de filtro.
func (r *Repository) Indicators(ctx context.Context, clinicID uuid.UUID, s scope) (Indicators, error) {
	row, err := r.q.PayableIndicators(ctx, db.PayableIndicatorsParams{
		ClinicID: clinicID, Today: s.Today, WeekEnd: s.Today.AddDate(0, 0, 7),
		MonthStart: s.MonthStart, MonthEnd: s.MonthEnd,
	})
	return Indicators{
		OverdueCount: row.OverdueCount, OverdueCents: br.Cents(row.OverdueCents),
		DueTodayCents: br.Cents(row.DueTodayCents), NextWeekCents: br.Cents(row.NextWeekCents),
		PaidMonthCents: br.Cents(row.PaidMonthCents), PlannedMonthCents: br.Cents(row.PlannedMonthCents),
	}, err
}

// MonthByCategory devolve as despesas do mês por categoria, da maior para a menor.
func (r *Repository) MonthByCategory(ctx context.Context, clinicID uuid.UUID, s scope) ([]CategoryTotal, error) {
	rows, err := r.q.PayableMonthByCategory(ctx, db.PayableMonthByCategoryParams{
		ClinicID: clinicID, MonthStart: s.MonthStart, MonthEnd: s.MonthEnd,
	})
	if err != nil {
		return nil, err
	}
	out := make([]CategoryTotal, len(rows))
	for i, row := range rows {
		out[i] = CategoryTotal{Category: row.Category, TotalCents: br.Cents(row.TotalCents)}
	}
	return out, nil
}

// one converte a linha; sem linha devolve notFound.
func one(row db.Payable, err error, notFound error) (Payable, error) {
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return Payable{}, notFound
	case err != nil:
		return Payable{}, err
	}
	return toModel(row), nil
}

// optional guarda texto vazio como nulo.
func optional(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func orEmpty(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func toModel(p db.Payable) Payable {
	m := Payable{
		ID: p.ID, ClinicID: p.ClinicID, Description: p.Description, Supplier: orEmpty(p.Supplier),
		Category: p.Category, AmountCents: br.Cents(p.AmountCents), DueDate: p.DueDate,
		Method: orEmpty(p.Method), Recurrence: p.Recurrence, Notes: orEmpty(p.Notes),
		PaidAt: p.PaidAt, PaidBy: p.PaidBy, CreatedBy: p.CreatedBy, PreviousID: p.PreviousID,
		CreatedAt: p.CreatedAt, UpdatedAt: p.UpdatedAt,
	}
	if p.AttachmentName != nil {
		m.Attachment = &Attachment{
			Name: *p.AttachmentName, ContentType: orEmpty(p.AttachmentContentType),
			SizeBytes: *p.AttachmentSizeBytes, Confirmed: p.AttachmentConfirmedAt != nil,
		}
	}
	return m
}
