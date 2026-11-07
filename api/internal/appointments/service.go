package appointments

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/jardelkuhnen/odontoluna/api/internal/db"
	"github.com/jardelkuhnen/odontoluna/api/internal/inventory"
	"github.com/jardelkuhnen/odontoluna/api/internal/patients"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/database"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/httpx"
	"github.com/jardelkuhnen/odontoluna/api/internal/procedures"
	"github.com/jardelkuhnen/odontoluna/api/internal/rooms"
	"github.com/jardelkuhnen/odontoluna/api/internal/users"
)

type Service struct {
	pool        *pgxpool.Pool
	repo        *Repository
	patients    *patients.Service
	rooms       *rooms.Service
	users       *users.Service
	procedures  *procedures.Service
	inventory   *inventory.Service
	now         func() time.Time
	statusHooks []StatusHook
}

func NewService(pool *pgxpool.Pool, repo *Repository, patients *patients.Service, rooms *rooms.Service, users *users.Service, procedures *procedures.Service, inventory *inventory.Service) *Service {
	return &Service{pool: pool, repo: repo, patients: patients, rooms: rooms, users: users, procedures: procedures, inventory: inventory, now: time.Now}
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
	return s.update(ctx, clinicID, id, nil, sch)
}

// UpdateIf é o Update que só grava se a consulta ainda está no status expect;
// senão devolve ErrChanged. Quem decidiu mover olhando o status (ex.: o
// autoatendimento, só scheduled/confirmed) não move uma consulta que a
// recepção acabou de passar para outro.
func (s *Service) UpdateIf(ctx context.Context, clinicID, id uuid.UUID, expect Status, sch Schedule) (Appointment, error) {
	return s.update(ctx, clinicID, id, &expect, sch)
}

