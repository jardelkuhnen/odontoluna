package quotes

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/jardelkuhnen/odontoluna/api/internal/db"
	"github.com/jardelkuhnen/odontoluna/api/internal/patients"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/auth"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/br"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/database"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/httpx"
	"github.com/jardelkuhnen/odontoluna/api/internal/procedures"
	"github.com/jardelkuhnen/odontoluna/api/internal/users"
)

type Service struct {
	pool       *pgxpool.Pool
	repo       *Repository
	patients   *patients.Service
	procedures *procedures.Service
	users      *users.Service
	planHook   PlanHook
}

func NewService(pool *pgxpool.Pool, repo *Repository, patients *patients.Service, procedures *procedures.Service, users *users.Service) *Service {
	return &Service{pool: pool, repo: repo, patients: patients, procedures: procedures, users: users}
}

// List devolve a página de orçamentos (sem itens) e o total.
func (s *Service) List(ctx context.Context, clinicID uuid.UUID, f ListFilter) ([]Quote, int64, error) {
	return s.repo.List(ctx, clinicID, f)
}

// Get devolve o orçamento com os itens; inexistente ou de outra clínica é
// ErrQuoteNotFound. Também é a leitura usada pelos pagamentos.
func (s *Service) Get(ctx context.Context, clinicID, id uuid.UUID) (Quote, error) {
	return s.repo.Get(ctx, clinicID, id)
}

// Create grava um orçamento em rascunho com o próximo número da clínica.
func (s *Service) Create(ctx context.Context, clinicID uuid.UUID, d Data) (Quote, error) {
	p, err := s.prepare(ctx, clinicID, d)
	if err != nil {
		return Quote{}, err
	}
	var id uuid.UUID
	err = database.WithTx(ctx, s.pool, func(q *db.Queries) error {
		repo := NewRepository(q)
		if err := repo.LockNumbering(ctx, clinicID); err != nil {
			return err
		}
		id, err = repo.Create(ctx, clinicID, nil, p.Data, p.subtotal, p.total)
		if err != nil {
			return err
		}
		return repo.ReplaceItems(ctx, clinicID, id, p.items)
	})
	if err != nil {
		return Quote{}, err
	}
	return s.repo.Get(ctx, clinicID, id)
}

// Update substitui os dados e todos os itens de um orçamento em rascunho;
// em qualquer outro estado é ErrNotEditable. Os preços são relidos do
// catálogo.
func (s *Service) Update(ctx context.Context, clinicID, id uuid.UUID, d Data) (Quote, error) {
	p, err := s.prepare(ctx, clinicID, d)
	if err != nil {
		return Quote{}, err
	}
	err = database.WithTx(ctx, s.pool, func(q *db.Queries) error {
		repo := NewRepository(q)
		cur, err := repo.Lock(ctx, clinicID, id)
		if err != nil {
			return err
		}
		if cur.PlanID != nil {
			return ErrPlanManaged
		}
		if cur.Status != StatusDraft {
			return ErrNotEditable
		}
		if err := repo.UpdateDraft(ctx, clinicID, id, p.Data, p.subtotal, p.total); err != nil {
			return err
		}
		return repo.ReplaceItems(ctx, clinicID, id, p.items)
	})
	if err != nil {
		return Quote{}, err
	}
	return s.repo.Get(ctx, clinicID, id)
}

// Transition aplica uma ação de estado (apresentar, aceitar, recusar,
// reabrir). reason é o motivo da recusa e é ignorado nas outras ações. Ação
// fora do estado permitido é ErrInvalidTransition.
func (s *Service) Transition(ctx context.Context, clinicID, id uuid.UUID, a Action, reason string, now time.Time) (Quote, error) {
	err := database.WithTx(ctx, s.pool, func(q *db.Queries) error {
		repo := NewRepository(q)
		cur, err := repo.Lock(ctx, clinicID, id)
		if err != nil {
			return err
		}
		next, err := decide(decision{cur.Status, cur.PresentedAt, cur.DecidedAt, cur.RejectionReason}, a, reason, now)
		if err != nil {
			return err
		}
		if a == ActionPresent {
			items, err := repo.Items(ctx, clinicID, id)
			if err != nil {
				return err
			}
			if len(items) == 0 {
				return ErrEmptyQuote
			}
		}
		if err := repo.SetStatus(ctx, clinicID, id, next); err != nil {
			return err
		}
		if cur.PlanID != nil && s.planHook != nil {
			return s.planHook(ctx, q, clinicID, *cur.PlanID, a, now)
		}
		return nil
	})
	if err != nil {
		return Quote{}, err
	}
	return s.repo.Get(ctx, clinicID, id)
}

