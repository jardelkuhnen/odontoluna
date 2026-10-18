package procedures

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/jardelkuhnen/odontoluna/api/internal/db"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/br"
)

const (
	categoryNameUniqueConstraint = "procedure_categories_clinic_id_name_key"
	codeUniqueConstraint         = "procedures_clinic_id_code_key"
)

type Repository struct {
	q *db.Queries
}

func NewRepository(q *db.Queries) *Repository {
	return &Repository{q: q}
}

// ListCategories devolve as categorias ativas na ordem de exibição.
func (r *Repository) ListCategories(ctx context.Context, clinicID uuid.UUID) ([]Category, error) {
	rows, err := r.q.ListProcedureCategories(ctx, clinicID)
	if err != nil {
		return nil, err
	}
	out := make([]Category, len(rows))
	for i, row := range rows {
		out[i] = toCategory(row)
	}
	return out, nil
}

func (r *Repository) CreateCategory(ctx context.Context, clinicID uuid.UUID, d CategoryData) (Category, error) {
	return oneCategory(r.q.CreateProcedureCategory(ctx, db.CreateProcedureCategoryParams{
		ClinicID: clinicID, Name: d.Name, Position: d.Position,
	}))
}

// UpdateCategory altera uma categoria ativa; arquivada é "não encontrada".
func (r *Repository) UpdateCategory(ctx context.Context, clinicID, id uuid.UUID, d CategoryData) (Category, error) {
	return oneCategory(r.q.UpdateProcedureCategory(ctx, db.UpdateProcedureCategoryParams{
		ID: id, ClinicID: clinicID, Name: d.Name, Position: *d.Position,
	}))
}

func (r *Repository) ArchiveCategory(ctx context.Context, clinicID, id uuid.UUID) error {
	n, err := r.q.ArchiveProcedureCategory(ctx, db.ArchiveProcedureCategoryParams{ID: id, ClinicID: clinicID})
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrCategoryNotFound
	}
	return nil
}

// LockCategory trava a categoria até o fim da transação e diz se ela é
// ativa; categoria inexistente (ou de outra clínica) é inativa.
func (r *Repository) LockCategory(ctx context.Context, clinicID, id uuid.UUID) (bool, error) {
	active, err := r.q.LockProcedureCategory(ctx, db.LockProcedureCategoryParams{ID: id, ClinicID: clinicID})
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	return active, err
}

// HasCategories diz se a clínica tem alguma categoria, mesmo arquivada.
func (r *Repository) HasCategories(ctx context.Context, clinicID uuid.UUID) (bool, error) {
	return r.q.HasProcedureCategories(ctx, clinicID)
}

func (r *Repository) CountActiveInCategory(ctx context.Context, clinicID, categoryID uuid.UUID) (int64, error) {
	return r.q.CountActiveProceduresInCategory(ctx, db.CountActiveProceduresInCategoryParams{
		ClinicID: clinicID, CategoryID: categoryID,
	})
}

// List devolve a página de procedimentos ativos e o total.
func (r *Repository) List(ctx context.Context, clinicID uuid.UUID, f ListFilter) ([]Procedure, int64, error) {
	pattern := searchPattern(f.Query)
	rows, err := r.q.ListProcedures(ctx, db.ListProceduresParams{
		ClinicID: clinicID, CategoryID: f.CategoryID, Pattern: pattern,
		PageLimit: f.Page.Limit(), PageOffset: f.Page.Offset(),
	})
	if err != nil {
		return nil, 0, err
	}
	total, err := r.q.CountProcedures(ctx, db.CountProceduresParams{
		ClinicID: clinicID, CategoryID: f.CategoryID, Pattern: pattern,
	})
	if err != nil {
		return nil, 0, err
	}
	out := make([]Procedure, len(rows))
	for i, row := range rows {
		out[i] = toModel(row)
	}
	return out, total, nil
}

func (r *Repository) Get(ctx context.Context, clinicID, id uuid.UUID) (Procedure, error) {
	return one(r.q.GetProcedure(ctx, db.GetProcedureParams{ID: id, ClinicID: clinicID}))
}

func (r *Repository) Create(ctx context.Context, clinicID uuid.UUID, d Data) (Procedure, error) {
	return one(r.q.CreateProcedure(ctx, db.CreateProcedureParams{
		ClinicID: clinicID, CategoryID: d.CategoryID, Code: d.Code, Name: d.Name,
		Description: d.Description, PriceCents: int64(d.PriceCents), DurationMinutes: d.DurationMinutes,
	}))
}

// Update altera um procedimento ativo; arquivado é "não encontrado".
func (r *Repository) Update(ctx context.Context, clinicID, id uuid.UUID, d Data) (Procedure, error) {
	return one(r.q.UpdateProcedure(ctx, db.UpdateProcedureParams{
		ID: id, ClinicID: clinicID, CategoryID: d.CategoryID, Code: d.Code, Name: d.Name,
		Description: d.Description, PriceCents: int64(d.PriceCents), DurationMinutes: d.DurationMinutes,
	}))
}

func (r *Repository) Archive(ctx context.Context, clinicID, id uuid.UUID) error {
	n, err := r.q.ArchiveProcedure(ctx, db.ArchiveProcedureParams{ID: id, ClinicID: clinicID})
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrProcedureNotFound
	}
	return nil
}

func oneCategory(c db.ProcedureCategory, err error) (Category, error) {
	var pgErr *pgconn.PgError
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return Category{}, ErrCategoryNotFound
	case errors.As(err, &pgErr) && pgErr.ConstraintName == categoryNameUniqueConstraint:
		return Category{}, ErrDuplicateCategoryName
	case err != nil:
		return Category{}, err
	}
	return toCategory(c), nil
}

func one(p db.Procedure, err error) (Procedure, error) {
	var pgErr *pgconn.PgError
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return Procedure{}, ErrProcedureNotFound
	case errors.As(err, &pgErr) && pgErr.ConstraintName == codeUniqueConstraint:
		return Procedure{}, ErrDuplicateCode
	case err != nil:
		return Procedure{}, err
	}
	return toModel(p), nil
}

func toCategory(c db.ProcedureCategory) Category {
	return Category{
		ID: c.ID, ClinicID: c.ClinicID, Name: c.Name, Position: c.Position,
		CreatedAt: c.CreatedAt, UpdatedAt: c.UpdatedAt,
	}
}

func toModel(p db.Procedure) Procedure {
	return Procedure{
		ID: p.ID, ClinicID: p.ClinicID,
		Data: Data{
			CategoryID: p.CategoryID, Code: p.Code, Name: p.Name, Description: p.Description,
			PriceCents: br.Cents(p.PriceCents), DurationMinutes: p.DurationMinutes,
		},
		CreatedAt: p.CreatedAt, UpdatedAt: p.UpdatedAt,
	}
}
