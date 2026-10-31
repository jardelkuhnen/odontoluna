package appointments

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/jardelkuhnen/odontoluna/api/internal/db"
	"github.com/jardelkuhnen/odontoluna/api/internal/patients"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/database"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/httpx"
	"github.com/jardelkuhnen/odontoluna/api/internal/procedures"
	"github.com/jardelkuhnen/odontoluna/api/internal/rooms"
	"github.com/jardelkuhnen/odontoluna/api/internal/users"
)

type Service struct {
	pool       *pgxpool.Pool
	repo       *Repository
	patients   *patients.Service
	rooms      *rooms.Service
	users      *users.Service
	procedures *procedures.Service
	now        func() time.Time
	statusHook StatusHook
}

func NewService(pool *pgxpool.Pool, repo *Repository, patients *patients.Service, rooms *rooms.Service, users *users.Service, procedures *procedures.Service) *Service {
	return &Service{pool: pool, repo: repo, patients: patients, rooms: rooms, users: users, procedures: procedures, now: time.Now}
}

// List devolve as consultas do período, de todos os status.
func (s *Service) List(ctx context.Context, clinicID uuid.UUID, f ListFilter) ([]Appointment, error) {
	if err := f.validate(); err != nil {
		return nil, err
	}
	return s.repo.List(ctx, clinicID, f)
}

// ListByPatient devolve uma página das próximas consultas do paciente ou,
// sem upcoming, das anteriores.
func (s *Service) ListByPatient(ctx context.Context, clinicID, patientID uuid.UUID, upcoming bool, p httpx.Pagination) ([]Appointment, int64, error) {
	ok, err := s.patients.Exists(ctx, clinicID, patientID)
	if err != nil {
		return nil, 0, err
	}
	if !ok {
		return nil, 0, patients.ErrPatientNotFound
	}
	return s.repo.ListByPatient(ctx, clinicID, patientID, upcoming, s.now(), p)
}

func (s *Service) Get(ctx context.Context, clinicID, id uuid.UUID) (Appointment, error) {
	return s.repo.Get(ctx, clinicID, id)
}

// Create agenda a consulta como scheduled.
func (s *Service) Create(ctx context.Context, clinicID, patientID uuid.UUID, sch Schedule) (Appointment, error) {
	sch, err := sch.normalize()
	if err != nil {
		return Appointment{}, err
	}
	if err := s.checkRefs(ctx, clinicID, &patientID, sch); err != nil {
		return Appointment{}, err
	}
	id, err := s.repo.Create(ctx, clinicID, patientID, sch)
	if errors.Is(err, errOverlap) {
		return Appointment{}, s.conflict(ctx, clinicID, uuid.Nil, sch)
	}
	if err != nil {
		return Appointment{}, err
	}
	return s.repo.Get(ctx, clinicID, id)
}

// Update move ou redimensiona a consulta (horário, sala, dentista, motivo).
// Consulta em status final não muda.
func (s *Service) Update(ctx context.Context, clinicID, id uuid.UUID, sch Schedule) (Appointment, error) {
	sch, err := sch.normalize()
	if err != nil {
		return Appointment{}, err
	}
	cur, err := s.repo.Get(ctx, clinicID, id)
	if err != nil {
		return Appointment{}, err
	}
	if cur.Status.Final() {
		return Appointment{}, ErrFinal
	}
	if err := s.checkRefs(ctx, clinicID, nil, sch); err != nil {
		return Appointment{}, err
	}
	err = s.repo.UpdateSchedule(ctx, clinicID, id, cur.Status, sch)
	if errors.Is(err, errOverlap) {
		return Appointment{}, s.conflict(ctx, clinicID, id, sch)
	}
	if err != nil {
		return Appointment{}, err
	}
	return s.repo.Get(ctx, clinicID, id)
}

// SetStatus muda o status conforme as transições permitidas. reason é o
// motivo do cancelamento e só é aceito nele.
func (s *Service) SetStatus(ctx context.Context, clinicID, id uuid.UUID, to Status, reason *string) (Appointment, error) {
	reason, err := cancellationReason(to, reason)
	if err != nil {
		return Appointment{}, err
	}
	cur, err := s.repo.Get(ctx, clinicID, id)
	if err != nil {
		return Appointment{}, err
	}
	if !cur.Status.CanTransitionTo(to) {
		return Appointment{}, ErrInvalidTransition
	}
	if err := s.applyStatus(ctx, clinicID, cur, to, reason); err != nil {
		return Appointment{}, err
	}
	return s.repo.Get(ctx, clinicID, id)
}

// StatusHook é chamado, na transação da mudança de status, depois de gravar o
// novo status. Quem registra o hook (internal/server) leva a mudança a outros
// domínios sem que appointments os importe.
type StatusHook func(ctx context.Context, q *db.Queries, clinicID uuid.UUID, appt Appointment, to Status, now time.Time) error

// OnStatus registra o StatusHook; chamado uma vez na montagem do servidor.
func (s *Service) OnStatus(h StatusHook) { s.statusHook = h }

// applyStatus grava o novo status; com hook registrado, os dois acontecem na
// mesma transação.
func (s *Service) applyStatus(ctx context.Context, clinicID uuid.UUID, cur Appointment, to Status, reason *string) error {
	if s.statusHook == nil {
		return s.repo.SetStatus(ctx, clinicID, cur.ID, cur.Status, to, reason)
	}
	return database.WithTx(ctx, s.pool, func(q *db.Queries) error {
		if err := NewRepository(q).SetStatus(ctx, clinicID, cur.ID, cur.Status, to, reason); err != nil {
			return err
		}
		return s.statusHook(ctx, q, clinicID, cur, to, s.now())
	})
}

// conflict busca a consulta que impediu a gravação de sch.
func (s *Service) conflict(ctx context.Context, clinicID, excludeID uuid.UUID, sch Schedule) error {
	other, err := s.repo.FindConflict(ctx, clinicID, excludeID, sch)
	if errors.Is(err, ErrAppointmentNotFound) {
		return ErrSlotTaken
	}
	if err != nil {
		return err
	}
	return newConflictError(sch, other)
}

// checkRefs confere que paciente (se informado), sala e dentista são da
// clínica; de outra clínica ou inexistente é erro de validação (422). A sala
// precisa estar ativa e o dentista ter papel dentist e estar ativo.
func (s *Service) checkRefs(ctx context.Context, clinicID uuid.UUID, patientID *uuid.UUID, sch Schedule) error {
	fields := map[string]string{}
	if patientID != nil {
		ok, err := s.patients.Exists(ctx, clinicID, *patientID)
		if err != nil {
			return err
		}
		if !ok {
			fields["patient_id"] = "Paciente não encontrado"
		}
	}
	rs, err := s.rooms.List(ctx, clinicID)
	if err != nil {
		return err
	}
	if !slices.ContainsFunc(rs, func(r rooms.Room) bool { return r.ID == sch.RoomID }) {
		fields["room_id"] = "Sala não encontrada"
	}
	u, err := s.users.Get(ctx, clinicID, sch.DentistID)
	if err != nil && !errors.Is(err, users.ErrUserNotFound) {
		return err
	}
	if err != nil || !activeDentist(u.Role, u.Active) {
		fields["dentist_id"] = "Dentista não encontrado ou inativo"
	}
	if len(fields) > 0 {
		return httpx.ValidationError(fields)
	}
	return nil
}
