package treatmentplans

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/jardelkuhnen/odontoluna/api/internal/appointments"
	"github.com/jardelkuhnen/odontoluna/api/internal/db"
	"github.com/jardelkuhnen/odontoluna/api/internal/patients"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/auth"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/br"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/database"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/httpx"
	"github.com/jardelkuhnen/odontoluna/api/internal/procedures"
	"github.com/jardelkuhnen/odontoluna/api/internal/quotes"
	"github.com/jardelkuhnen/odontoluna/api/internal/users"
	"github.com/jardelkuhnen/odontoluna/api/internal/visitcharges"
)

type Service struct {
	pool       *pgxpool.Pool
	repo       *Repository
	patients   *patients.Service
	procedures *procedures.Service
	users      *users.Service
	quotes     *quotes.Service
	appts      *appointments.Service
	charges    *visitcharges.Service
}

func NewService(pool *pgxpool.Pool, repo *Repository, patients *patients.Service, procedures *procedures.Service, users *users.Service, quotes *quotes.Service, appts *appointments.Service, charges *visitcharges.Service) *Service {
	return &Service{pool: pool, repo: repo, patients: patients, procedures: procedures, users: users, quotes: quotes, appts: appts, charges: charges}
}

// List devolve a página de planos (sem itens) e o total.
func (s *Service) List(ctx context.Context, clinicID uuid.UUID, f ListFilter) ([]Plan, int64, error) {
	return s.repo.List(ctx, clinicID, f)
}

// Get devolve o plano com os itens; o preço vigente da manutenção é o de
// hoje (now no fuso da clínica). Inexistente ou de outra clínica é
// ErrPlanNotFound.
func (s *Service) Get(ctx context.Context, clinicID, id uuid.UUID, now time.Time) (Plan, error) {
	p, err := s.repo.Get(ctx, clinicID, id, today(now))
	if err != nil {
		return Plan{}, err
	}
	open, err := s.appts.OpenMaintenance(ctx, clinicID, id)
	switch {
	case err == nil:
		p.NextMaintenance = &open
	case !errors.Is(err, appointments.ErrAppointmentNotFound):
		return Plan{}, err
	}
	return p, nil
}

