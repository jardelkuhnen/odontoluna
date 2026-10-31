package treatmentplans

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/jardelkuhnen/odontoluna/api/internal/db"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/br"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/httpx"
)

type Repository struct {
	q *db.Queries
}

func NewRepository(q *db.Queries) *Repository {
	return &Repository{q: q}
}

// LockNumbering serializa a criação de planos da clínica até o fim da
// transação; chame antes de Create.
func (r *Repository) LockNumbering(ctx context.Context, clinicID uuid.UUID) error {
	return r.q.LockPlanNumbering(ctx, clinicID)
}

// Create grava o plano com o próximo número da clínica e devolve o id.
func (r *Repository) Create(ctx context.Context, clinicID uuid.UUID, d Data) (uuid.UUID, error) {
	return r.q.CreatePlan(ctx, db.CreatePlanParams{
		ClinicID: clinicID, PatientID: d.PatientID, DentistID: d.DentistID,
		Title: d.Title, Kind: string(d.Kind), Notes: d.Notes,
		MaintenanceIntervalDays: d.MaintenanceIntervalDays,
	})
}

// Lock trava o plano até o fim da transação e devolve o estado atual (sem
// os nomes nem os itens); inexistente ou de outra clínica é ErrPlanNotFound.
func (r *Repository) Lock(ctx context.Context, clinicID, id uuid.UUID) (Plan, error) {
	p, err := r.q.LockPlan(ctx, db.LockPlanParams{ID: id, ClinicID: clinicID})
	if errors.Is(err, pgx.ErrNoRows) {
		return Plan{}, ErrPlanNotFound
	}
	if err != nil {
		return Plan{}, err
	}
	return Plan{
		ID: p.ID, ClinicID: p.ClinicID, PatientID: p.PatientID, DentistID: p.DentistID,
		Status: Status(p.Status), CloseReason: reason(p.CloseReason),
		MaintenanceIntervalDays: p.MaintenanceIntervalDays,
	}, nil
}

func (r *Repository) Update(ctx context.Context, clinicID, id uuid.UUID, d Data) error {
	return r.q.UpdatePlan(ctx, db.UpdatePlanParams{
		ID: id, ClinicID: clinicID, DentistID: d.DentistID, Title: d.Title, Kind: string(d.Kind), Notes: d.Notes,
		MaintenanceIntervalDays: d.MaintenanceIntervalDays,
	})
}

func (r *Repository) SetStatus(ctx context.Context, clinicID, id uuid.UUID, s Status, why *CloseReason) error {
	var rs *string
	if why != nil {
		v := string(*why)
		rs = &v
	}
	return r.q.SetPlanStatus(ctx, db.SetPlanStatusParams{ID: id, ClinicID: clinicID, Status: string(s), CloseReason: rs})
}

// Get devolve o plano com os itens e o histórico de preço; inexistente ou de
// outra clínica é ErrPlanNotFound. today define o preço vigente da manutenção.
func (r *Repository) Get(ctx context.Context, clinicID, id uuid.UUID, today time.Time) (Plan, error) {
	row, err := r.q.GetPlan(ctx, db.GetPlanParams{ID: id, ClinicID: clinicID})
	if errors.Is(err, pgx.ErrNoRows) {
		return Plan{}, ErrPlanNotFound
	}
	if err != nil {
		return Plan{}, err
	}
	p := Plan{
		ID: row.ID, ClinicID: row.ClinicID, Number: row.Number, PatientID: row.PatientID, PatientName: row.PatientName,
		DentistID: row.DentistID, DentistName: row.DentistName, Title: row.Title, Kind: Kind(row.Kind), Notes: row.Notes,
		Status: Status(row.Status), CloseReason: reason(row.CloseReason), CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt,
		MaintenanceIntervalDays: row.MaintenanceIntervalDays,
	}
	p.Items, err = r.Items(ctx, clinicID, id, today)
	return p, err
}

