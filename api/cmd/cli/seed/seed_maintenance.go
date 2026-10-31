package seed

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/jardelkuhnen/odontoluna/api/internal/appointments"
	"github.com/jardelkuhnen/odontoluna/api/internal/quotes"
	"github.com/jardelkuhnen/odontoluna/api/internal/treatmentplans"
)

// scheduledOrthoPatient é o paciente (índice em demoPatients) do plano de
// ortodontia com a próxima manutenção já marcada.
const scheduledOrthoPatient = 8

// seedScheduledOrtho grava um plano de ortodontia ativo com a próxima
// manutenção já marcada (daqui a ~16 dias), para a demonstração do cartão da
// tela do plano. Não registra visita: o plano fica sem sessões e cobranças.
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

	// Marcada direto no plano: sem visita feita, não há sessão nem cobrança extra
	// (os totais do demo e do backfill de cobranças não mudam).
	start := weekdayAt(now.AddDate(0, 0, 16), 16)
	if _, err := plansSvc.ScheduleMaintenance(ctx, clinicID, plan.ID, appointments.Schedule{
		DentistID: dentistID, RoomID: roomID, StartsAt: start.UTC(), EndsAt: start.Add(30 * time.Minute).UTC(),
	}, now); err != nil {
		return fmt.Errorf("schedule next maintenance: %w", err)
	}
	return nil
}
