package visitcharges

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/jardelkuhnen/odontoluna/api/internal/appointments"
	"github.com/jardelkuhnen/odontoluna/api/internal/db"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/br"
)

type Repository struct {
	q *db.Queries
}

func NewRepository(q *db.Queries) *Repository {
	return &Repository{q: q}
}

// Locked é o que as regras leem da cobrança travada.
type Locked struct {
	ID                       uuid.UUID
	Status                   Status
	AmountCents              br.Cents
	DiscountCents            br.Cents
	PaidCents, RefundedCents br.Cents
}

func (r *Repository) ledger(ctx context.Context, clinicID, id uuid.UUID, l Locked) (Locked, error) {
	row, err := r.q.VisitChargeLedger(ctx, db.VisitChargeLedgerParams{ClinicID: clinicID, VisitChargeID: &id})
	l.PaidCents, l.RefundedCents = br.Cents(row.PaidCents), br.Cents(row.RefundedCents)
	return l, err
}

// Lock trava a cobrança até o fim da transação e devolve o recebido;
// inexistente ou de outra clínica é ErrChargeNotFound.
func (r *Repository) Lock(ctx context.Context, clinicID, id uuid.UUID) (Locked, error) {
	row, err := r.q.LockVisitCharge(ctx, db.LockVisitChargeParams{ID: id, ClinicID: clinicID})
	if errors.Is(err, pgx.ErrNoRows) {
		return Locked{}, ErrChargeNotFound
	}
	if err != nil {
		return Locked{}, err
	}
	return r.ledger(ctx, clinicID, id, Locked{
		ID: row.ID, Status: Status(row.Status), AmountCents: br.Cents(row.AmountCents), DiscountCents: br.Cents(row.DiscountCents),
	})
}

// LockBySession trava a cobrança ativa da sessão; sem cobrança ativa devolve
// ok falso.
func (r *Repository) LockBySession(ctx context.Context, clinicID, sessionID uuid.UUID) (l Locked, ok bool, err error) {
	row, err := r.q.LockActiveChargeOfSession(ctx, db.LockActiveChargeOfSessionParams{ClinicID: clinicID, SessionID: &sessionID})
	if errors.Is(err, pgx.ErrNoRows) {
		return Locked{}, false, nil
	}
	if err != nil {
		return Locked{}, false, err
	}
	l, err = r.ledger(ctx, clinicID, row.ID, Locked{
		ID: row.ID, Status: Status(row.Status), AmountCents: br.Cents(row.AmountCents), DiscountCents: br.Cents(row.DiscountCents),
	})
	return l, true, err
}

func (r *Repository) ActiveExists(ctx context.Context, clinicID, sessionID uuid.UUID) (bool, error) {
	return r.q.ActiveChargeExists(ctx, db.ActiveChargeExistsParams{ClinicID: clinicID, SessionID: &sessionID})
}

func (r *Repository) Insert(ctx context.Context, clinicID uuid.UUID, c NewCharge) error {
	_, err := r.q.InsertVisitCharge(ctx, db.InsertVisitChargeParams{
		ClinicID: clinicID, PatientID: c.PatientID, Kind: string(c.Kind), PlanID: c.PlanID, ItemID: c.ItemID,
		SessionID: c.SessionID, ProcedureID: c.ProcedureID, AppointmentID: c.AppointmentID,
		AmountCents: int64(c.AmountCents), ChargeDate: c.ChargeDate,
	})
	return err
}

// ProcedureChargeExists diz se a consulta já tem cobrança ativa de procedimento avulso.
func (r *Repository) ProcedureChargeExists(ctx context.Context, clinicID, appointmentID uuid.UUID) (bool, error) {
	return r.q.ActiveProcedureChargeExists(ctx, db.ActiveProcedureChargeExistsParams{ClinicID: clinicID, AppointmentID: appointmentID})
}

// LockByAppointment trava as cobranças ativas de procedimento avulso da consulta.
func (r *Repository) LockByAppointment(ctx context.Context, clinicID, appointmentID uuid.UUID) ([]Locked, error) {
	rows, err := r.q.LockActiveProcedureChargesOfAppointment(ctx, db.LockActiveProcedureChargesOfAppointmentParams{
		ClinicID: clinicID, AppointmentID: appointmentID,
	})
	if err != nil {
		return nil, err
	}
	out := make([]Locked, len(rows))
	for i, row := range rows {
		out[i], err = r.ledger(ctx, clinicID, row.ID, Locked{
			ID: row.ID, Status: Status(row.Status), AmountCents: br.Cents(row.AmountCents), DiscountCents: br.Cents(row.DiscountCents),
		})
		if err != nil {
			return nil, err
		}
	}
	return out, nil
}

