package odontogram

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/jardelkuhnen/odontoluna/api/internal/appointments"
	"github.com/jardelkuhnen/odontoluna/api/internal/db"
	"github.com/jardelkuhnen/odontoluna/api/internal/patients"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/database"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/httpx"
)

type Service struct {
	pool         *pgxpool.Pool
	repo         *Repository
	patients     *patients.Service
	appointments *appointments.Service
}

func NewService(pool *pgxpool.Pool, repo *Repository, patients *patients.Service, appointments *appointments.Service) *Service {
	return &Service{pool: pool, repo: repo, patients: patients, appointments: appointments}
}

// List devolve as marcações atuais do paciente.
func (s *Service) List(ctx context.Context, clinicID, patientID uuid.UUID) ([]Mark, error) {
	if err := s.requirePatient(ctx, clinicID, patientID); err != nil {
		return nil, err
	}
	return s.repo.List(ctx, clinicID, patientID)
}

// Set põe a marcação ou troca a situação da existente (ex.: planejada para
// existente), com um evento no histórico por mudança. Um estado ou aparelho
// novo substitui o anterior do dente. Pedido que não muda nada não gera
// evento. appointmentID, se houver, é a consulta em que a mudança foi feita.
func (s *Service) Set(ctx context.Context, clinicID, patientID, userID uuid.UUID, c Change, appointmentID *uuid.UUID) (Mark, error) {
	if err := c.Validate(); err != nil {
		return Mark{}, err
	}
	if err := s.checkAppointment(ctx, clinicID, patientID, appointmentID); err != nil {
		return Mark{}, err
	}
	var out Mark
	err := database.WithTx(ctx, s.pool, func(q *db.Queries) error {
		repo := NewRepository(q)
		if err := repo.LockPatient(ctx, clinicID, patientID); err != nil {
			return err
		}
		current, err := repo.ListTooth(ctx, clinicID, patientID, c.Tooth)
		if err != nil {
			return err
		}
		replaced, same, err := c.Resolve(current)
		if err != nil {
			return err
		}
		if same != nil && same.Status == c.Status {
			out = *same
			return nil
		}
		for _, m := range replaced {
			if err := repo.Delete(ctx, clinicID, patientID, m.ID); err != nil {
				return err
			}
			if err := repo.AddEvent(ctx, m, m.Status, "", appointmentID, userID); err != nil {
				return err
			}
		}
		var from Status
		if same != nil {
			from = same.Status
		}
		if out, err = repo.Upsert(ctx, clinicID, patientID, c); err != nil {
			return err
		}
		return repo.AddEvent(ctx, out, from, c.Status, appointmentID, userID)
	})
	return out, err
}

// Remove apaga a marcação atual, com um evento no histórico. Marcação
// inexistente ou de outro paciente ou clínica é ErrMarkNotFound.
func (s *Service) Remove(ctx context.Context, clinicID, patientID, userID, id uuid.UUID, appointmentID *uuid.UUID) error {
	if err := s.checkAppointment(ctx, clinicID, patientID, appointmentID); err != nil {
		return err
	}
	return database.WithTx(ctx, s.pool, func(q *db.Queries) error {
		repo := NewRepository(q)
		if err := repo.LockPatient(ctx, clinicID, patientID); err != nil {
			return err
		}
		m, err := repo.Get(ctx, clinicID, patientID, id)
		if err != nil {
			return err
		}
		if err := repo.Delete(ctx, clinicID, patientID, id); err != nil {
			return err
		}
		return repo.AddEvent(ctx, m, m.Status, "", appointmentID, userID)
	})
}

// Perform realiza a marcação planejada: ela passa a existente, com a mesma
// face e o mesmo tipo, e o histórico ganha o evento planned → existing com a
// consulta, se houver. Marcação inexistente ou de outro paciente ou clínica é
// ErrMarkNotFound; a que não está planejada é ErrMarkNotPlanned (409), sem
// evento.
func (s *Service) Perform(ctx context.Context, clinicID, patientID, userID, id uuid.UUID, appointmentID *uuid.UUID) (Mark, error) {
	if err := s.checkAppointment(ctx, clinicID, patientID, appointmentID); err != nil {
		return Mark{}, err
	}
	var out Mark
	err := database.WithTx(ctx, s.pool, func(q *db.Queries) error {
		repo := NewRepository(q)
		if err := repo.LockPatient(ctx, clinicID, patientID); err != nil {
			return err
		}
		m, err := repo.Get(ctx, clinicID, patientID, id)
		if err != nil {
			return err
		}
		c, err := m.Perform()
		if err != nil {
			return err
		}
		if out, err = repo.Upsert(ctx, clinicID, patientID, c); err != nil {
			return err
		}
		return repo.AddEvent(ctx, out, m.Status, out.Status, appointmentID, userID)
	})
	return out, err
}

// History devolve uma página da linha do tempo do dente, da mais recente
// para a mais antiga.
func (s *Service) History(ctx context.Context, clinicID, patientID uuid.UUID, tooth int16, p httpx.Pagination) ([]Event, int64, error) {
	if !ValidTooth(tooth) {
		return nil, 0, httpx.ValidationError(map[string]string{"tooth": "Dente inválido"})
	}
	if err := s.requirePatient(ctx, clinicID, patientID); err != nil {
		return nil, 0, err
	}
	return s.repo.History(ctx, clinicID, patientID, tooth, p)
}

func (s *Service) requirePatient(ctx context.Context, clinicID, patientID uuid.UUID) error {
	ok, err := s.patients.Exists(ctx, clinicID, patientID)
	if err != nil {
		return err
	}
	if !ok {
		return patients.ErrPatientNotFound
	}
	return nil
}

// checkAppointment confere que a consulta citada é do paciente (e da
// clínica). Sem consulta não há o que conferir.
func (s *Service) checkAppointment(ctx context.Context, clinicID, patientID uuid.UUID, id *uuid.UUID) error {
	if id == nil {
		return nil
	}
	a, err := s.appointments.Get(ctx, clinicID, *id)
	if err == nil && a.PatientID == patientID {
		return nil
	}
	if err == nil || errors.Is(err, appointments.ErrAppointmentNotFound) {
		return httpx.ValidationError(map[string]string{"appointment_id": "Consulta não encontrada para este paciente"})
	}
	return err
}