// priced é o pedido já validado, com itens a preço de catálogo e totais.
type priced struct {
	Data
	items    []Item
	subtotal br.Cents
	total    br.Cents
}

// prepare normaliza o pedido, confere paciente e dentista, copia o preço do
// catálogo para cada item e calcula os totais. Erros de campo saem juntos,
// num só ValidationError.
func (s *Service) prepare(ctx context.Context, clinicID uuid.UUID, d Data) (priced, error) {
	d.Notes = Clean(d.Notes)
	fields := map[string]string{}
	if err := s.checkRefs(ctx, clinicID, d, fields); err != nil {
		return priced{}, err
	}
	items, err := s.priceItems(ctx, clinicID, d.Items, fields)
	if err != nil {
		return priced{}, err
	}
	if len(fields) > 0 {
		return priced{}, httpx.ValidationError(fields)
	}
	subtotal, total, err := totals(items, d.DiscountCents)
	if err != nil {
		return priced{}, err
	}
	return priced{Data: d, items: items, subtotal: subtotal, total: total}, nil
}

// checkRefs confere que o paciente é da clínica e que o dentista é um
// usuário ativo com papel dentist; de outra clínica ou inexistente conta
// como não encontrado.
func (s *Service) checkRefs(ctx context.Context, clinicID uuid.UUID, d Data, fields map[string]string) error {
	ok, err := s.patients.Exists(ctx, clinicID, d.PatientID)
	if err != nil {
		return err
	}
	if !ok {
		fields["patient_id"] = "Paciente não encontrado"
	}
	u, err := s.users.Get(ctx, clinicID, d.DentistID)
	if err != nil && !errors.Is(err, users.ErrUserNotFound) {
		return err
	}
	if err != nil || u.Role != auth.Dentist || !u.Active {
		fields["dentist_id"] = "Dentista não encontrado ou inativo"
	}
	return nil
}

// priceItems monta os itens com o preço atual do catálogo, na ordem do
// pedido. O erro de um item entra em fields como "items[i].<campo>".
func (s *Service) priceItems(ctx context.Context, clinicID uuid.UUID, in []ItemData, fields map[string]string) ([]Item, error) {
	catalog := map[uuid.UUID]*procedures.Procedure{} // nil: não encontrado
	items := make([]Item, 0, len(in))
	for i, it := range in {
		field := func(name string) string { return fmt.Sprintf("items[%d].%s", i, name) }
		proc, seen := catalog[it.ProcedureID]
		if !seen {
			p, err := s.procedures.Get(ctx, clinicID, it.ProcedureID)
			switch {
			case err == nil:
				proc = &p
			case !errors.Is(err, procedures.ErrProcedureNotFound):
				return nil, err
			}
			catalog[it.ProcedureID] = proc
		}
		if proc == nil {
			fields[field("procedure_id")] = "Procedimento não encontrado"
			continue
		}
		tooth := Clean(it.Tooth)
		if tooth != nil && !ValidTooth(*tooth) {
			fields[field("tooth")] = "Dente inválido (notação FDI, ex.: 16)"
		}
		lt, ok := lineTotal(it.Quantity, proc.PriceCents, it.DiscountCents)
		if !ok {
			fields[field("discount_cents")] = "Não pode ser maior que o valor do item"
		}
		desc := proc.Name
		if d := Clean(it.Description); d != nil {
			desc = *d
		}
		items = append(items, Item{
			ProcedureID: proc.ID, Description: desc, Tooth: tooth, Quantity: it.Quantity,
			UnitPriceCents: proc.PriceCents, DiscountCents: it.DiscountCents, TotalCents: lt,
		})
	}
	return items, nil
}
