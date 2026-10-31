package seed

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/jardelkuhnen/odontoluna/api/internal/appointments"
	"github.com/jardelkuhnen/odontoluna/api/internal/inventory"
	"github.com/jardelkuhnen/odontoluna/api/internal/quotes"
	"github.com/jardelkuhnen/odontoluna/api/internal/treatmentplans"
)

// scheduledOrthoPatient é o paciente (índice em demoPatients) do plano de
// ortodontia com a próxima manutenção já marcada.
const scheduledOrthoPatient = 8

// seedScheduledOrtho grava um plano de ortodontia ativo com uma manutenção
// feita há 14 dias, concluída pelo mesmo caminho do modal de conclusão: a
// sem baixa de estoque, para não mexer no saldo da demonstração; a
// sessão é registrada com a consulta em atendimento e a próxima manutenção
// (a sugerida, +30 dias no mesmo dia da semana) nasce junto da conclusão.
func seedScheduledOrtho(ctx context.Context, plansSvc *treatmentplans.Service, quotesSvc *quotes.Service, apptSvc *appointments.Service,
	clinicID, patientID, dentistID, roomID uuid.UUID, code func(string) (uuid.UUID, error), now time.Time) error {
	install, err := code("ORTO-CERAM")
	if err != nil {
		return err
	}
	review, err := code("ORTO-REVIEW")
	if err != nil {
		return err
	}
	plan, err := plansSvc.Create(ctx, clinicID, dentistID, treatmentplans.Data{
		PatientID: patientID, DentistID: dentistID, Title: "Aparelho fixo (manutenção marcada)", Kind: treatmentplans.KindOrthodontics,
		MaintenanceIntervalDays: 30,
	}, []treatmentplans.ItemData{
		{ProcedureID: install, Type: treatmentplans.ItemFixed, Sessions: 1},
		{ProcedureID: review, Type: treatmentplans.ItemMaintenance, IntervalDays: 30},
	}, now.AddDate(0, 0, -60))
	if err != nil {
		return fmt.Errorf("create scheduled ortho plan: %w", err)
	}
	if _, err := plansSvc.Transition(ctx, clinicID, plan.ID, treatmentplans.ActionConfirm, "", now); err != nil {
		return fmt.Errorf("confirm scheduled ortho plan: %w", err)
	}
	quote, err := planQuote(ctx, quotesSvc, clinicID, patientID, plan.ID)
	if err != nil {
		return err
	}
	for _, a := range quoteActions(quotes.StatusAccepted) {
		if _, err := quotesSvc.Transition(ctx, clinicID, quote.ID, a, "", now); err != nil {
			return fmt.Errorf("%s scheduled ortho quote: %w", a, err)
		}
	}

	start := weekdayAt(now.AddDate(0, 0, -14), 16)
	reason := "Manutenção ortodôntica"
	appt, err := apptSvc.Create(ctx, clinicID, patientID, appointments.Schedule{
		DentistID: dentistID, RoomID: roomID, StartsAt: start.UTC(), EndsAt: start.Add(30 * time.Minute).UTC(), Reason: &reason,
	})
	if err != nil {
		return fmt.Errorf("create scheduled ortho appointment: %w", err)
	}
	path := statusPath(appointments.StatusCompleted)
	for _, s := range path[:len(path)-1] {
		if _, err := apptSvc.SetStatus(ctx, clinicID, dentistID, appt.ID, s, nil, nil, nil); err != nil {
			return fmt.Errorf("set %s on scheduled ortho appointment: %w", s, err)
		}
	}
	if _, err := plansSvc.RegisterSession(ctx, clinicID, dentistID, plan.ID, plan.Items[1].ID, appt.ID, start); err != nil {
		return fmt.Errorf("register scheduled ortho session: %w", err)
	}
	sug, err := plansSvc.NextMaintenance(ctx, clinicID, appt.ID)
	if err != nil || sug == nil || sug.Existing != nil {
		return fmt.Errorf("suggest next maintenance: %v", err)
	}
	if _, err := apptSvc.SetStatus(ctx, clinicID, dentistID, appt.ID, appointments.StatusCompleted, nil, []inventory.Usage{}, &appointments.Followup{
		PlanID: plan.ID, StartsAt: sug.Schedule.StartsAt, EndsAt: sug.Schedule.EndsAt,
	}); err != nil {
		return fmt.Errorf("complete scheduled ortho appointment: %w", err)
	}
	return nil
}
