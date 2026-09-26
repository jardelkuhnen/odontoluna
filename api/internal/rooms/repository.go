package rooms

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/jardelkuhnen/odontoluna/api/internal/db"
)

const nameUniqueConstraint = "rooms_clinic_id_name_key"

type Repository struct {
	q *db.Queries
}

func NewRepository(q *db.Queries) *Repository {
	return &Repository{q: q}
}

// List devolve as salas ativas na ordem de exibição.
func (r *Repository) List(ctx context.Context, clinicID uuid.UUID) ([]Room, error) {
	rows, err := r.q.ListRooms(ctx, clinicID)
	if err != nil {
		return nil, err
	}
	out := make([]Room, len(rows))
	for i, row := range rows {
		out[i] = toModel(row)
	}
	return out, nil
}

func (r *Repository) Create(ctx context.Context, clinicID uuid.UUID, d Data) (Room, error) {
	return one(r.q.CreateRoom(ctx, db.CreateRoomParams{
		ClinicID: clinicID, Name: d.Name, Color: d.Color, Position: d.Position,
	}))
}

// Update altera uma sala ativa; arquivada é "não encontrada".
func (r *Repository) Update(ctx context.Context, clinicID, id uuid.UUID, d Data) (Room, error) {
	return one(r.q.UpdateRoom(ctx, db.UpdateRoomParams{
		ID: id, ClinicID: clinicID, Name: d.Name, Color: d.Color, Position: *d.Position,
	}))
}

func (r *Repository) Archive(ctx context.Context, clinicID, id uuid.UUID) error {
	n, err := r.q.ArchiveRoom(ctx, db.ArchiveRoomParams{ID: id, ClinicID: clinicID})
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrRoomNotFound
	}
	return nil
}

func one(r db.Room, err error) (Room, error) {
	var pgErr *pgconn.PgError
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return Room{}, ErrRoomNotFound
	case errors.As(err, &pgErr) && pgErr.ConstraintName == nameUniqueConstraint:
		return Room{}, ErrDuplicateName
	case err != nil:
		return Room{}, err
	}
	return toModel(r), nil
}

func toModel(r db.Room) Room {
	return Room{
		ID: r.ID, ClinicID: r.ClinicID, Name: r.Name, Color: r.Color, Position: r.Position,
		CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt,
	}
}
