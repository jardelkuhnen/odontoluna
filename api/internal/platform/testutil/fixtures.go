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
	"golang.org/x/crypto/bcrypt"

	"github.com/jardelkuhnen/odontoluna/api/internal/db"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/auth"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/config"
)

const (
	// Password é a senha de todo usuário criado por NewUser.
	Password = "senha-de-teste"
	// JWTSecret assina os tokens de Token; use Config() no server de teste.
	JWTSecret = "testutil-jwt-secret-com-32-bytes-ou-mais"
)

// Custo mínimo do bcrypt: CheckPassword aceita qualquer custo e os testes
// ficam rápidos.
var passwordHash = func() string {
	h, err := bcrypt.GenerateFromPassword([]byte(Password), bcrypt.MinCost)
	if err != nil {
		panic(err)
	}
	return string(h)
}()

// Config é a configuração para server.New nos testes de handler.
func Config() config.Config {
	return config.Config{AppURL: "http://localhost:3000", JWTSecret: JWTSecret}
}

// Token emite um access token válido para o usuário.
func Token(t testing.TB, u db.User) string {
	t.Helper()
	token, err := auth.NewJWT([]byte(JWTSecret)).Issue(auth.Claims{
		UserID: u.ID, ClinicID: u.ClinicID, Role: auth.Role(u.Role),
	}, time.Now())
	if err != nil {
		t.Fatalf("testutil: issue token: %v", err)
	}
	return token
}

// User é um usuário de teste com access token pronto.
type User struct {
	db.User
	Token string
}

// Tenant é uma clínica com um usuário de cada papel.
type Tenant struct {
	Clinic    db.Clinic
	Admin     User
	Dentist   User
	Reception User
}

// Clinics é o cenário do teste de isolamento (AGENTS.md §6): a clínica B
// não pode ler, alterar nem listar dados da A.
type Clinics struct {
	Pool *pgxpool.Pool
	A, B Tenant
}

// TwoClinics cria um banco novo com duas clínicas completas.
func TwoClinics(t testing.TB) Clinics {
	t.Helper()
	pool := NewDB(t)
	return Clinics{Pool: pool, A: NewTenant(t, pool), B: NewTenant(t, pool)}
}

// NewTenant cria uma clínica com um usuário de cada papel, com token.
func NewTenant(t testing.TB, pool *pgxpool.Pool) Tenant {
	t.Helper()
	c := NewClinic(t, pool)
	user := func(role auth.Role) User {
		u := NewUser(t, pool, c.ID, role)
		return User{User: u, Token: Token(t, u)}
	}
	return Tenant{
		Clinic:    c,
		Admin:     user(auth.Admin),
		Dentist:   user(auth.Dentist),
		Reception: user(auth.Reception),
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

// NewUser cria um usuário ativo, com e-mail verificado e senha Password.
// Dentista recebe CRO.
func NewUser(t testing.TB, pool *pgxpool.Pool, clinicID uuid.UUID, role auth.Role) db.User {
	t.Helper()
	s := suffix()
	var cro *string
	if role == auth.Dentist {
		v := "CRO-SP " + s
		cro = &v
	}
	now := time.Now()
	u, err := db.New(pool).CreateUser(context.Background(), db.CreateUserParams{
		ClinicID:        clinicID,
		Name:            string(role) + " " + s,
		Email:           string(role) + "-" + s + "@test.odontoluna.dev",
		PasswordHash:    passwordHash,
		Role:            string(role),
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