// Items devolve os itens na ordem do plano, com preço vigente em today e
// histórico das manutenções.
func (r *Repository) Items(ctx context.Context, clinicID, planID uuid.UUID, today time.Time) ([]Item, error) {
	rows, err := r.q.ListPlanItems(ctx, db.ListPlanItemsParams{ClinicID: clinicID, PlanID: planID})
	if err != nil {
		return nil, err
	}
	history, err := r.q.ListPlanMaintenancePrices(ctx, db.ListPlanMaintenancePricesParams{ClinicID: clinicID, PlanID: planID})
	if err != nil {
		return nil, err
	}
	prices := map[uuid.UUID][]Price{}
	for _, h := range history {
		prices[h.ItemID] = append(prices[h.ItemID], Price{ID: h.ID, PriceCents: br.Cents(h.PriceCents), StartsOn: h.StartsOn})
	}
	progress, err := r.q.PlanSessionProgress(ctx, db.PlanSessionProgressParams{ClinicID: clinicID, PlanID: planID})
	if err != nil {
		return nil, err
	}
	done := make(map[uuid.UUID]db.PlanSessionProgressRow, len(progress))
	for _, p := range progress {
		done[p.ItemID] = p
	}
	out := make([]Item, len(rows))
	for i, it := range rows {
		out[i] = Item{
			ID: it.ID, ProcedureID: it.ProcedureID, DentistID: it.DentistID, Type: ItemType(it.ItemType),
			Description: it.Description, Tooth: it.Tooth, Position: it.Position, Done: it.Status == "done",
			Sessions: deref(it.Sessions), UnitPriceCents: br.Cents(deref(it.UnitPriceCents)),
			DiscountCents: br.Cents(deref(it.DiscountCents)), TotalCents: br.Cents(deref(it.TotalCents)),
			IntervalDays: deref(it.IntervalDays),
		}
		if p, ok := done[it.ID]; ok {
			out[i].SessionsDone, out[i].LastSessionAt = int32(p.Done), &p.LastAt
		}
		if out[i].Type == ItemMaintenance {
			out[i].Prices = prices[it.ID]
			out[i].CurrentPriceCents, _ = priceOn(out[i].Prices, today)
		}
	}
	return out, nil
}

// Item devolve um item do plano; inexistente é ErrItemNotFound.
func (r *Repository) Item(ctx context.Context, clinicID, planID, id uuid.UUID) (Item, error) {
	it, err := r.q.GetPlanItem(ctx, db.GetPlanItemParams{ID: id, ClinicID: clinicID, PlanID: planID})
	if errors.Is(err, pgx.ErrNoRows) {
		return Item{}, ErrItemNotFound
	}
	if err != nil {
		return Item{}, err
	}
	return Item{ID: it.ID, Type: ItemType(it.ItemType), ProcedureID: it.ProcedureID}, nil
}

// LockItem trava o item do plano até o fim da transação (serializa sessões e
// reajustes do item); inexistente é ErrItemNotFound.
func (r *Repository) LockItem(ctx context.Context, clinicID, planID, id uuid.UUID) (Item, error) {
	it, err := r.q.LockPlanItem(ctx, db.LockPlanItemParams{ID: id, ClinicID: clinicID, PlanID: planID})
	if errors.Is(err, pgx.ErrNoRows) {
		return Item{}, ErrItemNotFound
	}
	if err != nil {
		return Item{}, err
	}
	return Item{ID: it.ID, ProcedureID: it.ProcedureID, Type: ItemType(it.ItemType), Sessions: deref(it.Sessions), Done: it.Status == "done"}, nil
}

func (r *Repository) SetItemDone(ctx context.Context, clinicID, id uuid.UUID, done bool) error {
	status := "pending"
	if done {
		status = "done"
	}
	return r.q.SetPlanItemStatus(ctx, db.SetPlanItemStatusParams{ID: id, ClinicID: clinicID, Status: status})
}

