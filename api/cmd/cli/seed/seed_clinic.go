package seed

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/jardelkuhnen/odontoluna/api/internal/db"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/auth"
)

// Password é a senha de todos os usuários demo (AGENTS.md §12).
const Password = "demo1234"

// Dados vindos do DentalPin (backend/app/seeds/demo_data.py, pt-BR).
var (
	demoClinic = db.CreateClinicParams{
		LegalName:      ptr("Clínica Odontológica Demo Ltda"),
		TradeName:      "Clínica Odontológica Demo",
		DocumentType:   "cnpj",
		Document:       "12345678000195", // CNPJ fictício com dígitos verificadores válidos
		CroResponsible: ptr("CRO-SP 48123"),
		Email:          ptr("contato@demo.odontoluna.dev"),
		Phone:          ptr("1134567890"),
		ZipCode:        ptr("01310100"),
		Street:         ptr("Avenida Paulista"),
		Number:         ptr("1000"),
		District:       ptr("Bela Vista"),
		City:           ptr("São Paulo"),
		State:          ptr("SP"),
	}

	// O admin vem primeiro: é por ele que a clínica já criada é encontrada.
	demoUsers = []struct {
		name, email string
		role        auth.Role
		cro         *string
	}{
		{"Ricardo Almeida Souza", "admin@demo.odontoluna.dev", auth.Admin, nil},
		{"Mariana Costa Oliveira", "dentista@demo.odontoluna.dev", auth.Dentist, ptr("CRO-SP 48123")},
		{"Juliana Nascimento Rocha", "recepcao@demo.odontoluna.dev", auth.Reception, nil},
	}
)

// seedClinic cria a clínica demo e a equipe, com e-mail verificado. O que
// já existe (pelo e-mail do usuário) é mantido como está.
func seedClinic(ctx context.Context, q *db.Queries) (uuid.UUID, error) {
	clinicID, err := demoClinicID(ctx, q)
	if err != nil {
		return uuid.Nil, err
	}

	hash, err := auth.HashPassword(Password)
	if err != nil {
		return uuid.Nil, err
	}
	now := time.Now()
	for _, u := range demoUsers {
		_, err := q.GetUserByEmail(ctx, u.email)
		if err == nil {
			continue
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return uuid.Nil, fmt.Errorf("get user %s: %w", u.email, err)
		}
		if _, err := q.CreateUser(ctx, db.CreateUserParams{
			ClinicID:        clinicID,
			Name:            u.name,
			Email:           u.email,
			PasswordHash:    hash,
			Role:            string(u.role),
			Cro:             u.cro,
			EmailVerifiedAt: &now,
		}); err != nil {
			return uuid.Nil, fmt.Errorf("create user %s: %w", u.email, err)
		}
	}
	return clinicID, nil
}

// demoClinicID devolve a clínica do admin demo, criando-a na primeira vez.
func demoClinicID(ctx context.Context, q *db.Queries) (uuid.UUID, error) {
	admin, err := q.GetUserByEmail(ctx, demoUsers[0].email)
	if err == nil {
		return admin.ClinicID, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, fmt.Errorf("get demo admin: %w", err)
	}
	c, err := q.CreateClinic(ctx, demoClinic)
	if err != nil {
		return uuid.Nil, fmt.Errorf("create clinic: %w", err)
	}
	return c.ID, nil
}

func ptr[T any](v T) *T { return &v }
