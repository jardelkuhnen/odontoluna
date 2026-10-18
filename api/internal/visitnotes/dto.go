package visitnotes

import (
	"time"

	"github.com/google/uuid"
)

// saveRequest é o corpo de PUT /appointments/{id}/note. O tamanho máximo é
// conferido pelo service, depois de tirar os espaços das pontas.
type saveRequest struct {
	Body string `json:"body" validate:"required"`
}

type noteResponse struct {
	ID                  uuid.UUID `json:"id"`
	AppointmentID       uuid.UUID `json:"appointment_id"`
	PatientID           uuid.UUID `json:"patient_id"`
	AppointmentStartsAt time.Time `json:"appointment_starts_at"`
	AuthorID            uuid.UUID `json:"author_id"`
	AuthorName          *string   `json:"author_name"`
	Body                string    `json:"body"`
	CreatedAt           time.Time `json:"created_at"`
	UpdatedAt           time.Time `json:"updated_at"`
}

// toResponse: instantes em UTC (AGENTS.md §8).
func toResponse(n Note) noteResponse {
	return noteResponse{
		ID: n.ID, AppointmentID: n.AppointmentID, PatientID: n.PatientID,
		AppointmentStartsAt: n.AppointmentStartsAt.UTC(),
		AuthorID:            n.AuthorID, AuthorName: n.AuthorName, Body: n.Body,
		CreatedAt: n.CreatedAt.UTC(), UpdatedAt: n.UpdatedAt.UTC(),
	}
}

func toResponses(ns []Note) []noteResponse {
	out := make([]noteResponse, len(ns))
	for i, n := range ns {
		out[i] = toResponse(n)
	}
	return out
}
