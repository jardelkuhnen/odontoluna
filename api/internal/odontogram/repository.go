package odontogram

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/jardelkuhnen/odontoluna/api/internal/db"
	"github.com/jardelkuhnen/odontoluna/api/internal/patients"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/httpx"
)

type Repository struct {
	q *db.Queries
}

func NewRepository(q *db.Queries) *Repository {
	return &Repository{q: q}
}

// LockPatient trava o paciente até o fim da transação; inexistente ou de
// outra clínica é patients.ErrPatientNotFound.
func (r *Repository) LockPatient(ctx context.Context, clinicID, patientID uuid.UUID) error {
	_, err := r.q.LockPatientOdontogram(ctx, db.LockPatientOdontogramParams{PatientID: patientID, ClinicID: clinicID})
	if errors.Is(err, pgx.ErrNoRows) {
		return patients.ErrPatientNotFound
	}
	return err
}

func (r *Repository) List(ctx context.Context, clinicID, patientID uuid.UUID) ([]Mark, error) {
	rows, err := r.q.ListOdontogramMarks(ctx, db.ListOdontogramMarksParams{ClinicID: clinicID, PatientID: patientID})
	return toMarks(rows), err
}

func (r *Repository) ListTooth(ctx context.Context, clinicID, patientID uuid.UUID, tooth int16) ([]Mark, error) {
	rows, err := r.q.ListToothOdontogramMarks(ctx, db.ListToothOdontogramMarksParams{
		ClinicID: clinicID, PatientID: patientID, Tooth: tooth,
	})
	return toMarks(rows), err
}

// Get devolve a marcação do paciente; inexistente é ErrMarkNotFound.
func (r *Repository) Get(ctx context.Context, clinicID, patientID, id uuid.UUID) (Mark, error) {
	m, err := r.q.GetOdontogramMark(ctx, db.GetOdontogramMarkParams{ClinicID: clinicID, PatientID: patientID, ID: id})
	if errors.Is(err, pgx.ErrNoRows) {
		return Mark{}, ErrMarkNotFound
	}
	if err != nil {
		return Mark{}, err
	}
	return toMark(m), nil
}

func (r *Repository) Upsert(ctx context.Context, clinicID, patientID uuid.UUID, c Change) (Mark, error) {
	m, err := r.q.UpsertOdontogramMark(ctx, db.UpsertOdontogramMarkParams{
		ClinicID: clinicID, PatientID: patientID, Tooth: c.Tooth,
		Surface: nilIfEmpty(c.Surface), Kind: string(c.Kind), Status: string(c.Status),
	})
	if err != nil {
		return Mark{}, err
	}
	return toMark(m), nil
}

func (r *Repository) Delete(ctx context.Context, clinicID, patientID, id uuid.UUID) error {
	return r.q.DeleteOdontogramMark(ctx, db.DeleteOdontogramMarkParams{ClinicID: clinicID, PatientID: patientID, ID: id})
}

// AddEvent registra a mudança de from para to (vazio: sem a marcação).
func (r *Repository) AddEvent(ctx context.Context, m Mark, from, to Status, appointmentID *uuid.UUID, userID uuid.UUID) error {
	return r.q.InsertOdontogramEvent(ctx, db.InsertOdontogramEventParams{
		ClinicID: m.ClinicID, PatientID: m.PatientID, Tooth: m.Tooth,
		Surface: nilIfEmpty(m.Surface), Kind: string(m.Kind),
		FromStatus: statusPtr(from), ToStatus: statusPtr(to),
		AppointmentID: appointmentID, CreatedBy: userID,
	})
}

func (r *Repository) History(ctx context.Context, clinicID, patientID uuid.UUID, tooth int16, p httpx.Pagination) ([]Event, int64, error) {
	total, err := r.q.CountToothOdontogramEvents(ctx, db.CountToothOdontogramEventsParams{
		ClinicID: clinicID, PatientID: patientID, Tooth: tooth,
	})
	if err != nil {
		return nil, 0, err
	}
	rows, err := r.q.ListToothOdontogramEvents(ctx, db.ListToothOdontogramEventsParams{
		ClinicID: clinicID, PatientID: patientID, Tooth: tooth, PageLimit: p.Limit(), PageOffset: p.Offset(),
	})
	if err != nil {
		return nil, 0, err
	}
	out := make([]Event, len(rows))
	for i, e := range rows {
		out[i] = Event{
			ID: e.ID, Tooth: e.Tooth, Surface: deref(e.Surface), Kind: Kind(e.Kind),
			FromStatus: Status(deref(e.FromStatus)), ToStatus: Status(deref(e.ToStatus)),
			AppointmentID: e.AppointmentID, CreatedBy: e.CreatedBy, AuthorName: e.AuthorName, CreatedAt: e.CreatedAt,
		}
	}
	return out, total, nil
}

func toMark(m db.OdontogramMark) Mark {
	return Mark{
		ID: m.ID, ClinicID: m.ClinicID, PatientID: m.PatientID, Tooth: m.Tooth,
		Surface: deref(m.Surface), Kind: Kind(m.Kind), Status: Status(m.Status),
		CreatedAt: m.CreatedAt, UpdatedAt: m.UpdatedAt,
	}
}

func toMarks(rows []db.OdontogramMark) []Mark {
	out := make([]Mark, len(rows))
	for i, m := range rows {
		out[i] = toMark(m)
	}
	return out
}

func nilIfEmpty(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func statusPtr(s Status) *string { return nilIfEmpty(string(s)) }

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