func (r *Repository) PriceExists(ctx context.Context, clinicID, itemID uuid.UUID, startsOn time.Time) (bool, error) {
	return r.q.MaintenancePriceExists(ctx, db.MaintenancePriceExistsParams{ClinicID: clinicID, ItemID: itemID, StartsOn: startsOn})
}

// DeletePrice apaga o reajuste que começa depois de today. Reajuste que não
// existe no item é ErrPriceNotFound; o que já começou é ErrPriceStarted.
func (r *Repository) DeletePrice(ctx context.Context, clinicID, planID, itemID, id uuid.UUID, today time.Time) error {
	_, err := r.q.DeleteMaintenancePrice(ctx, db.DeleteMaintenancePriceParams{
		ID: id, ClinicID: clinicID, ItemID: itemID, PlanID: planID, Today: today,
	})
	if !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	exists, err := r.q.MaintenancePriceInPlan(ctx, db.MaintenancePriceInPlanParams{ID: id, ClinicID: clinicID, ItemID: itemID, PlanID: planID})
	if err != nil {
		return err
	}
	if !exists {
		return ErrPriceNotFound
	}
	return ErrPriceStarted
}

func (r *Repository) SessionExists(ctx context.Context, clinicID, itemID, appointmentID uuid.UUID) (bool, error) {
	return r.q.PlanSessionExists(ctx, db.PlanSessionExistsParams{ClinicID: clinicID, ItemID: itemID, AppointmentID: appointmentID})
}

func (r *Repository) CountSessions(ctx context.Context, clinicID, itemID uuid.UUID) (int32, error) {
	n, err := r.q.CountItemSessions(ctx, db.CountItemSessionsParams{ClinicID: clinicID, ItemID: itemID})
	return int32(n), err
}

func (r *Repository) InsertSession(ctx context.Context, clinicID uuid.UUID, s Session) (Session, error) {
	row, err := r.q.InsertPlanSession(ctx, db.InsertPlanSessionParams{
		ClinicID: clinicID, ItemID: s.ItemID, AppointmentID: s.AppointmentID,
		PerformedBy: s.PerformedBy, PerformedAt: s.PerformedAt,
	})
	return toSession(row), err
}

// DeleteSession apaga a sessão do plano e devolve o item e a consulta dela;
// inexistente é ErrSessionNotFound.
func (r *Repository) DeleteSession(ctx context.Context, clinicID, planID, id uuid.UUID) (Session, error) {
	row, err := r.q.DeletePlanSession(ctx, db.DeletePlanSessionParams{ID: id, ClinicID: clinicID, PlanID: planID})
	if errors.Is(err, pgx.ErrNoRows) {
		return Session{}, ErrSessionNotFound
	}
	return Session{ID: id, ItemID: row.ItemID, AppointmentID: row.AppointmentID}, err
}

// Sessions devolve as sessões do plano, da mais antiga à mais nova; com
// appointmentID, só as dessa consulta.
func (r *Repository) Sessions(ctx context.Context, clinicID, planID uuid.UUID, appointmentID *uuid.UUID) ([]Session, error) {
	rows, err := r.q.ListPlanSessions(ctx, db.ListPlanSessionsParams{ClinicID: clinicID, PlanID: planID, AppointmentID: appointmentID})
	if err != nil {
		return nil, err
	}
	out := make([]Session, len(rows))
	for i, row := range rows {
		out[i] = toSession(row)
	}
	return out, nil
}

func toSession(s db.TreatmentPlanSession) Session {
	return Session{ID: s.ID, ItemID: s.ItemID, AppointmentID: s.AppointmentID, PerformedBy: s.PerformedBy, PerformedAt: s.PerformedAt}
}

