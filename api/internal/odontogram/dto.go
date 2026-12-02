package odontogram

import (
	"time"

	"github.com/google/uuid"
)

// setRequest é o corpo de PUT /patients/{id}/odontogram/marks. As regras
// (dente FDI, face, tipo, situação) são do Change.Validate.
type setRequest struct {
	Tooth         int16      `json:"tooth"`
	Surface       *string    `json:"surface"`
	Kind          string     `json:"kind"`
	Status        string     `json:"status"`
	AppointmentID *uuid.UUID `json:"appointment_id"`
}

func (r setRequest) change() Change {
	c := Change{Tooth: r.Tooth, Kind: Kind(r.Kind), Status: Status(r.Status)}
	if r.Surface != nil {
		c.Surface = *r.Surface
	}
	return c
}

// performRequest é o corpo, opcional, de POST
// /patients/{id}/odontogram/marks/{mark_id}/perform.
type performRequest struct {
	AppointmentID *uuid.UUID `json:"appointment_id"`
}

type markResponse struct {
	ID        uuid.UUID `json:"id"`
	Tooth     int16     `json:"tooth"`
	Surface   *string   `json:"surface"`
	Kind      Kind      `json:"kind"`
	Status    Status    `json:"status"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// toResponse: instantes em UTC (AGENTS.md §8).
func toResponse(m Mark) markResponse {
	return markResponse{
		ID: m.ID, Tooth: m.Tooth, Surface: nilIfEmpty(m.Surface), Kind: m.Kind, Status: m.Status,
		CreatedAt: m.CreatedAt.UTC(), UpdatedAt: m.UpdatedAt.UTC(),
	}
}

func toResponses(ms []Mark) []markResponse {
	out := make([]markResponse, len(ms))
	for i, m := range ms {
		out[i] = toResponse(m)
	}
	return out
}

type eventResponse struct {
	ID            uuid.UUID  `json:"id"`
	Tooth         int16      `json:"tooth"`
	Surface       *string    `json:"surface"`
	Kind          Kind       `json:"kind"`
	FromStatus    *Status    `json:"from_status"`
	ToStatus      *Status    `json:"to_status"`
	AppointmentID *uuid.UUID `json:"appointment_id"`
	CreatedBy     uuid.UUID  `json:"created_by"`
	AuthorName    *string    `json:"author_name"`
	CreatedAt     time.Time  `json:"created_at"`
}

func statusOrNil(s Status) *Status {
	if s == "" {
		return nil
	}
	return &s
}

func toEventResponses(es []Event) []eventResponse {
	out := make([]eventResponse, len(es))
	for i, e := range es {
		out[i] = eventResponse{
			ID: e.ID, Tooth: e.Tooth, Surface: nilIfEmpty(e.Surface), Kind: e.Kind,
			FromStatus: statusOrNil(e.FromStatus), ToStatus: statusOrNil(e.ToStatus),
			AppointmentID: e.AppointmentID, CreatedBy: e.CreatedBy, AuthorName: e.AuthorName,
			CreatedAt: e.CreatedAt.UTC(),
		}
	}
	return out
}
