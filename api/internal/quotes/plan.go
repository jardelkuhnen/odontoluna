package quotes

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/jardelkuhnen/odontoluna/api/internal/db"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/br"
)

// PlanLine é uma linha do orçamento gerado de um plano de tratamento, com os
// valores já definidos pelo plano (o orçamento não relê o catálogo).
type PlanLine struct {
	PlanItemID     uuid.UUID
	ProcedureID    uuid.UUID
	Description    string
	Tooth          *string
	Quantity       int32
	UnitPriceCents br.Cents
	DiscountCents  br.Cents
	// Informational: linha que só informa e não entra no total.
	Informational bool
}

// PlanQuote é o que o plano pede ao orçamento: as linhas que ainda não
// constam de um orçamento aceito.
type PlanQuote struct {
	PlanID    uuid.UUID
	PatientID uuid.UUID
	DentistID uuid.UUID
	Lines     []PlanLine
}

// PlanHook é chamado, na transação da mudança de estado, para um orçamento
// gerado de plano (docs/adr/0005-plano-orcamento.md).
type PlanHook func(ctx context.Context, q *db.Queries, clinicID, planID uuid.UUID, a Action, now time.Time) error

// OnPlanQuote registra o PlanHook; chamado uma vez na montagem do servidor.
func (s *Service) OnPlanQuote(h PlanHook) { s.planHook = h }

// planItems converte as linhas do plano em itens do orçamento. A linha
// informativa vale uma unidade e nunca leva desconto.
func planItems(lines []PlanLine) ([]Item, error) {
	items := make([]Item, len(lines))
	for i, l := range lines {
		qty, discount := l.Quantity, l.DiscountCents
		if l.Informational {
			qty, discount = 1, 0
		}
		total, ok := lineTotal(qty, l.UnitPriceCents, discount)
		if !ok {
			return nil, fmt.Errorf("quotes: plan item %s: discount above gross", l.PlanItemID)
		}
		id := l.PlanItemID
		items[i] = Item{
			ProcedureID: l.ProcedureID, PlanItemID: &id, Informational: l.Informational,
			Description: l.Description, Tooth: l.Tooth, Quantity: qty, UnitPriceCents: l.UnitPriceCents,
			DiscountCents: discount, TotalCents: total,
		}
	}
	return items, nil
}

// SyncPlanDraft cria, substitui ou apaga o orçamento em rascunho do plano
// para refletir pq.Lines, na transação de q. Sem linhas, o rascunho some.
// Orçamento já apresentado do plano não muda (ErrNotEditable).
func (s *Service) SyncPlanDraft(ctx context.Context, q *db.Queries, clinicID uuid.UUID, pq PlanQuote) error {
	repo := NewRepository(q)
	open, err := repo.LockOpenPlanQuote(ctx, clinicID, pq.PlanID)
	if err != nil {
		return err
	}
	if open != nil && open.Status != StatusDraft {
		return ErrNotEditable
	}
	if len(pq.Lines) == 0 {
		if open == nil {
			return nil
		}
		return repo.Delete(ctx, clinicID, open.ID)
	}
	items, err := planItems(pq.Lines)
	if err != nil {
		return err
	}
	subtotal, total, err := totals(items, 0)
	if err != nil {
		return err
	}
	d := Data{PatientID: pq.PatientID, DentistID: pq.DentistID}
	var id uuid.UUID
	if open != nil {
		d.ValidUntil, d.Notes = open.ValidUntil, open.Notes
		id = open.ID
		err = repo.UpdateDraft(ctx, clinicID, id, d, subtotal, total)
	} else {
		if err = repo.LockNumbering(ctx, clinicID); err == nil {
			id, err = repo.Create(ctx, clinicID, &pq.PlanID, d, subtotal, total)
		}
	}
	if err != nil {
		return err
	}
	return repo.ReplaceItems(ctx, clinicID, id, items)
}