// InsertItem grava o item no fim do plano e devolve o id.
func (r *Repository) InsertItem(ctx context.Context, clinicID, planID uuid.UUID, it Item) (uuid.UUID, error) {
	pos, err := r.q.NextItemPosition(ctx, db.NextItemPositionParams{ClinicID: clinicID, PlanID: planID})
	if err != nil {
		return uuid.Nil, err
	}
	p := db.InsertPlanItemParams{
		ClinicID: clinicID, PlanID: planID, ProcedureID: it.ProcedureID, DentistID: it.DentistID,
		ItemType: string(it.Type), Description: it.Description, Tooth: it.Tooth, Position: pos,
	}
	fillItem(&p.Sessions, &p.UnitPriceCents, &p.DiscountCents, &p.TotalCents, &p.IntervalDays, it)
	return r.q.InsertPlanItem(ctx, p)
}

func (r *Repository) UpdateItem(ctx context.Context, clinicID, planID uuid.UUID, it Item) error {
	p := db.UpdatePlanItemParams{
		ID: it.ID, ClinicID: clinicID, PlanID: planID, ProcedureID: it.ProcedureID, DentistID: it.DentistID,
		Description: it.Description, Tooth: it.Tooth,
	}
	fillItem(&p.Sessions, &p.UnitPriceCents, &p.DiscountCents, &p.TotalCents, &p.IntervalDays, it)
	return r.q.UpdatePlanItem(ctx, p)
}

// DeleteItem apaga o item; inexistente é ErrItemNotFound.
func (r *Repository) DeleteItem(ctx context.Context, clinicID, planID, id uuid.UUID) error {
	n, err := r.q.DeletePlanItem(ctx, db.DeletePlanItemParams{ID: id, ClinicID: clinicID, PlanID: planID})
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrItemNotFound
	}
	return nil
}

// InsertPrice grava uma linha do histórico de preço da manutenção.
func (r *Repository) InsertPrice(ctx context.Context, clinicID, itemID uuid.UUID, price br.Cents, startsOn time.Time, by uuid.UUID) error {
	return r.q.InsertMaintenancePrice(ctx, db.InsertMaintenancePriceParams{
		ClinicID: clinicID, ItemID: itemID, PriceCents: int64(price), StartsOn: startsOn, CreatedBy: &by,
	})
}

// QuotedItems devolve os ids dos itens que já constam de orçamento aceito.
func (r *Repository) QuotedItems(ctx context.Context, clinicID, planID uuid.UUID) (map[uuid.UUID]bool, error) {
	ids, err := r.q.PlanItemsInAcceptedQuote(ctx, db.PlanItemsInAcceptedQuoteParams{ClinicID: clinicID, PlanID: &planID})
	if err != nil {
		return nil, err
	}
	out := make(map[uuid.UUID]bool, len(ids))
	for _, id := range ids {
		out[id] = true
	}
	return out, nil
}

func (r *Repository) HasAcceptedQuote(ctx context.Context, clinicID, planID uuid.UUID) (bool, error) {
	return r.q.PlanHasAcceptedQuote(ctx, db.PlanHasAcceptedQuoteParams{ClinicID: clinicID, PlanID: &planID})
}

func (r *Repository) HasOpenQuote(ctx context.Context, clinicID, planID uuid.UUID) (bool, error) {
	return r.q.PlanHasOpenQuote(ctx, db.PlanHasOpenQuoteParams{ClinicID: clinicID, PlanID: &planID})
}

