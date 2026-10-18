package visitnotes

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/jardelkuhnen/odontoluna/api/internal/db"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/httpx"
)

type Repository struct {
	q *db.Queries
}

func NewRepository(q *db.Queries) *Repository {
	return &Repository{q: q}
}

// Save cria a nota da consulta ou substitui o texto e o autor da existente.
func (r *Repository) Save(ctx context.Context, clinicID, appointmentID, authorID uuid.UUID, body string) error {
	return r.q.UpsertVisitNote(ctx, db.UpsertVisitNoteParams{
		ClinicID: clinicID, AppointmentID: appointmentID, AuthorID: authorID, Body: body,
	})
}

// Get devolve a nota da consulta; sem nota é errNoteNotFound.
func (r *Repository) Get(ctx context.Context, clinicID, appointmentID uuid.UUID) (Note, error) {
	n, err := r.q.GetVisitNote(ctx, db.GetVisitNoteParams{ClinicID: clinicID, AppointmentID: appointmentID})
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return Note{}, errNoteNotFound
	case err != nil:
		return Note{}, err
	}
	return toModel(n), nil
}

func (r *Repository) ListByPatient(ctx context.Context, clinicID, patientID uuid.UUID, p httpx.Pagination) ([]Note, int64, error) {
	total, err := r.q.CountPatientVisitNotes(ctx, db.CountPatientVisitNotesParams{
		ClinicID: clinicID, PatientID: patientID,
	})
	if err != nil {
		return nil, 0, err
	}
	rows, err := r.q.ListPatientVisitNotes(ctx, db.ListPatientVisitNotesParams{
		ClinicID: clinicID, PatientID: patientID, PageLimit: p.Limit(), PageOffset: p.Offset(),
	})
	if err != nil {
		return nil, 0, err
	}
	out := make([]Note, len(rows))
	for i, n := range rows {
		out[i] = toModel(n)
	}
	return out, total, nil
}

func toModel(n db.VisitNoteDetail) Note {
	return Note{
		ID: n.ID, ClinicID: n.ClinicID, AppointmentID: n.AppointmentID, PatientID: n.PatientID,
		AppointmentStartsAt: n.AppointmentStartsAt,
		AuthorID:            n.AuthorID, AuthorName: n.AuthorName, Body: n.Body,
		CreatedAt: n.CreatedAt, UpdatedAt: n.UpdatedAt,
	}
}