// balances devolve o saldo dos itens de orçamento avulso aceito do paciente,
// do orçamento mais antigo ao mais novo, sem os esgotados.
func (r *Repository) balances(ctx context.Context, clinicID, patientID uuid.UUID) ([]balance, error) {
	rows, err := r.q.ListQuoteItemBalances(ctx, db.ListQuoteItemBalancesParams{ClinicID: clinicID, PatientID: patientID})
	if err != nil {
		return nil, err
	}
	var out []balance
	for _, row := range rows {
		if h := hundredths(row.Remaining); h > 0 {
			out = append(out, balance{QuoteItemID: row.QuoteItemID, QuoteID: row.QuoteID, QuoteNumber: row.QuoteNumber, ProcedureID: row.ProcedureID, Hundredths: h})
		}
	}
	return out, nil
}

// CoverProcedures vincula, na transação do repository, as linhas da consulta
// aos itens de orçamento avulso aceito do paciente, consumindo o saldo. O
// que passa do saldo vira linha própria, sem vínculo, a cobrar. Os orçamentos
// ficam travados até o fim da transação.
func (r *Repository) CoverProcedures(ctx context.Context, clinicID, patientID, appointmentID uuid.UUID) error {
	rows, err := r.q.ListUncoveredProcedureLines(ctx, db.ListUncoveredProcedureLinesParams{ClinicID: clinicID, AppointmentID: appointmentID})
	if err != nil || len(rows) == 0 {
		return err
	}
	if _, err := r.q.LockPatientQuotes(ctx, db.LockPatientQuotesParams{ClinicID: clinicID, PatientID: patientID}); err != nil {
		return err
	}
	bal, err := r.balances(ctx, clinicID, patientID)
	if err != nil {
		return err
	}
	lines := make([]line, len(rows))
	for i, row := range rows {
		lines[i] = line{ID: row.ID, ProcedureID: row.ProcedureID, CreatedBy: row.CreatedBy, Hundredths: hundredths(row.Quantity)}
	}
	for i, pieces := range allocate(lines, bal) {
		if pieces[0].QuoteItemID == nil {
			continue // nada coberto: a linha segue inteira, a cobrar
		}
		l := lines[i]
		if err := r.q.SetProcedureLineCoverage(ctx, db.SetProcedureLineCoverageParams{
			ID: l.ID, ClinicID: clinicID, Quantity: fromHundredths(pieces[0].Hundredths), QuoteItemID: pieces[0].QuoteItemID,
		}); err != nil {
			return err
		}
		for _, p := range pieces[1:] {
			if err := r.q.InsertProcedureLinePiece(ctx, db.InsertProcedureLinePieceParams{
				ClinicID: clinicID, AppointmentID: appointmentID, ProcedureID: l.ProcedureID, QuoteItemID: p.QuoteItemID,
				Quantity: fromHundredths(p.Hundredths), CreatedBy: l.CreatedBy,
			}); err != nil {
				return err
			}
		}
	}
	return nil
}

// UncoverProcedures desfaz os vínculos da consulta com orçamentos, devolvendo o saldo.
func (r *Repository) UncoverProcedures(ctx context.Context, clinicID, appointmentID uuid.UUID) error {
	return r.q.ClearProcedureCoverage(ctx, db.ClearProcedureCoverageParams{ClinicID: clinicID, AppointmentID: appointmentID})
}

// Preview mostra, linha a linha, o que a conclusão da consulta cobraria ou
// por que não cobraria. Não grava nada.
func (r *Repository) Preview(ctx context.Context, clinicID, appointmentID uuid.UUID) ([]PreviewItem, error) {
	patientID, err := r.q.GetAppointmentPatient(ctx, db.GetAppointmentPatientParams{ID: appointmentID, ClinicID: clinicID})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, appointments.ErrAppointmentNotFound
	}
	if err != nil {
		return nil, err
	}
	rows, err := r.q.ListProcedureLinesForPreview(ctx, db.ListProcedureLinesForPreviewParams{ClinicID: clinicID, AppointmentID: appointmentID})
	if err != nil {
		return nil, err
	}
	bal, err := r.balances(ctx, clinicID, patientID)
	if err != nil {
		return nil, err
	}
	// As linhas ainda sem cobertura são repartidas entre os saldos, como na conclusão.
	var open []line
	for _, row := range rows {
		if row.PlanItemID == nil && row.QuoteID == nil {
			open = append(open, line{ID: row.ID, ProcedureID: row.ProcedureID, Hundredths: hundredths(row.Quantity)})
		}
	}
	split := map[uuid.UUID][]piece{}
	for i, pieces := range allocate(open, bal) {
		split[open[i].ID] = pieces
	}
	var out []PreviewItem
	for _, row := range rows {
		it := PreviewItem{ProcedureID: row.ProcedureID, ProcedureName: row.ProcedureName}
		switch {
		case row.PlanItemID != nil:
			out = append(out, previewCovered(it, CoveredByPlan, nil, row.Quantity))
		case row.QuoteID != nil:
			out = append(out, previewCovered(it, CoveredByQuote, &previewQuote{id: *row.QuoteID, number: *row.QuoteNumber}, row.Quantity))
		default:
			for _, p := range split[row.ID] {
				if p.QuoteItemID != nil {
					out = append(out, previewCovered(it, CoveredByQuote, &previewQuote{id: *p.QuoteID, number: p.QuoteNumber}, fromHundredths(p.Hundredths)))
					continue
				}
				it.Quantity = fromHundredths(p.Hundredths)
				it.AmountCents = lineAmount(row.PriceCents, it.Quantity)
				out = append(out, it)
			}
		}
	}
	return out, nil
}

