package appointments

import (
	"context"

	"github.com/google/uuid"

	"github.com/jardelkuhnen/odontoluna/api/internal/db"
)

func (r *Repository) Procedures(ctx context.Context, clinicID, appointmentID uuid.UUID) ([]PerformedProcedure, error) {
	rows, err := r.q.ListAppointmentProcedures(ctx, db.ListAppointmentProceduresParams{ClinicID: clinicID, AppointmentID: appointmentID})
	if err != nil {
		return nil, err
	}
	out := make([]PerformedProcedure, len(rows))
	for i, row := range rows {
		out[i] = PerformedProcedure{
			ID: row.ID, ProcedureID: row.ProcedureID, ProcedureName: row.ProcedureName, PlanItemID: row.PlanItemID,
			Quantity: row.Quantity, CreatedBy: row.CreatedBy, CreatedAt: row.CreatedAt,
		}
	}
	return out, nil
}

func (r *Repository) InsertProcedure(ctx context.Context, clinicID, userID, appointmentID, procedureID uuid.UUID, planItemID *uuid.UUID, quantity float64) error {
	return r.q.InsertAppointmentProcedure(ctx, db.InsertAppointmentProcedureParams{
		ClinicID: clinicID, AppointmentID: appointmentID, ProcedureID: procedureID,
		PlanItemID: planItemID, Quantity: quantity, CreatedBy: userID,
	})
}

func (r *Repository) DeleteManualProcedures(ctx context.Context, clinicID, appointmentID uuid.UUID) error {
	return r.q.DeleteManualAppointmentProcedures(ctx, db.DeleteManualAppointmentProceduresParams{ClinicID: clinicID, AppointmentID: appointmentID})
}

func (r *Repository) DeleteSessionProcedure(ctx context.Context, clinicID, appointmentID, planItemID uuid.UUID) error {
	return r.q.DeleteSessionAppointmentProcedure(ctx, db.DeleteSessionAppointmentProcedureParams{
		ClinicID: clinicID, AppointmentID: appointmentID, PlanItemID: &planItemID,
	})
}
