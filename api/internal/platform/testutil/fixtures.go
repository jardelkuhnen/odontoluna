package testutil

import (
	"context"
	"fmt"
	"math/rand/v2"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/jardelkuhnen/odontoluna/api/internal/db"
)

// Papéis dos usuários (AGENTS.md §7).
const (
	RoleAdmin     = "admin"
	RoleDentist   = "dentist"
	RoleReception = "reception"
)

// Tenant é uma clínica com um usuário de cada papel.
type Tenant struct {
	Clinic    db.Clinic
	Admin     db.User
	Dentist   db.User
	Reception db.User
}

// Clinics é o cenário do teste de isolamento (AGENTS.md §6): a clínica B
// não pode ler, alterar nem listar dados da A.
type Clinics struct {
	Pool *pgxpool.Pool
	A, B Tenant
}

// TwoClinics cria um banco novo com duas clínicas completas.
// TODO(T-04): devolver também os tokens de acesso de cada usuário.
func TwoClinics(t testing.TB) Clinics {
	t.Helper()
	pool := NewDB(t)
	return Clinics{Pool: pool, A: NewTenant(t, pool), B: NewTenant(t, pool)}
}

// NewTenant cria uma clínica com um usuário de cada papel.
func NewTenant(t testing.TB, pool *pgxpool.Pool) Tenant {
	t.Helper()
	c := NewClinic(t, pool)
	return Tenant{
		Clinic:    c,
		Admin:     NewUser(t, pool, c.ID, RoleAdmin),
		Dentist:   NewUser(t, pool, c.ID, RoleDentist),
		Reception: NewUser(t, pool, c.ID, RoleReception),
	}
}

// NewClinic cria uma clínica com CNPJ aleatório (só formato, sem dígito
// verificador válido).
func NewClinic(t testing.TB, pool *pgxpool.Pool) db.Clinic {
	t.Helper()
	c, err := db.New(pool).CreateClinic(context.Background(), db.CreateClinicParams{
		TradeName:    "Clínica " + suffix(),
		DocumentType: "cnpj",
		Document:     fmt.Sprintf("%014d", rand.Int64N(1e14)),
	})
	if err != nil {
		t.Fatalf("testutil: create clinic: %v", err)
	}
	return c
}

// NewUser cria um usuário ativo e com e-mail verificado. Dentista recebe CRO.
// TODO(T-04): senha conhecida com bcrypt, para testar login.
func NewUser(t testing.TB, pool *pgxpool.Pool, clinicID uuid.UUID, role string) db.User {
	t.Helper()
	s := suffix()
	var cro *string
	if role == RoleDentist {
		v := "CRO-SP " + s
		cro = &v
	}
	now := time.Now()
	u, err := db.New(pool).CreateUser(context.Background(), db.CreateUserParams{
		ClinicID:        clinicID,
		Name:            role + " " + s,
		Email:           role + "-" + s + "@test.odontoluna.dev",
		PasswordHash:    "sem-senha",
		Role:            role,
		Cro:             cro,
		EmailVerifiedAt: &now,
	})
	if err != nil {
		t.Fatalf("testutil: create user: %v", err)
	}
	return u
}

func suffix() string {
	return strings.ReplaceAll(uuid.NewString(), "-", "")[:8]
}
