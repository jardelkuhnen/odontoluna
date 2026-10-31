package treatmentplans

import (
	"time"

	"github.com/google/uuid"

	"github.com/jardelkuhnen/odontoluna/api/internal/appointments"
)

// maintenanceRequest é o corpo de POST /{id}/next-maintenance: o horário da
// próxima manutenção, com dentista e sala. Instantes em RFC 3339.
type maintenanceRequest struct {
	DentistID string `json:"dentist_id" validate:"required,uuid"`
	RoomID    string `json:"room_id" validate:"required,uuid"`
	StartsAt  string `json:"starts_at" validate:"required,datetime=2006-01-02T15:04:05Z07:00"`
	EndsAt    string `json:"ends_at" validate:"required,datetime=2006-01-02T15:04:05Z07:00"`
}

func (r maintenanceRequest) toSchedule() appointments.Schedule {
	starts, _ := time.Parse(time.RFC3339, r.StartsAt)
	ends, _ := time.Parse(time.RFC3339, r.EndsAt)
	return appointments.Schedule{DentistID: uuid.MustParse(r.DentistID), RoomID: uuid.MustParse(r.RoomID), StartsAt: starts, EndsAt: ends}
}

// maintenanceResponse é a consulta de manutenção marcada.
type maintenanceResponse struct {
	ID          uuid.UUID           `json:"id"`
	StartsAt    time.Time           `json:"starts_at"`
	EndsAt      time.Time           `json:"ends_at"`
	Status      appointments.Status `json:"status"`
	DentistID   uuid.UUID           `json:"dentist_id"`
	DentistName string              `json:"dentist_name"`
	RoomID      uuid.UUID           `json:"room_id"`
	RoomName    string              `json:"room_name"`
}

func toMaintenanceResponse(a *appointments.Appointment) *maintenanceResponse {
	if a == nil {
		return nil
	}
	return &maintenanceResponse{
		ID: a.ID, StartsAt: a.StartsAt.UTC(), EndsAt: a.EndsAt.UTC(), Status: a.Status,
		DentistID: a.DentistID, DentistName: a.DentistName, RoomID: a.RoomID, RoomName: a.RoomName,
	}
}

// suggestionResponse é a resposta de GET /next-maintenance?appointment_id=.
// Existing preenchido: o plano já tem a próxima marcada e nada é sugerido.
type suggestionResponse struct {
	PlanID       uuid.UUID            `json:"plan_id"`
	PlanNumber   int32                `json:"plan_number"`
	PlanTitle    string               `json:"plan_title"`
	IntervalDays int32                `json:"interval_days"`
	Existing     *maintenanceResponse `json:"existing"`
	Suggested    *maintenanceResponse `json:"suggested"`
}

func toSuggestionResponse(s Suggestion) suggestionResponse {
	res := suggestionResponse{
		PlanID: s.PlanID, PlanNumber: s.PlanNumber, PlanTitle: s.PlanTitle, IntervalDays: s.IntervalDays,
		Existing: toMaintenanceResponse(s.Existing),
	}
	if s.Existing == nil {
		res.Suggested = &maintenanceResponse{
			StartsAt: s.Schedule.StartsAt.UTC(), EndsAt: s.Schedule.EndsAt.UTC(),
			DentistID: s.Schedule.DentistID, DentistName: s.DentistName, RoomID: s.Schedule.RoomID, RoomName: s.RoomName,
		}
	}
	return res
}

// pendingResponse é uma linha da lista "Planos sem próxima manutenção".
type pendingResponse struct {
	PlanID       uuid.UUID  `json:"plan_id"`
	PlanNumber   int32      `json:"plan_number"`
	Title        string     `json:"title"`
	PatientID    uuid.UUID  `json:"patient_id"`
	PatientName  string     `json:"patient_name"`
	DentistID    uuid.UUID  `json:"dentist_id"`
	DentistName  *string    `json:"dentist_name"`
	IntervalDays int32      `json:"interval_days"`
	LastVisitAt  *time.Time `json:"last_visit_at"`
}

func toPendingResponses(ps []PendingPlan) []pendingResponse {
	out := make([]pendingResponse, len(ps))
	for i, p := range ps {
		out[i] = pendingResponse{
			PlanID: p.ID, PlanNumber: p.Number, Title: p.Title, PatientID: p.PatientID, PatientName: p.PatientName,
			DentistID: p.DentistID, DentistName: p.DentistName, IntervalDays: p.MaintenanceIntervalDays,
			LastVisitAt: utc(p.LastVisitAt),
		}
	}
	return out
}
