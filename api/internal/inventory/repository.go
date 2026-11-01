package inventory

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/jardelkuhnen/odontoluna/api/internal/db"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/httpx"
)

// nameUniqueConstraint é o índice único (clínica, nome em minúsculas).
const nameUniqueConstraint = "materials_clinic_id_name_key"

type Repository struct {
	q *db.Queries
}

func NewRepository(q *db.Queries) *Repository {
	return &Repository{q: q}
}

// ListFilter: BelowMin só devolve os materiais em alerta; Search filtra por
// parte do nome.
type ListFilter struct {
	BelowMin bool
	Search   string
}

func (r *Repository) List(ctx context.Context, clinicID uuid.UUID, f ListFilter, p httpx.Pagination) ([]Material, int64, error) {
	total, err := r.q.CountMaterials(ctx, db.CountMaterialsParams{ClinicID: clinicID, BelowMin: f.BelowMin, Search: f.Search})
	if err != nil {
		return nil, 0, err
	}
	rows, err := r.q.ListMaterials(ctx, db.ListMaterialsParams{
		ClinicID: clinicID, BelowMin: f.BelowMin, Search: f.Search, PageLimit: p.Limit(), PageOffset: p.Offset(),
	})
	if err != nil {
		return nil, 0, err
	}
	out := make([]Material, len(rows))
	for i, row := range rows {
		out[i] = toMaterial(db.GetMaterialRow(row))
	}
	return out, total, nil
}

func (r *Repository) Get(ctx context.Context, clinicID, id uuid.UUID) (Material, error) {
	row, err := r.q.GetMaterial(ctx, db.GetMaterialParams{ID: id, ClinicID: clinicID})
	if errors.Is(err, pgx.ErrNoRows) {
		return Material{}, ErrMaterialNotFound
	}
	return toMaterial(row), err
}

func (r *Repository) Create(ctx context.Context, clinicID uuid.UUID, d Data) (uuid.UUID, error) {
	id, err := r.q.InsertMaterial(ctx, db.InsertMaterialParams{
		ClinicID: clinicID, Name: d.Name, Unit: string(d.Unit), MinStock: d.MinStock,
	})
	return id, nameErr(err)
}

func (r *Repository) Update(ctx context.Context, clinicID, id uuid.UUID, d Data) error {
	n, err := r.q.UpdateMaterial(ctx, db.UpdateMaterialParams{
		ID: id, ClinicID: clinicID, Name: d.Name, Unit: string(d.Unit), MinStock: d.MinStock, Active: d.Active,
	})
	if err = nameErr(err); err != nil {
		return err
	}
	if n == 0 {
		return ErrMaterialNotFound
	}
	return nil
}

// Lock trava o material até o fim da transação e devolve o saldo.
func (r *Repository) Lock(ctx context.Context, clinicID, id uuid.UUID) (float64, error) {
	balance, err := r.q.LockMaterial(ctx, db.LockMaterialParams{ID: id, ClinicID: clinicID})
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, ErrMaterialNotFound
	}
	return balance, err
}

// NewMovement é um lançamento a gravar.
type NewMovement struct {
	MaterialID    uuid.UUID
	Kind          Kind
	Quantity      float64
	UnitCostCents *int64
	Reason        *string
	AppointmentID *uuid.UUID
	// PlanSessionID liga a baixa (ou o estorno) à sessão do plano que a gerou.
	PlanSessionID *uuid.UUID
	CreatedBy     uuid.UUID
}

func (r *Repository) AddMovement(ctx context.Context, clinicID uuid.UUID, m NewMovement) error {
	return r.q.InsertStockMovement(ctx, db.InsertStockMovementParams{
		ClinicID: clinicID, MaterialID: m.MaterialID, Kind: string(m.Kind), Quantity: m.Quantity,
		UnitCostCents: m.UnitCostCents, Reason: m.Reason, AppointmentID: m.AppointmentID, PlanSessionID: m.PlanSessionID, CreatedBy: m.CreatedBy,
	})
}

func (r *Repository) Movements(ctx context.Context, clinicID, materialID uuid.UUID, p httpx.Pagination) ([]Movement, int64, error) {
	total, err := r.q.CountStockMovements(ctx, db.CountStockMovementsParams{ClinicID: clinicID, MaterialID: materialID})
	if err != nil {
		return nil, 0, err
	}
	rows, err := r.q.ListStockMovements(ctx, db.ListStockMovementsParams{
		ClinicID: clinicID, MaterialID: materialID, PageLimit: p.Limit(), PageOffset: p.Offset(),
	})
	if err != nil {
		return nil, 0, err
	}
	out := make([]Movement, len(rows))
	for i, row := range rows {
		out[i] = Movement{
			ID: row.ID, MaterialID: row.MaterialID, Kind: Kind(row.Kind), Quantity: row.Quantity,
			UnitCostCents: row.UnitCostCents, Reason: row.Reason, AppointmentID: row.AppointmentID,
			CreatedBy: row.CreatedBy, CreatedAt: row.CreatedAt,
		}
	}
	return out, total, nil
}