// List devolve a página de planos, do número mais novo para o mais antigo,
// sem itens, e o total.
func (r *Repository) List(ctx context.Context, clinicID uuid.UUID, f ListFilter) ([]Plan, int64, error) {
	var status *string
	if f.Status != nil {
		s := string(*f.Status)
		status = &s
	}
	total, err := r.q.CountPlans(ctx, db.CountPlansParams{ClinicID: clinicID, PatientID: f.PatientID, Status: status})
	if err != nil {
		return nil, 0, err
	}
	rows, err := r.q.ListPlans(ctx, db.ListPlansParams{
		ClinicID: clinicID, PatientID: f.PatientID, Status: status,
		PageLimit: f.Page.Limit(), PageOffset: f.Page.Offset(),
	})
	if err != nil {
		return nil, 0, err
	}
	out := make([]Plan, len(rows))
	for i, row := range rows {
		out[i] = Plan{
			ID: row.ID, ClinicID: row.ClinicID, Number: row.Number, PatientID: row.PatientID, PatientName: row.PatientName,
			DentistID: row.DentistID, DentistName: row.DentistName, Title: row.Title, Kind: Kind(row.Kind), Notes: row.Notes,
			Status: Status(row.Status), CloseReason: reason(row.CloseReason), CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt,
			MaintenanceIntervalDays: row.MaintenanceIntervalDays,
		}
	}
	return out, total, nil
}

// fillItem preenche os campos do item que dependem do tipo: o que não vale
// para o tipo vai nulo (a tabela exige).
func fillItem(sessions **int32, unit, discount, total **int64, interval **int32, it Item) {
	if it.Type == ItemMaintenance {
		*interval = &it.IntervalDays
		return
	}
	u, d, t := int64(it.UnitPriceCents), int64(it.DiscountCents), int64(it.TotalCents)
	*sessions, *unit, *discount, *total = &it.Sessions, &u, &d, &t
}

func reason(s *string) *CloseReason {
	if s == nil {
		return nil
	}
	r := CloseReason(*s)
	return &r
}

func deref[T any](p *T) T {
	var zero T
	if p == nil {
		return zero
	}
	return *p
}

// MaintenanceSession é uma sessão de manutenção e o plano a que pertence.
type MaintenanceSession struct {
	Session
	PlanID uuid.UUID
}

// MaintenanceSessions devolve as sessões de manutenção feitas na consulta.
func (r *Repository) MaintenanceSessions(ctx context.Context, clinicID, appointmentID uuid.UUID) ([]MaintenanceSession, error) {
	rows, err := r.q.ListMaintenanceSessionsOfAppointment(ctx, db.ListMaintenanceSessionsOfAppointmentParams{ClinicID: clinicID, AppointmentID: appointmentID})
	if err != nil {
		return nil, err
	}
	out := make([]MaintenanceSession, len(rows))
	for i, row := range rows {
		out[i] = MaintenanceSession{
			Session: Session{ID: row.ID, ItemID: row.ItemID, AppointmentID: row.AppointmentID, PerformedBy: row.PerformedBy, PerformedAt: row.PerformedAt},
			PlanID:  row.PlanID,
		}
	}
	return out, nil
}

// PendingMaintenance devolve a página dos planos ativos de ortodontia sem
// manutenção em aberto (visita mais antiga primeiro) e o total.
func (r *Repository) PendingMaintenance(ctx context.Context, clinicID uuid.UUID, p httpx.Pagination) ([]PendingPlan, int64, error) {
	total, err := r.q.CountPendingMaintenancePlans(ctx, clinicID)
	if err != nil {
		return nil, 0, err
	}
	rows, err := r.q.ListPendingMaintenancePlans(ctx, db.ListPendingMaintenancePlansParams{
		ClinicID: clinicID, PageLimit: p.Limit(), PageOffset: p.Offset(),
	})
	if err != nil {
		return nil, 0, err
	}
	out := make([]PendingPlan, len(rows))
	for i, row := range rows {
		out[i].Plan = Plan{
			ID: row.ID, ClinicID: row.ClinicID, Number: row.Number, PatientID: row.PatientID, PatientName: row.PatientName,
			DentistID: row.DentistID, DentistName: row.DentistName, Title: row.Title, Kind: Kind(row.Kind),
			Status: Status(row.Status), MaintenanceIntervalDays: row.MaintenanceIntervalDays,
		}
		if t, ok := row.LastVisitAt.(time.Time); ok {
			out[i].LastVisitAt = &t
		}
	}
	return out, total, nil
}