func (s *Service) update(ctx context.Context, clinicID, id uuid.UUID, expect *Status, sch Schedule) (Appointment, error) {
	sch, err := sch.normalize()
	if err != nil {
		return Appointment{}, err
	}
	cur, err := s.repo.Get(ctx, clinicID, id)
	if err != nil {
		return Appointment{}, err
	}
	if expect != nil && cur.Status != *expect {
		return Appointment{}, ErrChanged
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

// CancelIf cancela a consulta, com os mesmos efeitos do SetStatus, só se ela
// ainda está no status expect; senão devolve ErrChanged. Sem usuário: quem
// cancela é o paciente (autoatendimento).
func (s *Service) CancelIf(ctx context.Context, clinicID, id uuid.UUID, expect Status, reason *string) (Appointment, error) {
	reason, err := cancellationReason(StatusCancelled, reason)
	if err != nil {
		return Appointment{}, err
	}
	cur, err := s.repo.Get(ctx, clinicID, id)
	if err != nil {
		return Appointment{}, err
	}
	if cur.Status != expect {
		return Appointment{}, ErrChanged
	}
	if !cur.Status.CanTransitionTo(StatusCancelled) {
		return Appointment{}, ErrInvalidTransition
	}
	if err := s.applyStatus(ctx, clinicID, uuid.Nil, cur, StatusCancelled, reason, nil, nil, nil); err != nil {
		return Appointment{}, err
	}
	return s.repo.Get(ctx, clinicID, id)
}

// CreateMaintenance agenda, na transação q, a próxima manutenção do plano.
// Dentista ou sala ocupados são ConflictError, como em qualquer consulta. O plano (ativo, sem outra manutenção em
// aberto) é conferido por quem chama, com o plano travado.
func (s *Service) CreateMaintenance(ctx context.Context, q *db.Queries, clinicID, patientID, planID uuid.UUID, sch Schedule) (Appointment, error) {
	sch, err := sch.normalize()
	if err != nil {
		return Appointment{}, err
	}
	if err := s.checkRefs(ctx, clinicID, &patientID, sch); err != nil {
		return Appointment{}, err
	}
	id, err := NewRepository(q).CreateMaintenance(ctx, clinicID, patientID, planID, sch)
	if errors.Is(err, errOverlap) {
		return Appointment{}, s.conflict(ctx, clinicID, uuid.Nil, sch)
	}
	if err != nil {
		return Appointment{}, err
	}
	return NewRepository(q).Get(ctx, clinicID, id)
}

// OpenMaintenance devolve a próxima manutenção do plano (ainda em aberto);
// nenhuma é ErrAppointmentNotFound.
func (s *Service) OpenMaintenance(ctx context.Context, clinicID, planID uuid.UUID) (Appointment, error) {
	return s.repo.OpenMaintenance(ctx, clinicID, planID)
}

// CancelMaintenance cancela, na transação q, a manutenção do plano ainda
// agendada ou confirmada.
func (s *Service) CancelMaintenance(ctx context.Context, q *db.Queries, clinicID, planID uuid.UUID, reason string) error {
	return NewRepository(q).CancelMaintenance(ctx, clinicID, planID, reason)
}

// SetStatus muda o status conforme as transições permitidas. reason é o
// motivo do cancelamento e só é aceito nele. Concluir a consulta dá baixa no
// estoque na mesma transação: materials nil usa a ficha técnica dos
// procedimentos feitos; materials preenchido (mesmo vazio) a substitui, e só
// é aceito na conclusão. Consulta cancelada ou com falta não dá baixa.
// followup (só na conclusão) agenda a próxima manutenção do plano na mesma
// transação: se falhar, a conclusão inteira volta. sig (só na conclusão) é o
// termo assinado, gerado e guardado na mesma transação; nil conclui sem
// assinatura.
func (s *Service) SetStatus(ctx context.Context, clinicID, userID, id uuid.UUID, to Status, reason *string, materials []inventory.Usage, followup *Followup, sig *Signature) (Appointment, error) {
	reason, err := cancellationReason(to, reason)
	if err != nil {
		return Appointment{}, err
	}
	if err := materialsError(to, materials); err != nil {
		return Appointment{}, err
	}
	if err := followupError(to, followup); err != nil {
		return Appointment{}, err
	}
	if err := signatureError(to, sig); err != nil {
		return Appointment{}, err
	}
	cur, err := s.repo.Get(ctx, clinicID, id)
	if err != nil {
		return Appointment{}, err
	}
	if !cur.Status.CanTransitionTo(to) {
		return Appointment{}, ErrInvalidTransition
	}
	if sig != nil {
		sig.CollectedBy = userID
	}
	if err := s.applyStatus(ctx, clinicID, userID, cur, to, reason, materials, followup, sig); err != nil {
		return Appointment{}, err
	}
	return s.repo.Get(ctx, clinicID, id)
}

// StatusHook é chamado, na transação da mudança de status, depois de gravar o
// novo status. Quem registra o hook (internal/server) leva a mudança a outros
// domínios sem que appointments os importe.
type StatusHook func(ctx context.Context, q *db.Queries, clinicID uuid.UUID, appt Appointment, to Status, followup *Followup, sig *Signature, now time.Time) error

// OnStatus registra um StatusHook; chamado na montagem do servidor. Os hooks
// rodam na ordem do registro.
func (s *Service) OnStatus(h StatusHook) { s.statusHooks = append(s.statusHooks, h) }

// applyStatus grava o novo status. Concluir dá a baixa de estoque e reabrir
// (de concluída) a estorna; com hook registrado, ele roda também. Tudo na
// mesma transação.
func (s *Service) applyStatus(ctx context.Context, clinicID, userID uuid.UUID, cur Appointment, to Status, reason *string, materials []inventory.Usage, followup *Followup, sig *Signature) error {
	if len(s.statusHooks) == 0 && to != StatusCompleted && cur.Status != StatusCompleted {
		return s.repo.SetStatus(ctx, clinicID, cur.ID, cur.Status, to, reason)
	}
	return database.WithTx(ctx, s.pool, func(q *db.Queries) error {
		if err := NewRepository(q).SetStatus(ctx, clinicID, cur.ID, cur.Status, to, reason); err != nil {
			return err
		}
		switch {
		case to == StatusCompleted:
			if err := s.inventory.RecordConsumption(ctx, q, clinicID, userID, cur.ID, materials); err != nil {
				return err
			}
		case cur.Status == StatusCompleted:
			if err := s.inventory.ReverseConsumption(ctx, q, clinicID, userID, cur.ID); err != nil {
				return err
			}
		}
		for _, hook := range s.statusHooks {
			if err := hook(ctx, q, clinicID, cur, to, followup, sig, s.now()); err != nil {
				return err
			}
		}
		return nil
	})
}

// Reopen volta a consulta concluída para em atendimento, estorna a baixa de
// estoque e cancela as cobranças de visita ainda não pagas (o StatusHook;
// com pagamento, 409), na mesma transação. Concluir de novo dá uma baixa e
// uma cobrança novas.
func (s *Service) Reopen(ctx context.Context, clinicID, userID, id uuid.UUID) (Appointment, error) {
	cur, err := s.repo.Get(ctx, clinicID, id)
	if err != nil {
		return Appointment{}, err
	}
	if cur.Status != StatusCompleted {
		return Appointment{}, ErrNotCompleted
	}
	if err := s.applyStatus(ctx, clinicID, userID, cur, StatusInTreatment, nil, nil, nil, nil); err != nil {
		return Appointment{}, err
	}
	return s.repo.Get(ctx, clinicID, id)
}

// ExpectedMaterials é a baixa que a ficha técnica prevê para a consulta,
// para o modal de conclusão.
func (s *Service) ExpectedMaterials(ctx context.Context, clinicID, id uuid.UUID) ([]inventory.Usage, error) {
	if _, err := s.repo.Get(ctx, clinicID, id); err != nil {
		return nil, err
	}
	return s.inventory.ExpectedConsumption(ctx, clinicID, id)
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