func (r *Repository) ProcedureMaterials(ctx context.Context, clinicID, procedureID uuid.UUID) ([]Usage, error) {
	rows, err := r.q.ListProcedureMaterials(ctx, db.ListProcedureMaterialsParams{ClinicID: clinicID, ProcedureID: procedureID})
	if err != nil {
		return nil, err
	}
	out := make([]Usage, len(rows))
	for i, row := range rows {
		out[i] = Usage{MaterialID: row.MaterialID, MaterialName: row.MaterialName, Unit: Unit(row.Unit), Quantity: row.Quantity}
	}
	return out, nil
}

func (r *Repository) ReplaceProcedureMaterials(ctx context.Context, clinicID, procedureID uuid.UUID, items []Usage) error {
	if err := r.q.DeleteProcedureMaterials(ctx, db.DeleteProcedureMaterialsParams{ClinicID: clinicID, ProcedureID: procedureID}); err != nil {
		return err
	}
	for _, it := range items {
		err := r.q.InsertProcedureMaterial(ctx, db.InsertProcedureMaterialParams{
			ClinicID: clinicID, ProcedureID: procedureID, MaterialID: it.MaterialID, Quantity: it.Quantity,
		})
		if err != nil {
			return err
		}
	}
	return nil
}

// SheetConsumption é a baixa que a ficha técnica manda para a consulta.
func (r *Repository) SheetConsumption(ctx context.Context, clinicID, appointmentID uuid.UUID) ([]Usage, error) {
	rows, err := r.q.AppointmentSheetConsumption(ctx, db.AppointmentSheetConsumptionParams{ClinicID: clinicID, AppointmentID: appointmentID})
	if err != nil {
		return nil, err
	}
	out := make([]Usage, len(rows))
	for i, row := range rows {
		out[i] = Usage{MaterialID: row.MaterialID, MaterialName: row.MaterialName, Unit: Unit(row.Unit), Quantity: row.Quantity}
	}
	return out, nil
}

// NetConsumption é o que a consulta ainda tem baixado (baixas menos estornos).
func (r *Repository) NetConsumption(ctx context.Context, clinicID, appointmentID uuid.UUID) ([]Usage, error) {
	rows, err := r.q.AppointmentNetConsumption(ctx, db.AppointmentNetConsumptionParams{ClinicID: clinicID, AppointmentID: &appointmentID})
	if err != nil {
		return nil, err
	}
	out := make([]Usage, len(rows))
	for i, row := range rows {
		out[i] = Usage{MaterialID: row.MaterialID, Quantity: row.Quantity}
	}
	return out, nil
}

// SessionNetConsumption é o que a sessão do plano ainda tem baixado.
func (r *Repository) SessionNetConsumption(ctx context.Context, clinicID, sessionID uuid.UUID) ([]Usage, error) {
	rows, err := r.q.SessionNetConsumption(ctx, db.SessionNetConsumptionParams{ClinicID: clinicID, PlanSessionID: &sessionID})
	if err != nil {
		return nil, err
	}
	out := make([]Usage, len(rows))
	for i, row := range rows {
		out[i] = Usage{MaterialID: row.MaterialID, Quantity: row.Quantity}
	}
	return out, nil
}

// CountInClinic diz quantos dos ids são materiais da clínica.
func (r *Repository) CountInClinic(ctx context.Context, clinicID uuid.UUID, ids []uuid.UUID) (int64, error) {
	return r.q.CountClinicMaterials(ctx, db.CountClinicMaterialsParams{ClinicID: clinicID, Ids: ids})
}

func nameErr(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.ConstraintName == nameUniqueConstraint {
		return ErrNameTaken
	}
	return err
}

func toMaterial(row db.GetMaterialRow) Material {
	return Material{
		ID:        row.ID,
		Data:      Data{Name: row.Name, Unit: Unit(row.Unit), MinStock: row.MinStock, Active: row.Active},
		Balance:   row.Balance,
		BelowMin:  row.BelowMin != nil && *row.BelowMin,
		CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt,
	}
}
