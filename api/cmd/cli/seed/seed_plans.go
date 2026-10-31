package seed

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/jardelkuhnen/odontoluna/api/internal/appointments"
	"github.com/jardelkuhnen/odontoluna/api/internal/db"
	"github.com/jardelkuhnen/odontoluna/api/internal/inventory"
	"github.com/jardelkuhnen/odontoluna/api/internal/patients"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/br"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/httpx"
	"github.com/jardelkuhnen/odontoluna/api/internal/procedures"
	"github.com/jardelkuhnen/odontoluna/api/internal/quotes"
	"github.com/jardelkuhnen/odontoluna/api/internal/rooms"
	"github.com/jardelkuhnen/odontoluna/api/internal/treatmentplans"
	"github.com/jardelkuhnen/odontoluna/api/internal/users"
	"github.com/jardelkuhnen/odontoluna/api/internal/visitcharges"
)

const (
	// Pacientes (índice em demoPatients) dos planos demo, sem orçamento demo.
	orthoPatient = 1
	draftPatient = 5
	// maintenanceVisits é quantas manutenções do plano ortodôntico já foram feitas.
	maintenanceVisits = 6
	// adjustmentDaysAgo é quando o reajuste da manutenção passou a valer: entre
	// a 5ª e a 6ª visita, então só a última é cobrada a R$ 220,00.
	adjustmentDaysAgo = 45
)

// demoAdjustment é o reajuste de R$ 200,00 para R$ 220,00 da manutenção.
const demoAdjustment br.Cents = 220 * 100