// Create grava um plano em rascunho com o próximo número da clínica. Os
// itens têm preço copiado do catálogo; o orçamento só nasce ao confirmar.
func (s *Service) Create(ctx context.Context, clinicID, userID uuid.UUID, d Data, in []ItemData, now time.Time) (Plan, error) {
	d, fields, err := s.prepare(ctx, clinicID, d)
	if err != nil {
		return Plan{}, err
	}
	items := make([]Item, len(in))
	for i, it := range in {
		items[i], err = s.buildItem(ctx, clinicID, it, fmt.Sprintf("items[%d].", i), fields)
		if err != nil {
			return Plan{}, err
		}
	}
	if len(fields) > 0 {
		return Plan{}, httpx.ValidationError(fields)
	}
	var id uuid.UUID
	err = database.WithTx(ctx, s.pool, func(q *db.Queries) error {
		repo := NewRepository(q)
		if err := repo.LockNumbering(ctx, clinicID); err != nil {
			return err
		}
		var err error
		if id, err = repo.Create(ctx, clinicID, d); err != nil {
			return err
		}
		for _, it := range items {
			if err := s.insertItem(ctx, repo, clinicID, userID, id, it, now); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return Plan{}, err
	}
	return s.Get(ctx, clinicID, id, now)
}

// Update troca os dados do plano em rascunho; em outro estado é
// ErrNotEditable. Se já há orçamento em rascunho, ele é regenerado.
func (s *Service) Update(ctx context.Context, clinicID, id uuid.UUID, d Data, now time.Time) (Plan, error) {
	d, fields, err := s.prepare(ctx, clinicID, d)
	if err != nil {
		return Plan{}, err
	}
	if len(fields) > 0 {
		return Plan{}, httpx.ValidationError(fields)
	}
	err = s.editDraft(ctx, clinicID, id, now, func(repo *Repository, _ Plan) error {
		return repo.Update(ctx, clinicID, id, d)
	})
	if err != nil {
		return Plan{}, err
	}
	return s.Get(ctx, clinicID, id, now)
}

// AddItem acrescenta um item ao plano em rascunho ou ativo. No ativo, o
// item novo gera um orçamento complementar em rascunho (o aceito não muda).
func (s *Service) AddItem(ctx context.Context, clinicID, userID, planID uuid.UUID, in ItemData, now time.Time) (Plan, error) {
	fields := map[string]string{}
	it, err := s.buildItem(ctx, clinicID, in, "", fields)
	if err != nil {
		return Plan{}, err
	}
	if len(fields) > 0 {
		return Plan{}, httpx.ValidationError(fields)
	}
	err = database.WithTx(ctx, s.pool, func(q *db.Queries) error {
		repo := NewRepository(q)
		cur, err := repo.Lock(ctx, clinicID, planID)
		if err != nil {
			return err
		}
		if cur.Status != StatusDraft && cur.Status != StatusActive {
			return ErrNotEditable
		}
		if err := s.insertItem(ctx, repo, clinicID, userID, planID, it, now); err != nil {
			return err
		}
		return s.sync(ctx, q, repo, clinicID, cur, now, cur.Status == StatusActive)
	})
	if err != nil {
		return Plan{}, err
	}
	return s.Get(ctx, clinicID, planID, now)
}

// UpdateItem troca os dados de um item do plano em rascunho.
func (s *Service) UpdateItem(ctx context.Context, clinicID, planID, itemID uuid.UUID, in ItemData, now time.Time) (Plan, error) {
	fields := map[string]string{}
	it, err := s.buildItem(ctx, clinicID, in, "", fields)
	if err != nil {
		return Plan{}, err
	}
	if len(fields) > 0 {
		return Plan{}, httpx.ValidationError(fields)
	}
	err = s.editDraft(ctx, clinicID, planID, now, func(repo *Repository, _ Plan) error {
		cur, err := repo.Item(ctx, clinicID, planID, itemID)
		if err != nil {
			return err
		}
		if cur.Type != it.Type {
			return httpx.ValidationError(map[string]string{"item_type": "O tipo do item não pode mudar"})
		}
		it.ID = itemID
		return repo.UpdateItem(ctx, clinicID, planID, it)
	})
	if err != nil {
		return Plan{}, err
	}
	return s.Get(ctx, clinicID, planID, now)
}

// DeleteItem remove um item do plano em rascunho.
func (s *Service) DeleteItem(ctx context.Context, clinicID, planID, itemID uuid.UUID, now time.Time) (Plan, error) {
	err := s.editDraft(ctx, clinicID, planID, now, func(repo *Repository, _ Plan) error {
		return repo.DeleteItem(ctx, clinicID, planID, itemID)
	})
	if err != nil {
		return Plan{}, err
	}
	return s.Get(ctx, clinicID, planID, now)
}

// Transition aplica uma ação de estado (confirmar, concluir, encerrar,
// reabrir). reason só vale para encerrar. Confirmar gera o orçamento em
// rascunho; um plano sem itens é ErrEmptyPlan.
func (s *Service) Transition(ctx context.Context, clinicID, id uuid.UUID, a Action, reason CloseReason, now time.Time) (Plan, error) {
	err := database.WithTx(ctx, s.pool, func(q *db.Queries) error {
		repo := NewRepository(q)
		cur, err := repo.Lock(ctx, clinicID, id)
		if err != nil {
			return err
		}
		hasAccepted, err := repo.HasAcceptedQuote(ctx, clinicID, id)
		if err != nil {
			return err
		}
		status, why, err := next(cur.Status, a, reason, hasAccepted)
		if err != nil {
			return err
		}
		if a == ActionConfirm {
			items, err := repo.Items(ctx, clinicID, id, today(now))
			if err != nil {
				return err
			}
			if len(items) == 0 {
				return ErrEmptyPlan
			}
			return s.sync(ctx, q, repo, clinicID, cur, now, true)
		}
		if err := repo.SetStatus(ctx, clinicID, id, status, why); err != nil {
			return err
		}
		// Plano concluído ou encerrado não tem próxima manutenção.
		if status == StatusCompleted || status == StatusClosed {
			return s.appts.CancelMaintenance(ctx, q, clinicID, id, "Plano encerrado")
		}
		return nil
	})
	if err != nil {
		return Plan{}, err
	}
	return s.Get(ctx, clinicID, id, now)
}

// QuoteDecided é o quotes.PlanHook: leva o plano ao estado que a mudança do
// orçamento dele pede (apresentado → pendente, aceito → ativo, recusado →
// encerrado por recusa, reaberto → rascunho). Roda na transação do orçamento.
func (s *Service) QuoteDecided(ctx context.Context, q *db.Queries, clinicID, planID uuid.UUID, a quotes.Action, _ time.Time) error {
	repo := NewRepository(q)
	cur, err := repo.Lock(ctx, clinicID, planID)
	if err != nil {
		return err
	}
	status, why := quoteDecided(cur.Status, cur.CloseReason, a)
	if status == cur.Status {
		return nil
	}
	return repo.SetStatus(ctx, clinicID, planID, status, why)
}

// editDraft trava o plano, exige rascunho, aplica edit e regenera o
// orçamento em rascunho, se existir.
func (s *Service) editDraft(ctx context.Context, clinicID, id uuid.UUID, now time.Time, edit func(*Repository, Plan) error) error {
	return database.WithTx(ctx, s.pool, func(q *db.Queries) error {
		repo := NewRepository(q)
		cur, err := repo.Lock(ctx, clinicID, id)
		if err != nil {
			return err
		}
		if cur.Status != StatusDraft {
			return ErrNotEditable
		}
		if err := edit(repo, cur); err != nil {
			return err
		}
		return s.sync(ctx, q, repo, clinicID, cur, now, false)
	})
}

// sync regenera o orçamento em rascunho do plano com os itens que ainda não
// constam de orçamento aceito. Sem force, só age se já existe orçamento em
// rascunho (o orçamento nasce ao confirmar o plano, ou ao acrescentar item
// a plano ativo). A manutenção entra como linha informativa, com o preço
// vigente hoje.
func (s *Service) sync(ctx context.Context, q *db.Queries, repo *Repository, clinicID uuid.UUID, cur Plan, now time.Time, force bool) error {
	if !force {
		open, err := repo.HasOpenQuote(ctx, clinicID, cur.ID)
		if err != nil || !open {
			return err
		}
	}
	items, err := repo.Items(ctx, clinicID, cur.ID, today(now))
	if err != nil {
		return err
	}
	covered, err := repo.QuotedItems(ctx, clinicID, cur.ID)
	if err != nil {
		return err
	}
	return s.quotes.SyncPlanDraft(ctx, q, clinicID, quotes.PlanQuote{
		PlanID: cur.ID, PatientID: cur.PatientID, DentistID: cur.DentistID, Lines: quoteLines(items, covered),
	})
}

// insertItem grava o item e, na manutenção, o primeiro preço do histórico:
// o do catálogo, valendo desde hoje.
func (s *Service) insertItem(ctx context.Context, repo *Repository, clinicID, userID, planID uuid.UUID, it Item, now time.Time) error {
	id, err := repo.InsertItem(ctx, clinicID, planID, it)
	if err != nil {
		return err
	}
	if it.Type == ItemMaintenance {
		return repo.InsertPrice(ctx, clinicID, id, it.CurrentPriceCents, today(now), userID)
	}
	return nil
}

// prepare normaliza os dados do plano e confere paciente e dentista. Erros
// de campo saem em fields.
func (s *Service) prepare(ctx context.Context, clinicID uuid.UUID, d Data) (Data, map[string]string, error) {
	d.Notes = quotes.Clean(d.Notes)
	fields := map[string]string{}
	if t := quotes.Clean(&d.Title); t == nil {
		fields["title"] = "Campo obrigatório"
	} else {
		d.Title = *t
	}
	if !d.Kind.valid() {
		fields["kind"] = "Tipo inválido"
	}
	if d.MaintenanceIntervalDays == 0 {
		d.MaintenanceIntervalDays = defaultMaintenanceIntervalDays
	}
	if d.MaintenanceIntervalDays < 1 || d.MaintenanceIntervalDays > maxIntervalDays {
		fields["maintenance_interval_days"] = fmt.Sprintf("Deve estar entre 1 e %d dias", maxIntervalDays)
	}
	ok, err := s.patients.Exists(ctx, clinicID, d.PatientID)
	if err != nil {
		return d, nil, err
	}
	if !ok {
		fields["patient_id"] = "Paciente não encontrado"
	}
	if err := s.checkDentist(ctx, clinicID, d.DentistID, "dentist_id", fields); err != nil {
		return d, nil, err
	}
	return d, fields, nil
}

// checkDentist exige um usuário ativo da clínica com papel dentist; outro
// caso entra em fields[field].
func (s *Service) checkDentist(ctx context.Context, clinicID, id uuid.UUID, field string, fields map[string]string) error {
	u, err := s.users.Get(ctx, clinicID, id)
	if err != nil && !errors.Is(err, users.ErrUserNotFound) {
		return err
	}
	if err != nil || u.Role != auth.Dentist || !u.Active {
		fields[field] = "Dentista não encontrado ou inativo"
	}
	return nil
}

// buildItem valida o item e copia o preço do catálogo. Erros de campo entram
// em fields com o prefixo (ex.: "items[0].").
func (s *Service) buildItem(ctx context.Context, clinicID uuid.UUID, d ItemData, prefix string, fields map[string]string) (Item, error) {
	if d.DentistID != nil {
		if err := s.checkDentist(ctx, clinicID, *d.DentistID, prefix+"dentist_id", fields); err != nil {
			return Item{}, err
		}
	}
	proc, err := s.procedures.Get(ctx, clinicID, d.ProcedureID)
	if errors.Is(err, procedures.ErrProcedureNotFound) {
		fields[prefix+"procedure_id"] = "Procedimento não encontrado"
		return Item{}, nil
	}
	if err != nil {
		return Item{}, err
	}
	it, bad := newItem(proc, d)
	for k, v := range bad {
		fields[prefix+k] = v
	}
	return it, nil
}

// today é a data de hoje no fuso da clínica, como data sem hora (UTC).
func today(now time.Time) time.Time {
	y, m, d := now.In(br.SaoPaulo).Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

// AddPrice lança um reajuste da manutenção: uma linha nova no histórico, com
// início hoje ou depois. O orçamento aceito não muda. Plano concluído ou
// encerrado não aceita reajuste.
func (s *Service) AddPrice(ctx context.Context, clinicID, userID, planID, itemID uuid.UUID, price br.Cents, startsOn, now time.Time) (Plan, error) {
	if msg := priceStartError(startsOn, today(now)); msg != "" {
		return Plan{}, httpx.ValidationError(map[string]string{"starts_on": msg})
	}
	err := s.onItem(ctx, clinicID, planID, itemID, func(_ *db.Queries, repo *Repository, cur Plan, it Item) error {
		if cur.Status == StatusCompleted || cur.Status == StatusClosed {
			return ErrPlanFinished
		}
		if it.Type != ItemMaintenance {
			return ErrNotMaintenance
		}
		exists, err := repo.PriceExists(ctx, clinicID, itemID, startsOn)
		if err != nil {
			return err
		}
		if exists {
			return ErrPriceExists
		}
		return repo.InsertPrice(ctx, clinicID, itemID, price, startsOn, userID)
	})
	if err != nil {
		return Plan{}, err
	}
	return s.Get(ctx, clinicID, planID, now)
}

// DeletePrice apaga um reajuste que ainda não começou.
func (s *Service) DeletePrice(ctx context.Context, clinicID, planID, itemID, priceID uuid.UUID, now time.Time) (Plan, error) {
	err := s.onItem(ctx, clinicID, planID, itemID, func(_ *db.Queries, repo *Repository, _ Plan, _ Item) error {
		return repo.DeletePrice(ctx, clinicID, planID, itemID, priceID, today(now))
	})
	if err != nil {
		return Plan{}, err
	}
	return s.Get(ctx, clinicID, planID, now)
}

// RegisterSession registra uma sessão feita do item na consulta. O plano
// precisa estar ativo, a consulta ser do mesmo paciente e estar em
// atendimento ou concluída, e o item não repete na mesma consulta. O item
// fixo vira feito ao chegar às sessões previstas; depois disso não aceita
// mais sessão.
func (s *Service) RegisterSession(ctx context.Context, clinicID, userID, planID, itemID, appointmentID uuid.UUID, now time.Time) (Session, error) {
	appt, apptErr := s.appts.Get(ctx, clinicID, appointmentID)
	if apptErr != nil && !errors.Is(apptErr, appointments.ErrAppointmentNotFound) {
		return Session{}, apptErr
	}
	var out Session
	err := s.onItem(ctx, clinicID, planID, itemID, func(q *db.Queries, repo *Repository, cur Plan, it Item) error {
		if cur.Status != StatusActive {
			return ErrNotActive
		}
		if apptErr != nil {
			return httpx.ValidationError(map[string]string{"appointment_id": "Consulta não encontrada"})
		}
		if msg := sessionAppointmentError(cur.PatientID, appt.PatientID, appt.Status); msg != "" {
			return httpx.ValidationError(map[string]string{"appointment_id": msg})
		}
		done, err := repo.CountSessions(ctx, clinicID, itemID)
		if err != nil {
			return err
		}
		if itemCompleted(it.Type, done, it.Sessions) {
			return ErrItemDone
		}
		exists, err := repo.SessionExists(ctx, clinicID, itemID, appointmentID)
		if err != nil {
			return err
		}
		if exists {
			return ErrSessionExists
		}
		if out, err = repo.InsertSession(ctx, clinicID, Session{ItemID: itemID, AppointmentID: appointmentID, PerformedBy: userID, PerformedAt: now}); err != nil {
			return err
		}
		// Consulta já concluída: a cobrança da manutenção nasce na hora (em
		// atendimento, nasce quando a consulta for concluída).
		if it.Type == ItemMaintenance && appt.Status == appointments.StatusCompleted {
			if err := s.chargeSession(ctx, q, repo, clinicID, cur, out, now); err != nil {
				return err
			}
		}
		// A consulta e a sessão não divergem: a linha do que foi feito nasce na mesma transação.
		if err := s.appts.RecordSessionProcedure(ctx, q, clinicID, userID, appointmentID, out.ID, it.ProcedureID, itemID); err != nil {
			return err
		}
		if itemCompleted(it.Type, done+1, it.Sessions) {
			return repo.SetItemDone(ctx, clinicID, itemID, true)
		}
		return nil
	})
	return out, err
}

// UndoSession desfaz uma sessão registrada; o item feito volta a pendente.
// Só em plano ativo.
func (s *Service) UndoSession(ctx context.Context, clinicID, userID, planID, sessionID uuid.UUID) error {
	return database.WithTx(ctx, s.pool, func(q *db.Queries) error {
		repo := NewRepository(q)
		cur, err := repo.Lock(ctx, clinicID, planID)
		if err != nil {
			return err
		}
		if cur.Status != StatusActive {
			return ErrNotActive
		}
		// Sessão paga não se desfaz: o pagamento é estornado antes (409).
		if err := s.charges.CancelBySession(ctx, q, clinicID, sessionID, "Sessão desfeita"); err != nil {
			return err
		}
		sess, err := repo.DeleteSession(ctx, clinicID, planID, sessionID)
		if err != nil {
			return err
		}
		if err := s.appts.RemoveSessionProcedure(ctx, q, clinicID, userID, sess.AppointmentID, sessionID, sess.ItemID); err != nil {
			return err
		}
		return repo.SetItemDone(ctx, clinicID, sess.ItemID, false)
	})
}

// AppointmentStatusChanged é o appointments.StatusHook. Ao concluir a
// consulta, gera a cobrança de cada sessão de manutenção registrada nela, com
// o preço vigente hoje. Ao reabrir uma consulta concluída, cancela essas
// cobranças se ainda não foram pagas; com pagamento, é 409 (estorne o
// pagamento antes), como ao desfazer a sessão. As sessões ficam como estão:
// concluir de novo gera cobrança nova. Roda na transação da mudança de status.
func (s *Service) AppointmentStatusChanged(ctx context.Context, q *db.Queries, clinicID uuid.UUID, appt appointments.Appointment, to appointments.Status, followup *appointments.Followup, _ *appointments.Signature, now time.Time) error {
	if followup != nil {
		if err := s.scheduleFollowup(ctx, q, clinicID, appt, *followup, now); err != nil {
			return err
		}
	}
	reopened := appt.Status == appointments.StatusCompleted && to != appointments.StatusCompleted
	if to != appointments.StatusCompleted && !reopened {
		return nil
	}
	repo := NewRepository(q)
	sessions, err := repo.MaintenanceSessions(ctx, clinicID, appt.ID)
	if err != nil {
		return err
	}
	for _, ms := range sessions {
		if reopened {
			err = s.charges.CancelBySession(ctx, q, clinicID, ms.ID, "Consulta reaberta")
		} else {
			err = s.chargeSession(ctx, q, repo, clinicID, Plan{ID: ms.PlanID, PatientID: appt.PatientID}, ms.Session, now)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// chargeSession gera a cobrança da sessão de manutenção pelo preço vigente em
// today(now); o valor fica congelado na cobrança.
func (s *Service) chargeSession(ctx context.Context, q *db.Queries, repo *Repository, clinicID uuid.UUID, plan Plan, sess Session, now time.Time) error {
	day := today(now)
	items, err := repo.Items(ctx, clinicID, plan.ID, day)
	if err != nil {
		return err
	}
	for _, it := range items {
		if it.ID != sess.ItemID {
			continue
		}
		return s.charges.Create(ctx, q, clinicID, visitcharges.NewCharge{
			Kind: visitcharges.KindMaintenance, PatientID: plan.PatientID, PlanID: &plan.ID, ItemID: &it.ID, SessionID: &sess.ID,
			ProcedureID: it.ProcedureID, AppointmentID: sess.AppointmentID, AmountCents: it.CurrentPriceCents, ChargeDate: day,
		})
	}
	return ErrItemNotFound
}

// Sessions devolve as sessões do plano, opcionalmente só as de uma consulta.
func (s *Service) Sessions(ctx context.Context, clinicID, planID uuid.UUID, appointmentID *uuid.UUID) ([]Session, error) {
	if _, err := s.repo.Get(ctx, clinicID, planID, time.Time{}); err != nil {
		return nil, err
	}
	return s.repo.Sessions(ctx, clinicID, planID, appointmentID)
}

// onItem trava o plano e o item numa transação e roda fn.
func (s *Service) onItem(ctx context.Context, clinicID, planID, itemID uuid.UUID, fn func(*db.Queries, *Repository, Plan, Item) error) error {
	return database.WithTx(ctx, s.pool, func(q *db.Queries) error {
		repo := NewRepository(q)
		cur, err := repo.Lock(ctx, clinicID, planID)
		if err != nil {
			return err
		}
		it, err := repo.LockItem(ctx, clinicID, planID, itemID)
		if err != nil {
			return err
		}
		return fn(q, repo, cur, it)
	})
}