// Chargeable são as linhas da consulta que geram cobrança de procedimento avulso.
func (r *Repository) Chargeable(ctx context.Context, clinicID, patientID, appointmentID uuid.UUID) ([]NewCharge, error) {
	rows, err := r.q.ListChargeableProcedures(ctx, db.ListChargeableProceduresParams{
		ClinicID: clinicID, AppointmentID: appointmentID,
	})
	if err != nil {
		return nil, err
	}
	out := make([]NewCharge, len(rows))
	for i, row := range rows {
		out[i] = NewCharge{
			Kind: KindProcedure, PatientID: patientID, AppointmentID: appointmentID, ProcedureID: row.ProcedureID,
			AmountCents: lineAmount(row.PriceCents, row.Quantity),
		}
	}
	return out, nil
}

func (r *Repository) SetStatus(ctx context.Context, clinicID, id uuid.UUID, s Status) error {
	return r.q.SetVisitChargeStatus(ctx, db.SetVisitChargeStatusParams{ID: id, ClinicID: clinicID, Status: string(s)})
}

// SetDiscount grava o desconto. O motivo só fica gravado com desconto (o
// banco exige os dois juntos); zerar o desconto limpa o motivo.
func (r *Repository) SetDiscount(ctx context.Context, clinicID, id, by uuid.UUID, discount br.Cents, reason string, s Status) error {
	return r.q.SetVisitChargeDiscount(ctx, db.SetVisitChargeDiscountParams{
		ID: id, ClinicID: clinicID, DiscountCents: int64(discount), DiscountReason: discountReason(discount, reason),
		DiscountedBy: &by, Status: string(s),
	})
}

// discountReason devolve o motivo a gravar: nenhum quando não há desconto.
func discountReason(discount br.Cents, reason string) *string {
	if discount == 0 {
		return nil
	}
	return &reason
}

func (r *Repository) Cancel(ctx context.Context, clinicID, id uuid.UUID, reason string) error {
	return r.q.CancelVisitCharge(ctx, db.CancelVisitChargeParams{ID: id, ClinicID: clinicID, CancelReason: &reason})
}

func (r *Repository) Get(ctx context.Context, clinicID, id uuid.UUID) (Charge, error) {
	row, err := r.q.GetVisitCharge(ctx, db.GetVisitChargeParams{ID: id, ClinicID: clinicID})
	if errors.Is(err, pgx.ErrNoRows) {
		return Charge{}, ErrChargeNotFound
	}
	if err != nil {
		return Charge{}, err
	}
	return toModel(db.ListVisitChargesRow(row)), nil
}

func (r *Repository) List(ctx context.Context, clinicID uuid.UUID, f ListFilter) ([]Charge, error) {
	var status *string
	if f.Status != nil {
		s := string(*f.Status)
		status = &s
	}
	rows, err := r.q.ListVisitCharges(ctx, db.ListVisitChargesParams{ClinicID: clinicID, PatientID: f.PatientID, PlanID: f.PlanID, Status: status})
	if err != nil {
		return nil, err
	}
	out := make([]Charge, len(rows))
	for i, row := range rows {
		out[i] = toModel(row)
	}
	return out, nil
}

// toModel converte a linha (a de GetVisitCharge tem os mesmos campos) em Charge.
func toModel(c db.ListVisitChargesRow) Charge {
	s := Status(c.Status)
	amount, discount, paid, refunded := br.Cents(c.AmountCents), br.Cents(c.DiscountCents), br.Cents(c.PaidCents), br.Cents(c.RefundedCents)
	return Charge{
		ID: c.ID, ClinicID: c.ClinicID, PatientID: c.PatientID, PatientName: c.PatientName, Kind: Kind(c.Kind), PlanID: c.PlanID, ItemID: c.ItemID,
		ProcedureID: c.ProcedureID, ProcedureName: c.ProcedureName,
		SessionID: c.SessionID, AppointmentID: c.AppointmentID, AmountCents: amount,
		DiscountCents: discount, DiscountReason: c.DiscountReason, ChargeDate: c.ChargeDate,
		Status: s, CancelledAt: c.CancelledAt, CancelReason: c.CancelReason,
		PaidCents: paid, RefundedCents: refunded, DueCents: dueCents(s, amount, discount, paid, refunded),
		CreatedAt: c.CreatedAt,
	}
}
