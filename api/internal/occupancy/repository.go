package occupancy

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/jardelkuhnen/odontoluna/api/internal/db"
)

type Repository struct {
	q *db.Queries
}

func NewRepository(q *db.Queries) *Repository {
	return &Repository{q: q}
}

// Hours devolve as faixas de funcionamento da clínica.
func (r *Repository) Hours(ctx context.Context, clinicID uuid.UUID) ([]HourRange, error) {
	rows, err := r.q.ListOccupancyHours(ctx, clinicID)
	if err != nil {
		return nil, err
	}
	out := make([]HourRange, len(rows))
	for i, row := range rows {
		out[i] = HourRange{Weekday: time.Weekday(row.Weekday), OpensAt: fromTime(row.OpensAt), ClosesAt: fromTime(row.ClosesAt)}
	}
	return out, nil
}

// Rooms devolve as salas ativas, na ordem do cadastro.
func (r *Repository) Rooms(ctx context.Context, clinicID uuid.UUID) ([]Room, error) {
	rows, err := r.q.ListOccupancyRooms(ctx, clinicID)
	if err != nil {
		return nil, err
	}
	out := make([]Room, len(rows))
	for i, row := range rows {
		out[i] = Room{ID: row.ID, Name: row.Name}
	}
	return out, nil
}

// Appointments devolve as consultas não canceladas que tocam [from, to).
func (r *Repository) Appointments(ctx context.Context, clinicID uuid.UUID, from, to time.Time) ([]Appointment, error) {
	rows, err := r.q.ListOccupancyAppointments(ctx, db.ListOccupancyAppointmentsParams{ClinicID: clinicID, FromTs: from, ToTs: to})
	if err != nil {
		return nil, err
	}
	out := make([]Appointment, len(rows))
	for i, row := range rows {
		out[i] = Appointment{RoomID: row.RoomID, StartsAt: row.StartsAt, EndsAt: row.EndsAt}
	}
	return out, nil
}

func fromTime(t pgtype.Time) time.Duration {
	return time.Duration(t.Microseconds) * time.Microsecond
}
