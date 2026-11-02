package appointments

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/jardelkuhnen/odontoluna/api/internal/db"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/httpx"
)

// exclusionViolation é o código do Postgres para as restrições
// appointments_room_overlap e appointments_dentist_overlap.
const exclusionViolation = "23P01"

// deadlockDetected: duas gravações simultâneas do mesmo horário esperam uma
// pela outra, uma em cada restrição (sala e dentista). O Postgres aborta uma
// delas; para quem perdeu, o horário já foi tomado pela outra.
const deadlockDetected = "40P01"

// errOverlap: a gravação bateu numa consulta da mesma sala ou dentista. O
// service busca a consulta conflitante e devolve um ConflictError.
var errOverlap = errors.New("appointments: schedule overlap")

type Repository struct {
	q *db.Queries
}

func NewRepository(q *db.Queries) *Repository {
	return &Repository{q: q}
}

func (r *Repository) Create(ctx context.Context, clinicID, patientID uuid.UUID, s Schedule) (uuid.UUID, error) {
	id, err := r.q.CreateAppointment(ctx, db.CreateAppointmentParams{
		ClinicID: clinicID, PatientID: patientID, DentistID: s.DentistID, RoomID: s.RoomID,
		StartsAt: s.StartsAt, EndsAt: s.EndsAt, Reason: s.Reason,
	})
	return id, writeErr(err)
}

// CreateMaintenance grava a consulta de manutenção ligada ao plano.
func (r *Repository) CreateMaintenance(ctx context.Context, clinicID, patientID, planID uuid.UUID, s Schedule) (uuid.UUID, error) {
	id, err := r.q.CreateMaintenanceAppointment(ctx, db.CreateMaintenanceAppointmentParams{
		ClinicID: clinicID, PatientID: patientID, DentistID: s.DentistID, RoomID: s.RoomID,
		StartsAt: s.StartsAt, EndsAt: s.EndsAt, Reason: s.Reason, TreatmentPlanID: &planID,
	})
	return id, writeErr(err)
}

// OpenMaintenance devolve a manutenção em aberto do plano; nenhuma é
// ErrAppointmentNotFound.
func (r *Repository) OpenMaintenance(ctx context.Context, clinicID, planID uuid.UUID) (Appointment, error) {
	return one(r.q.OpenPlanMaintenance(ctx, db.OpenPlanMaintenanceParams{ClinicID: clinicID, PlanID: &planID}))
}

// CancelMaintenance cancela a manutenção do plano que ainda não começou.
func (r *Repository) CancelMaintenance(ctx context.Context, clinicID, planID uuid.UUID, reason string) error {
	_, err := r.q.CancelPlanMaintenance(ctx, db.CancelPlanMaintenanceParams{ClinicID: clinicID, PlanID: &planID, Reason: &reason})
	return err
}

func (r *Repository) Get(ctx context.Context, clinicID, id uuid.UUID) (Appointment, error) {
	return one(r.q.GetAppointment(ctx, db.GetAppointmentParams{ID: id, ClinicID: clinicID}))
}

// UpdateSchedule grava se o status ainda é status; senão devolve ErrChanged.
func (r *Repository) UpdateSchedule(ctx context.Context, clinicID, id uuid.UUID, status Status, s Schedule) error {
	n, err := r.q.UpdateAppointmentSchedule(ctx, db.UpdateAppointmentScheduleParams{
		ID: id, ClinicID: clinicID, Status: string(status), DentistID: s.DentistID, RoomID: s.RoomID,
		StartsAt: s.StartsAt, EndsAt: s.EndsAt, Reason: s.Reason,
	})
	return changed(n, writeErr(err))
}

// SetStatus grava se o status ainda é from; senão devolve ErrChanged.
func (r *Repository) SetStatus(ctx context.Context, clinicID, id uuid.UUID, from, to Status, cancellationReason *string) error {
	n, err := r.q.SetAppointmentStatus(ctx, db.SetAppointmentStatusParams{
		ID: id, ClinicID: clinicID, FromStatus: string(from), ToStatus: string(to),
		CancellationReason: cancellationReason,
	})
	return changed(n, err)
}

// FindConflict devolve a consulta que ocupa a sala ou o dentista de s,
// ignorando excludeID; nenhuma é ErrAppointmentNotFound.
func (r *Repository) FindConflict(ctx context.Context, clinicID, excludeID uuid.UUID, s Schedule) (Appointment, error) {
	return one(r.q.FindAppointmentConflict(ctx, db.FindAppointmentConflictParams{
		ClinicID: clinicID, ExcludeID: excludeID, RoomID: s.RoomID, DentistID: s.DentistID,
		StartsAt: s.StartsAt, EndsAt: s.EndsAt,
	}))
}

func (r *Repository) List(ctx context.Context, clinicID uuid.UUID, f ListFilter) ([]Appointment, error) {
	rows, err := r.q.ListAppointments(ctx, db.ListAppointmentsParams{
		ClinicID: clinicID, FromTime: f.From, ToTime: f.To,
		RoomID: f.RoomID, DentistID: f.DentistID, PatientID: f.PatientID,
	})
	return many(rows, err)
}

func (r *Repository) ListByPatient(ctx context.Context, clinicID, patientID uuid.UUID, upcoming bool, now time.Time, p httpx.Pagination) ([]Appointment, int64, error) {
	total, err := r.q.CountPatientAppointments(ctx, db.CountPatientAppointmentsParams{
		ClinicID: clinicID, PatientID: patientID, Now: now, Upcoming: upcoming,
	})
	if err != nil {
		return nil, 0, err
	}
	out, err := many(r.q.ListPatientAppointments(ctx, db.ListPatientAppointmentsParams{
		ClinicID: clinicID, PatientID: patientID, Now: now, Upcoming: upcoming,
		PageLimit: p.Limit(), PageOffset: p.Offset(),
	}))
	return out, total, err
}

// writeErr traduz a violação das restrições de sobreposição.
func writeErr(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && (pgErr.Code == exclusionViolation || pgErr.Code == deadlockDetected) {
		return errOverlap
	}
	return err
}

// changed: nenhuma linha gravada quer dizer que o status mudou desde a leitura.
func changed(n int64, err error) error {
	if err == nil && n == 0 {
		return ErrChanged
	}
	return err
}

func one(a db.AppointmentDetail, err error) (Appointment, error) {
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return Appointment{}, ErrAppointmentNotFound
	case err != nil:
		return Appointment{}, err
	}
	return toModel(a), nil
}

func many(rows []db.AppointmentDetail, err error) ([]Appointment, error) {
	if err != nil {
		return nil, err
	}
	out := make([]Appointment, len(rows))
	for i, a := range rows {
		out[i] = toModel(a)
	}
	return out, nil
}

func toModel(a db.AppointmentDetail) Appointment {
	return Appointment{
		ID: a.ID, ClinicID: a.ClinicID, PatientID: a.PatientID,
		Schedule: Schedule{
			DentistID: a.DentistID, RoomID: a.RoomID, StartsAt: a.StartsAt, EndsAt: a.EndsAt,
			Reason: a.Reason,
		},
		Status: Status(a.Status), StatusChangedAt: a.StatusChangedAt,
		CancellationReason: a.CancellationReason,
		TreatmentPlanID:    a.TreatmentPlanID, Maintenance: a.Maintenance,
		SignatureDocumentID: a.SignatureDocumentID,
		PatientName:         a.PatientName, DentistName: a.DentistName, RoomName: a.RoomName,
		CreatedAt: a.CreatedAt, UpdatedAt: a.UpdatedAt,
	}
}
