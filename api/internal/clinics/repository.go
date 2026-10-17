package clinics

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/jardelkuhnen/odontoluna/api/internal/db"
)

type Repository struct {
	q *db.Queries
}

func NewRepository(q *db.Queries) *Repository {
	return &Repository{q: q}
}

func (r *Repository) Get(ctx context.Context, clinicID uuid.UUID) (Clinic, error) {
	return one(r.q.GetClinic(ctx, clinicID))
}

func (r *Repository) Update(ctx context.Context, clinicID uuid.UUID, d Data) (Clinic, error) {
	return one(r.q.UpdateClinic(ctx, db.UpdateClinicParams{
		ClinicID: clinicID, LegalName: d.LegalName, TradeName: d.TradeName,
		DocumentType: string(d.DocumentType), Document: d.Document, CroResponsible: d.CROResponsible,
		Email: d.Email, Phone: d.Phone, ZipCode: d.ZipCode, Street: d.Street, Number: d.Number,
		Complement: d.Complement, District: d.District, City: d.City, State: d.State,
		Timezone: d.Timezone,
	}))
}

func one(c db.Clinic, err error) (Clinic, error) {
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return Clinic{}, ErrClinicNotFound
	case err != nil:
		return Clinic{}, err
	}
	return toModel(c), nil
}

func toModel(c db.Clinic) Clinic {
	return Clinic{
		ID: c.ID,
		Data: Data{
			LegalName: c.LegalName, TradeName: c.TradeName, DocumentType: DocumentType(c.DocumentType),
			Document: c.Document, CROResponsible: c.CroResponsible, Email: c.Email, Phone: c.Phone,
			ZipCode: c.ZipCode, Street: c.Street, Number: c.Number, Complement: c.Complement,
			District: c.District, City: c.City, State: c.State, Timezone: c.Timezone,
		},
		CreatedAt: c.CreatedAt, UpdatedAt: c.UpdatedAt,
	}
}
