package visitnotes

import (
	"context"
	"errors"

	"github.com/google/uuid"

	"github.com/jardelkuhnen/odontoluna/api/internal/appointments"
	"github.com/jardelkuhnen/odontoluna/api/internal/patients"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/httpx"
)

type Service struct {
	repo         *Repository
	appointments *appointments.Service
	patients     *patients.Service
}

func NewService(repo *Repository, appointments *appointments.Service, patients *patients.Service) *Service {
	return &Service{repo: repo, appointments: appointments, patients: patients}
}

// Get devolve a nota da consulta, ou nil se a consulta ainda não tem nota.
// Consulta de outra clínica ou inexistente é ErrAppointmentNotFound.
func (s *Service) Get(ctx context.Context, clinicID, appointmentID uuid.UUID) (*Note, error) {
	if _, err := s.appointments.Get(ctx, clinicID, appointmentID); err != nil {
		return nil, err
	}
	n, err := s.repo.Get(ctx, clinicID, appointmentID)
	if errors.Is(err, errNoteNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &n, nil
}

// Save grava o texto da nota da consulta, em qualquer status; authorID passa
// a ser o autor.
func (s *Service) Save(ctx context.Context, clinicID, appointmentID, authorID uuid.UUID, body string) (Note, error) {
	body, err := normalizeBody(body)
	if err != nil {
		return Note{}, err
	}
	if _, err := s.appointments.Get(ctx, clinicID, appointmentID); err != nil {
		return Note{}, err
	}
	if err := s.repo.Save(ctx, clinicID, appointmentID, authorID, body); err != nil {
		return Note{}, err
	}
	return s.repo.Get(ctx, clinicID, appointmentID)
}

// ListByPatient devolve uma página das notas do paciente, da consulta mais
// recente para a mais antiga.
func (s *Service) ListByPatient(ctx context.Context, clinicID, patientID uuid.UUID, p httpx.Pagination) ([]Note, int64, error) {
	ok, err := s.patients.Exists(ctx, clinicID, patientID)
	if err != nil {
		return nil, 0, err
	}
	if !ok {
		return nil, 0, patients.ErrPatientNotFound
	}
	return s.repo.ListByPatient(ctx, clinicID, patientID, p)
}
