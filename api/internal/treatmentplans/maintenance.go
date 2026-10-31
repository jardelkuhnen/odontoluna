package treatmentplans

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"

	"github.com/jardelkuhnen/odontoluna/api/internal/appointments"
	"github.com/jardelkuhnen/odontoluna/api/internal/db"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/br"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/database"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/httpx"
)

// defaultMaintenanceIntervalDays é o intervalo do plano quando o cliente não
// informa.
const defaultMaintenanceIntervalDays = 30

// suggestStart é o início sugerido da próxima manutenção: a data da consulta
// mais interval dias, trazida ao dia da semana da consulta (o mais próximo,
// o anterior se empatar), no mesmo horário de parede de loc. Nunca cai no dia
// da consulta nem antes dele.
func suggestStart(from time.Time, interval int, loc *time.Location) time.Time {
	from = from.In(loc)
	target := time.Date(from.Year(), from.Month(), from.Day()+interval, from.Hour(), from.Minute(), from.Second(), from.Nanosecond(), loc)
	shift := (int(from.Weekday()) - int(target.Weekday()) + 7) % 7
	if shift > 3 {
		shift -= 7
	}
	got := target.AddDate(0, 0, shift)
	if y, m, d := from.Date(); !got.After(time.Date(y, m, d, 23, 59, 59, 0, loc)) {
		got = got.AddDate(0, 0, 7)
	}
	return got
}

// Suggestion é o bloco "Próxima manutenção" do modal de conclusão: o plano
// da manutenção feita na consulta e, ou a manutenção já marcada (Existing), ou
// o horário sugerido (Schedule: mesmo dentista, sala e duração).
type Suggestion struct {
	PlanID       uuid.UUID
	PlanNumber   int32
	PlanTitle    string
	IntervalDays int32
	Existing     *appointments.Appointment
	Schedule     appointments.Schedule
	DentistName  string
	RoomName     string
}

// NextMaintenance sugere a próxima manutenção a partir da consulta: nil se
// ela não registrou manutenção de plano ativo. Consulta inexistente ou de
// outra clínica é ErrAppointmentNotFound.
func (s *Service) NextMaintenance(ctx context.Context, clinicID, appointmentID uuid.UUID) (*Suggestion, error) {
	appt, err := s.appts.Get(ctx, clinicID, appointmentID)
	if err != nil {
		return nil, err
	}
	sessions, err := s.repo.MaintenanceSessions(ctx, clinicID, appointmentID)
	if err != nil {
		return nil, err
	}
	for _, ms := range sessions {
		plan, err := s.repo.Get(ctx, clinicID, ms.PlanID, time.Time{})
		if err != nil {
			return nil, err
		}
		if plan.Status != StatusActive {
			continue
		}
		out := &Suggestion{PlanID: plan.ID, PlanNumber: plan.Number, PlanTitle: plan.Title, IntervalDays: plan.MaintenanceIntervalDays}
		open, err := s.appts.OpenMaintenance(ctx, clinicID, plan.ID)
		switch {
		case err == nil:
			out.Existing = &open
		case errors.Is(err, appointments.ErrAppointmentNotFound):
			start := suggestStart(appt.StartsAt, int(plan.MaintenanceIntervalDays), br.SaoPaulo)
			out.Schedule = appt.Schedule
			out.Schedule.StartsAt, out.Schedule.EndsAt = start, start.Add(appt.EndsAt.Sub(appt.StartsAt))
			out.Schedule.Reason = nil
			out.DentistName, out.RoomName = appt.DentistName, appt.RoomName
		default:
			return nil, err
		}
		return out, nil
	}
	return nil, nil
}

// ScheduleMaintenance marca a próxima manutenção do plano ativo (botão
// "agendar" da tela do plano). Só uma em aberto por plano; dentista ou sala
// ocupados são 409, como em qualquer consulta.
func (s *Service) ScheduleMaintenance(ctx context.Context, clinicID, planID uuid.UUID, sch appointments.Schedule, now time.Time) (appointments.Appointment, error) {
	var out appointments.Appointment
	err := database.WithTx(ctx, s.pool, func(q *db.Queries) error {
		cur, err := NewRepository(q).Lock(ctx, clinicID, planID)
		if err != nil {
			return err
		}
		out, err = s.createMaintenance(ctx, q, clinicID, cur, sch, now)
		return err
	})
	return out, err
}

// createMaintenance confere, com o plano travado, que ele está ativo, que o
// horário é futuro e que não há outra manutenção em aberto, e grava.
func (s *Service) createMaintenance(ctx context.Context, q *db.Queries, clinicID uuid.UUID, plan Plan, sch appointments.Schedule, now time.Time) (appointments.Appointment, error) {
	if plan.Status != StatusActive {
		return appointments.Appointment{}, ErrMaintenanceNotActive
	}
	if !sch.StartsAt.After(now) {
		return appointments.Appointment{}, httpx.ValidationError(map[string]string{"starts_at": "Deve ser no futuro"})
	}
	_, err := s.appts.OpenMaintenance(ctx, clinicID, plan.ID)
	if err == nil {
		return appointments.Appointment{}, ErrMaintenanceExists
	}
	if !errors.Is(err, appointments.ErrAppointmentNotFound) {
		return appointments.Appointment{}, err
	}
	return s.appts.CreateMaintenance(ctx, q, clinicID, plan.PatientID, plan.ID, sch)
}

// scheduleFollowup agenda a próxima manutenção pedida na conclusão da
// consulta: o plano precisa ter manutenção registrada nela, e dentista e sala
// são os da consulta. Roda na transação da conclusão.
func (s *Service) scheduleFollowup(ctx context.Context, q *db.Queries, clinicID uuid.UUID, appt appointments.Appointment, f appointments.Followup, now time.Time) error {
	repo := NewRepository(q)
	sessions, err := repo.MaintenanceSessions(ctx, clinicID, appt.ID)
	if err != nil {
		return err
	}
	found := false
	for _, ms := range sessions {
		found = found || ms.PlanID == f.PlanID
	}
	if !found {
		return httpx.ValidationError(map[string]string{"next_maintenance": "O plano não tem manutenção registrada nesta consulta"})
	}
	plan, err := repo.Lock(ctx, clinicID, f.PlanID)
	if err != nil {
		return err
	}
	sch := appt.Schedule
	sch.StartsAt, sch.EndsAt, sch.Reason = f.StartsAt, f.EndsAt, nil
	_, err = s.createMaintenance(ctx, q, clinicID, plan, sch, now)
	return err
}

// PendingMaintenance lista os planos ativos de ortodontia sem manutenção
// marcada, os de visita mais antiga primeiro, com a data da última visita.
func (s *Service) PendingMaintenance(ctx context.Context, clinicID uuid.UUID, p httpx.Pagination) ([]PendingPlan, int64, error) {
	return s.repo.PendingMaintenance(ctx, clinicID, p)
}

// PendingPlan é um plano à espera da próxima manutenção.
type PendingPlan struct {
	Plan
	LastVisitAt *time.Time
}
