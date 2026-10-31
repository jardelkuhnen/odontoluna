package quotes

import (
	"context"
	"errors"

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

// LockNumbering serializa a criação de orçamentos da clínica até o fim da
// transação; chame antes de Create.
func (r *Repository) LockNumbering(ctx context.Context, clinicID uuid.UUID) error {
	return r.q.LockQuoteNumbering(ctx, clinicID)
}

// Create grava o orçamento com o próximo número da clínica e devolve o id.
func (r *Repository) Create(ctx context.Context, clinicID uuid.UUID, planID *uuid.UUID, d Data, subtotal, total br.Cents) (uuid.UUID, error) {
	return r.q.CreateQuote(ctx, db.CreateQuoteParams{
		ClinicID: clinicID, PlanID: planID, PatientID: d.PatientID, DentistID: d.DentistID,
		SubtotalCents: int64(subtotal), DiscountCents: int64(d.DiscountCents), TotalCents: int64(total),
		ValidUntil: d.ValidUntil, Notes: d.Notes,
	})
}

// Lock trava o orçamento até o fim da transação e devolve o estado atual;
// inexistente ou de outra clínica é ErrQuoteNotFound.
func (r *Repository) Lock(ctx context.Context, clinicID, id uuid.UUID) (Quote, error) {
	q, err := r.q.LockQuote(ctx, db.LockQuoteParams{ID: id, ClinicID: clinicID})
	if errors.Is(err, pgx.ErrNoRows) {
		return Quote{}, ErrQuoteNotFound
	}
	if err != nil {
		return Quote{}, err
	}
	return Quote{
		ID: q.ID, ClinicID: q.ClinicID, PlanID: q.PlanID, Status: Status(q.Status), PresentedAt: q.PresentedAt,
		DecidedAt: q.DecidedAt, RejectionReason: q.RejectionReason,
	}, nil
}

func (r *Repository) UpdateDraft(ctx context.Context, clinicID, id uuid.UUID, d Data, subtotal, total br.Cents) error {
	return r.q.UpdateQuoteDraft(ctx, db.UpdateQuoteDraftParams{
		ID: id, ClinicID: clinicID, PatientID: d.PatientID, DentistID: d.DentistID,
		SubtotalCents: int64(subtotal), DiscountCents: int64(d.DiscountCents), TotalCents: int64(total),
		ValidUntil: d.ValidUntil, Notes: d.Notes,
	})
}

func (r *Repository) SetStatus(ctx context.Context, clinicID, id uuid.UUID, d decision) error {
	return r.q.SetQuoteStatus(ctx, db.SetQuoteStatusParams{
		ID: id, ClinicID: clinicID, Status: string(d.Status), PresentedAt: d.PresentedAt,
		DecidedAt: d.DecidedAt, RejectionReason: d.RejectionReason,
	})
}

// ReplaceItems troca todos os itens do orçamento pelos informados, na ordem.
func (r *Repository) ReplaceItems(ctx context.Context, clinicID, quoteID uuid.UUID, items []Item) error {
	if err := r.q.DeleteQuoteItems(ctx, db.DeleteQuoteItemsParams{ClinicID: clinicID, QuoteID: quoteID}); err != nil {
		return err
	}
	for i, it := range items {
		err := r.q.InsertQuoteItem(ctx, db.InsertQuoteItemParams{
			ClinicID: clinicID, QuoteID: quoteID, ProcedureID: it.ProcedureID,
			PlanItemID: it.PlanItemID, Informational: it.Informational, Description: it.Description, Tooth: it.Tooth, Quantity: it.Quantity,
			UnitPriceCents: int64(it.UnitPriceCents), DiscountCents: int64(it.DiscountCents),
			TotalCents: int64(it.TotalCents), Position: int32(i),
		})
		if err != nil {
			return err
		}
	}
	return nil
}

// Get devolve o orçamento com os itens; inexistente ou de outra clínica é
// ErrQuoteNotFound.
func (r *Repository) Get(ctx context.Context, clinicID, id uuid.UUID) (Quote, error) {
	row, err := r.q.GetQuote(ctx, db.GetQuoteParams{ID: id, ClinicID: clinicID})
	if errors.Is(err, pgx.ErrNoRows) {
		return Quote{}, ErrQuoteNotFound
	}
	if err != nil {
		return Quote{}, err
	}
	q := toModel(row)
	q.Items, err = r.Items(ctx, clinicID, id)
	return q, err
}

func (r *Repository) Items(ctx context.Context, clinicID, id uuid.UUID) ([]Item, error) {
	rows, err := r.q.ListQuoteItems(ctx, db.ListQuoteItemsParams{ClinicID: clinicID, QuoteID: id})
	if err != nil {
		return nil, err
	}
	out := make([]Item, len(rows))
	for i, it := range rows {
		out[i] = Item{
			ID: it.ID, ProcedureID: it.ProcedureID, PlanItemID: it.PlanItemID, Informational: it.Informational, Description: it.Description, Tooth: it.Tooth,
			Quantity: it.Quantity, UnitPriceCents: br.Cents(it.UnitPriceCents),
			DiscountCents: br.Cents(it.DiscountCents), TotalCents: br.Cents(it.TotalCents),
			Position: it.Position,
		}
	}
	return out, nil
}

// List devolve a página de orçamentos, do número mais novo para o mais
// antigo, sem itens, e o total.
func (r *Repository) List(ctx context.Context, clinicID uuid.UUID, f ListFilter) ([]Quote, int64, error) {
	var status *string
	if f.Status != nil {
		s := string(*f.Status)
		status = &s
	}
	total, err := r.q.CountQuotes(ctx, db.CountQuotesParams{ClinicID: clinicID, PatientID: f.PatientID, Status: status})
	if err != nil {
		return nil, 0, err
	}
	rows, err := r.q.ListQuotes(ctx, db.ListQuotesParams{
		ClinicID: clinicID, PatientID: f.PatientID, Status: status,
		PageLimit: f.Page.Limit(), PageOffset: f.Page.Offset(),
	})
	if err != nil {
		return nil, 0, err
	}
	out := make([]Quote, len(rows))
	for i, row := range rows {
		out[i] = toModel(row)
	}
	return out, total, nil
}

func toModel(q db.QuoteDetail) Quote {
	return Quote{
		ID: q.ID, ClinicID: q.ClinicID, Number: q.Number, PlanID: q.PlanID,
		PatientID: q.PatientID, PatientName: q.PatientName,
		DentistID: q.DentistID, DentistName: q.DentistName,
		Status:        Status(q.Status),
		SubtotalCents: br.Cents(q.SubtotalCents), DiscountCents: br.Cents(q.DiscountCents),
		TotalCents: br.Cents(q.TotalCents), ValidUntil: q.ValidUntil, Notes: q.Notes,
		PresentedAt: q.PresentedAt, DecidedAt: q.DecidedAt, RejectionReason: q.RejectionReason,
		CreatedAt: q.CreatedAt, UpdatedAt: q.UpdatedAt,
	}
}

// LockOpenPlanQuote trava e devolve o orçamento em rascunho ou apresentado
// do plano (há no máximo um); nil se não existe.
func (r *Repository) LockOpenPlanQuote(ctx context.Context, clinicID, planID uuid.UUID) (*Quote, error) {
	row, err := r.q.LockOpenPlanQuote(ctx, db.LockOpenPlanQuoteParams{ClinicID: clinicID, PlanID: &planID})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &Quote{
		ID: row.ID, ClinicID: row.ClinicID, PlanID: row.PlanID, Status: Status(row.Status),
		ValidUntil: row.ValidUntil, Notes: row.Notes,
	}, nil
}

// Delete apaga o orçamento (os itens vão em cascata).
func (r *Repository) Delete(ctx context.Context, clinicID, id uuid.UUID) error {
	return r.q.DeleteQuote(ctx, db.DeleteQuoteParams{ID: id, ClinicID: clinicID})
}