// seedPlans grava três planos demo: um de ortodontia ativo (orçamento aceito,
// reajuste lançado e 6 manutenções feitas, cada uma com sua cobrança) e sem
// próxima manutenção (aparece em "Planos sem próxima manutenção"), outro de
// ortodontia com a próxima marcada (seedScheduledOrtho) e um plano simples em rascunho.
// Usa o pool, não a transação do seed: os services abrem a sua, então
// pacientes, catálogo e consultas já precisam estar gravados. Se a clínica já
// tem planos, só completa o que faltar (backfillVisitCharges).
func seedPlans(ctx context.Context, pool *pgxpool.Pool, clinicID uuid.UUID, now time.Time) error {
	q := db.New(pool)
	patientsSvc := patients.NewService(patients.NewRepository(q))
	proceduresSvc := procedures.NewService(pool, procedures.NewRepository(q))
	usersSvc := users.NewService(pool, users.NewRepository(q))
	roomsSvc := rooms.NewService(rooms.NewRepository(q))
	invSvc := inventory.NewService(pool, inventory.NewRepository(q), proceduresSvc)
	apptSvc := appointments.NewService(pool, appointments.NewRepository(q), patientsSvc, roomsSvc, usersSvc, proceduresSvc, invSvc)
	quotesSvc := quotes.NewService(pool, quotes.NewRepository(q), patientsSvc, proceduresSvc, usersSvc)
	chargesSvc := visitcharges.NewService(pool, visitcharges.NewRepository(q), patientsSvc)
	plansSvc := treatmentplans.NewService(pool, treatmentplans.NewRepository(q), patientsSvc, proceduresSvc, usersSvc, quotesSvc, apptSvc, chargesSvc)
	quotesSvc.OnPlanQuote(plansSvc.QuoteDecided)
	apptSvc.OnStatus(plansSvc.AppointmentStatusChanged)

	have, _, err := plansSvc.List(ctx, clinicID, treatmentplans.ListFilter{Page: httpx.Pagination{Page: 1, PageSize: 1}})
	if err != nil {
		return fmt.Errorf("list plans: %w", err)
	}
	if len(have) > 0 {
		// Banco semeado por versão anterior: os planos já existem, mas as
		// cobranças de visita (JBK-77) podem não ter nascido.
		return backfillVisitCharges(ctx, q, clinicID, patientsSvc, plansSvc, chargesSvc)
	}
	dentist, err := q.GetUserByEmail(ctx, demoUsers[1].email)
	if err != nil {
		return fmt.Errorf("get demo dentist: %w", err)
	}
	rs, err := seedRooms(ctx, roomsSvc, clinicID)
	if err != nil {
		return err
	}
	catalog := map[string]uuid.UUID{}
	code := func(c string) (uuid.UUID, error) { return procedureIDByCode(ctx, proceduresSvc, clinicID, c, catalog) }
	fixed := func(c, desc string) (treatmentplans.ItemData, error) {
		id, err := code(c)
		d := treatmentplans.ItemData{ProcedureID: id, Type: treatmentplans.ItemFixed, Sessions: 1}
		if desc != "" {
			d.Description = &desc
		}
		return d, err
	}

	// --- Ortodontia: documentação, instalação e remoção no total; manutenção por visita.
	patientID, err := patientIDByCPF(ctx, patientsSvc, clinicID, demoPatients[orthoPatient])
	if err != nil {
		return err
	}
	docs, err := fixed("DX-STUDY", "")
	if err != nil {
		return err
	}
	install, err := fixed("ORTO-CERAM", "")
	if err != nil {
		return err
	}
	removal, err := fixed("PREV-CLEAN", "Remoção do aparelho e limpeza")
	if err != nil {
		return err
	}
	reviewID, err := code("ORTO-REVIEW")
	if err != nil {
		return err
	}
	// O preço inicial da manutenção vale desde a criação do plano, que precisa
	// ser anterior à primeira visita para ela ter preço vigente.
	planStart := now.AddDate(0, 0, -30*(maintenanceVisits+1))
	notes := "Aparelho fixo estético; manutenção cobrada a cada visita."
	plan, err := plansSvc.Create(ctx, clinicID, dentist.ID, treatmentplans.Data{
		PatientID: patientID, DentistID: dentist.ID, Title: "Aparelho fixo estético", Kind: treatmentplans.KindOrthodontics, Notes: &notes,
	}, []treatmentplans.ItemData{docs, install, removal, {ProcedureID: reviewID, Type: treatmentplans.ItemMaintenance, IntervalDays: 30}}, planStart)
	if err != nil {
		return fmt.Errorf("create ortho plan: %w", err)
	}
	if _, err := plansSvc.Transition(ctx, clinicID, plan.ID, treatmentplans.ActionConfirm, "", now); err != nil {
		return fmt.Errorf("confirm ortho plan: %w", err)
	}
	quote, err := planQuote(ctx, quotesSvc, clinicID, patientID, plan.ID)
	if err != nil {
		return err
	}
	for _, a := range quoteActions(quotes.StatusAccepted) {
		if _, err := quotesSvc.Transition(ctx, clinicID, quote.ID, a, "", now); err != nil {
			return fmt.Errorf("%s ortho quote: %w", a, err)
		}
	}
	maintenance := plan.Items[3].ID
	adjustedAt := now.AddDate(0, 0, -adjustmentDaysAgo)
	if _, err := plansSvc.AddPrice(ctx, clinicID, dentist.ID, plan.ID, maintenance, demoAdjustment, validUntil(adjustedAt, 0), adjustedAt); err != nil {
		return fmt.Errorf("adjust maintenance price: %w", err)
	}
	// Ficha técnica da manutenção: o que cada visita baixa do estoque (vazia sem estoque).
	sheetRows, err := invSvc.ProcedureMaterials(ctx, clinicID, reviewID)
	if err != nil {
		return fmt.Errorf("maintenance sheet: %w", err)
	}
	sheet := make([]inventory.Usage, len(sheetRows))
	for i, r := range sheetRows {
		sheet[i] = inventory.Usage{MaterialID: r.MaterialID, Quantity: r.Quantity}
	}
	// Seis visitas mensais já feitas, uma consulta concluída em cada.
	for i := maintenanceVisits; i >= 1; i-- {
		start := weekdayAt(now.AddDate(0, 0, -30*i), 10)
		reason := "Manutenção ortodôntica"
		appt, err := apptSvc.Create(ctx, clinicID, patientID, appointments.Schedule{
			DentistID: dentist.ID, RoomID: rs[0].ID, StartsAt: start.UTC(), EndsAt: start.Add(30 * time.Minute).UTC(), Reason: &reason,
		})
		if err != nil {
			return fmt.Errorf("create maintenance appointment: %w", err)
		}
		// A consulta conclui antes da sessão, para a cobrança sair com o preço da data da visita;
		// a baixa da ficha técnica vai explícita, porque a linha do plano ainda não existe.
		path := statusPath(appointments.StatusCompleted)
		for _, s := range path[:len(path)-1] {
			if _, err := apptSvc.SetStatus(ctx, clinicID, dentist.ID, appt.ID, s, nil, nil, nil); err != nil {
				return fmt.Errorf("set %s on maintenance appointment: %w", s, err)
			}
		}
		if _, err := apptSvc.SetStatus(ctx, clinicID, dentist.ID, appt.ID, appointments.StatusCompleted, nil, sheet, nil); err != nil {
			return fmt.Errorf("complete maintenance appointment: %w", err)
		}
		if _, err := plansSvc.RegisterSession(ctx, clinicID, dentist.ID, plan.ID, maintenance, appt.ID, start); err != nil {
			return fmt.Errorf("register maintenance session: %w", err)
		}
	}

	// --- Segundo plano de ortodontia, com a próxima manutenção já marcada.
	patientID, err = patientIDByCPF(ctx, patientsSvc, clinicID, demoPatients[scheduledOrthoPatient])
	if err != nil {
		return err
	}
	if err := seedScheduledOrtho(ctx, plansSvc, quotesSvc, apptSvc, clinicID, patientID, dentist.ID, rs[len(rs)-1].ID, code, now); err != nil {
		return err
	}

	// --- Plano simples em rascunho.
	patientID, err = patientIDByCPF(ctx, patientsSvc, clinicID, demoPatients[draftPatient])
	if err != nil {
		return err
	}
	clean, err := fixed("PREV-CLEAN", "")
	if err != nil {
		return err
	}
	resin, err := fixed("REST-COMP", "")
	if err != nil {
		return err
	}
	tooth := "36"
	resin.Tooth, resin.Sessions = &tooth, 2
	if _, err := plansSvc.Create(ctx, clinicID, dentist.ID, treatmentplans.Data{
		PatientID: patientID, DentistID: dentist.ID, Title: "Limpeza e restaurações", Kind: treatmentplans.KindGeneral,
	}, []treatmentplans.ItemData{clean, resin}, now); err != nil {
		return fmt.Errorf("create draft plan: %w", err)
	}
	return nil
}

// planQuote acha o orçamento gerado do plano.
func planQuote(ctx context.Context, svc *quotes.Service, clinicID, patientID, planID uuid.UUID) (quotes.Quote, error) {
	list, _, err := svc.List(ctx, clinicID, quotes.ListFilter{PatientID: &patientID, Page: httpx.Pagination{Page: 1, PageSize: 100}})
	if err != nil {
		return quotes.Quote{}, fmt.Errorf("list quotes: %w", err)
	}
	for _, q := range list {
		if q.PlanID != nil && *q.PlanID == planID {
			return q, nil
		}
	}
	return quotes.Quote{}, fmt.Errorf("quote of plan %s not found", planID)
}

// weekdayAt devolve as hh:00 (fuso da clínica) do dia de t ou, se for fim de
// semana, da segunda-feira seguinte.
func weekdayAt(t time.Time, hour int) time.Time {
	y, m, d := t.In(br.SaoPaulo).Date()
	day := time.Date(y, m, d, hour, 0, 0, 0, br.SaoPaulo)
	switch day.Weekday() {
	case time.Saturday:
		day = day.AddDate(0, 0, 2)
	case time.Sunday:
		day = day.AddDate(0, 0, 1)
	}
	return day
}
