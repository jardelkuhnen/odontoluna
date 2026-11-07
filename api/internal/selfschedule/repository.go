package selfschedule

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/jardelkuhnen/odontoluna/api/internal/db"
)

// uniqueViolation é o código do Postgres para channel_destinations_channel_destination_key.
const uniqueViolation = "23505"

type Repository struct {
	q *db.Queries
}

func NewRepository(q *db.Queries) *Repository {
	return &Repository{q: q}
}

// confirmation é a linha de self_service_confirmations.
type confirmation struct {
	ID            uuid.UUID
	ClinicID      uuid.UUID
	PatientID     uuid.UUID
	Operation     Operation
	AppointmentID *uuid.UUID
	DentistID     *uuid.UUID
	RoomID        *uuid.UUID
	StartsAt      *time.Time
	EndsAt        *time.Time
	ExpiresAt     time.Time
	UsedAt        *time.Time
}

// ClinicByDestination devolve a clínica do destino ativo do canal.
func (r *Repository) ClinicByDestination(ctx context.Context, channel, destination string) (uuid.UUID, error) {
	id, err := r.q.ResolveChannelDestination(ctx, db.ResolveChannelDestinationParams{Channel: channel, Destination: destination})
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, ErrUnknownDestination
	}
	return id, err
}

// BindDestination vincula o destino do canal à clínica.
func (r *Repository) BindDestination(ctx context.Context, clinicID uuid.UUID, channel, destination string) error {
	_, err := r.q.BindChannelDestination(ctx, db.BindChannelDestinationParams{ClinicID: clinicID, Channel: channel, Destination: destination})
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == uniqueViolation {
		return ErrDestinationTaken
	}
	return err
}

func (r *Repository) ChangeNotice(ctx context.Context, clinicID uuid.UUID) (int, error) {
	n, err := r.q.GetChangeNotice(ctx, clinicID)
	return int(n), err
}

func (r *Repository) SetChangeNotice(ctx context.Context, clinicID uuid.UUID, minutes int) (int, error) {
	n, err := r.q.SetChangeNotice(ctx, db.SetChangeNoticeParams{ClinicID: clinicID, ChangeNoticeMinutes: int32(minutes)})
	return int(n), err
}

func (r *Repository) CreateConfirmation(ctx context.Context, c confirmation) (confirmation, error) {
	row, err := r.q.CreateConfirmation(ctx, db.CreateConfirmationParams{
		ClinicID: c.ClinicID, PatientID: c.PatientID, Operation: string(c.Operation),
		AppointmentID: c.AppointmentID, DentistID: c.DentistID, RoomID: c.RoomID,
		StartsAt: c.StartsAt, EndsAt: c.EndsAt, ExpiresAt: c.ExpiresAt,
	})
	return toConfirmation(row), err
}

// Claim marca a confirmação como usada se ela é do paciente, não foi usada e
// não expirou em now. Só uma de várias chamadas simultâneas a recebe; as
// outras recebem ok=false.
func (r *Repository) Claim(ctx context.Context, clinicID, patientID, id uuid.UUID, now time.Time) (c confirmation, ok bool, err error) {
	row, err := r.q.ClaimConfirmation(ctx, db.ClaimConfirmationParams{ID: id, ClinicID: clinicID, PatientID: patientID, Now: &now})
	if errors.Is(err, pgx.ErrNoRows) {
		return confirmation{}, false, nil
	}
	return toConfirmation(row), err == nil, err
}

// Confirmation devolve a confirmação do paciente; de outro paciente ou
// clínica é ErrConfirmationNotFound.
func (r *Repository) Confirmation(ctx context.Context, clinicID, patientID, id uuid.UUID) (confirmation, error) {
	row, err := r.q.GetConfirmation(ctx, db.GetConfirmationParams{ID: id, ClinicID: clinicID, PatientID: patientID})
	if errors.Is(err, pgx.ErrNoRows) {
		return confirmation{}, ErrConfirmationNotFound
	}
	return toConfirmation(row), err
}

func toConfirmation(c db.SelfServiceConfirmation) confirmation {
	return confirmation{
		ID: c.ID, ClinicID: c.ClinicID, PatientID: c.PatientID, Operation: Operation(c.Operation),
		AppointmentID: c.AppointmentID, DentistID: c.DentistID, RoomID: c.RoomID,
		StartsAt: c.StartsAt, EndsAt: c.EndsAt, ExpiresAt: c.ExpiresAt, UsedAt: c.UsedAt,
	}
}
