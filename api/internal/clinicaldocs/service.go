package clinicaldocs

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/jardelkuhnen/odontoluna/api/internal/appointments"
	"github.com/jardelkuhnen/odontoluna/api/internal/clinics"
	"github.com/jardelkuhnen/odontoluna/api/internal/db"
	"github.com/jardelkuhnen/odontoluna/api/internal/documents"
	"github.com/jardelkuhnen/odontoluna/api/internal/patients"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/auth"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/database"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/httpx"
	"github.com/jardelkuhnen/odontoluna/api/internal/users"
)

type Service struct {
	pool         *pgxpool.Pool
	repo         *Repository
	documents    *documents.Service
	patients     *patients.Service
	clinics      *clinics.Service
	users        *users.Service
	appointments *appointments.Service
	now          func() time.Time
}

func NewService(pool *pgxpool.Pool, repo *Repository, documents *documents.Service, patients *patients.Service,
	clinics *clinics.Service, users *users.Service, appointments *appointments.Service) *Service {
	return &Service{
		pool: pool, repo: repo, documents: documents, patients: patients,
		clinics: clinics, users: users, appointments: appointments, now: time.Now,
	}
}

// IssuePrescription emite o receituário simples: confere paciente, dentista
// (nome e CRO) e consulta na clínica, gera o PDF e grava o registro e o PDF
// no histórico do paciente, numa transação. Só admin e dentista emitem; o
// dentista emite sempre em seu nome e o admin escolhe o dentista.
func (s *Service) IssuePrescription(ctx context.Context, clinicID, userID uuid.UUID, role auth.Role, in PrescriptionInput) (Prescription, error) {
	dentistID, err := issuerFor(role, userID, in.DentistID)
	if err != nil {
		return Prescription{}, err
	}
	in, err = in.normalize()
	if err != nil {
		return Prescription{}, err
	}
	patient, err := s.patients.Get(ctx, clinicID, in.PatientID)
	if err != nil {
		return Prescription{}, err
	}
	dentist, err := s.users.Get(ctx, clinicID, dentistID)
	if err != nil {
		return Prescription{}, err
	}
	if dentist.Role != auth.Dentist || !dentist.Active {
		return Prescription{}, errNotDentist
	}
	if dentist.CRO == nil || strings.TrimSpace(*dentist.CRO) == "" {
		return Prescription{}, ErrDentistWithoutCRO
	}
	if in.AppointmentID != nil {
		appt, err := s.appointments.Get(ctx, clinicID, *in.AppointmentID)
		if err != nil {
			return Prescription{}, err
		}
		if appt.PatientID != in.PatientID {
			return Prescription{}, appointments.ErrAppointmentNotFound
		}
	}
	clinic, err := s.clinics.Get(ctx, clinicID)
	if err != nil {
		return Prescription{}, err
	}

	documentID, issuedAt := uuid.New(), s.now()
	pdf, err := renderPrescription(prescriptionDoc{
		DocumentID: documentID, Clinic: clinic, Patient: patient.FullName, BirthDate: patient.BirthDate,
		DentistName: dentist.Name, DentistCRO: *dentist.CRO, Items: in.Items, Notes: in.Notes, IssuedAt: issuedAt,
	})
	if err != nil {
		return Prescription{}, err
	}

	var out Prescription
	err = database.WithTx(ctx, s.pool, func(q *db.Queries) error {
		if _, err := s.documents.CreateIssued(ctx, q, clinicID, documents.IssuedDocument{
			ID: documentID, PatientID: in.PatientID, IssuedBy: userID,
			Label: prescriptionLabel, IssuedAt: issuedAt, PDF: pdf,
		}); err != nil {
			return err
		}
		out, err = NewRepository(q).CreatePrescription(ctx, clinicID, newPrescription{
			PatientID: in.PatientID, DocumentID: documentID, DentistID: dentist.ID, IssuedBy: userID,
			AppointmentID: in.AppointmentID, DentistName: dentist.Name, DentistCRO: *dentist.CRO,
			Notes: in.Notes, Items: in.Items,
		})
		return err
	})
	return out, err
}

// issuerFor decide o dentista emissor: o dentista emite só em seu nome; o
// admin informa o dentista; outro papel não emite.
func issuerFor(role auth.Role, userID uuid.UUID, requested *uuid.UUID) (uuid.UUID, error) {
	switch role {
	case auth.Dentist:
		if requested != nil && *requested != userID {
			return uuid.Nil, httpx.ErrForbidden
		}
		return userID, nil
	case auth.Admin:
		if requested == nil {
			return uuid.Nil, errNoDentist
		}
		return *requested, nil
	}
	return uuid.Nil, httpx.ErrForbidden
}
