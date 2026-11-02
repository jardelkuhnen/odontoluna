//go:build integration

package testutil_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jardelkuhnen/odontoluna/api/internal/db"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/auth"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/testutil"
)

var tables = []string{"clinics", "users", "refresh_tokens"}

func tableExists(t *testing.T, pool *pgxpool.Pool, name string) bool {
	t.Helper()
	var exists bool
	require.NoError(t, pool.QueryRow(context.Background(),
		"select to_regclass($1) is not null", name).Scan(&exists))
	return exists
}

func TestNewDBAppliesMigrations(t *testing.T) {
	t.Parallel()
	pool := testutil.NewDB(t)

	for _, table := range tables {
		assert.True(t, tableExists(t, pool, table), table)
	}
}

func TestNewDBIsolatesTests(t *testing.T) {
	t.Parallel()
	a, b := testutil.NewDB(t), testutil.NewDB(t)

	testutil.NewClinic(t, a)

	var n int
	require.NoError(t, b.QueryRow(context.Background(), "select count(*) from clinics").Scan(&n))
	assert.Zero(t, n, "o banco de outro teste não vê a clínica")
}

// Migração com Down funcional (AGENTS.md §9): desfaz tudo e aplica de novo.
func TestMigrationsDownAndUp(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.NewDB(t)
	connString := pool.Config().ConnString()

	require.NoError(t, testutil.Rollback(ctx, connString))
	for _, table := range tables {
		assert.False(t, tableExists(t, pool, table), table)
	}

	require.NoError(t, testutil.Migrate(ctx, connString))
	for _, table := range tables {
		assert.True(t, tableExists(t, pool, table), table)
	}
}

func TestTwoClinics(t *testing.T) {
	t.Parallel()
	env := testutil.TwoClinics(t)

	assert.NotEqual(t, env.A.Clinic.ID, env.B.Clinic.ID)
	for _, tenant := range []testutil.Tenant{env.A, env.B} {
		users := map[auth.Role]testutil.User{
			auth.Admin:     tenant.Admin,
			auth.Dentist:   tenant.Dentist,
			auth.Reception: tenant.Reception,
		}
		for role, u := range users {
			assert.Equal(t, string(role), u.Role)
			assert.Equal(t, tenant.Clinic.ID, u.ClinicID)
			assert.True(t, u.Active)
			assert.NotNil(t, u.EmailVerifiedAt)
			assert.True(t, auth.CheckPassword(u.PasswordHash, testutil.Password))

			claims, err := auth.NewJWT([]byte(testutil.JWTSecret)).Parse(u.Token, time.Now())
			require.NoError(t, err)
			assert.NotEmpty(t, claims.SessionID)
			claims.SessionID = ""
			assert.Equal(t, auth.Claims{UserID: u.ID, ClinicID: tenant.Clinic.ID, Role: role}, claims)
		}
		assert.NotNil(t, tenant.Dentist.Cro, "dentista tem CRO")
		assert.Equal(t, "America/Sao_Paulo", tenant.Clinic.Timezone)
	}
}

// Exemplo de teste de isolamento (AGENTS.md §6): a clínica B não lê o
// usuário da A pelo id.
func TestGetUserIsScopedByClinic(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	env := testutil.TwoClinics(t)
	q := db.New(env.Pool)

	got, err := q.GetUser(ctx, db.GetUserParams{ID: env.A.Admin.ID, ClinicID: env.A.Clinic.ID})
	require.NoError(t, err)
	assert.Equal(t, env.A.Admin.Email, got.Email)

	_, err = q.GetUser(ctx, db.GetUserParams{ID: env.A.Admin.ID, ClinicID: env.B.Clinic.ID})
	assert.ErrorIs(t, err, pgx.ErrNoRows)
}

func TestGetClinic(t *testing.T) {
	t.Parallel()
	env := testutil.TwoClinics(t)

	got, err := db.New(env.Pool).GetClinic(context.Background(), env.B.Clinic.ID)

	require.NoError(t, err)
	assert.Equal(t, env.B.Clinic, got)
}

func TestCreateUserLowercasesEmail(t *testing.T) {
	t.Parallel()
	pool := testutil.NewDB(t)
	c := testutil.NewClinic(t, pool)

	u, err := db.New(pool).CreateUser(context.Background(), db.CreateUserParams{
		ClinicID: c.ID, Name: "Ana", Email: "Ana.Souza@Example.COM", PasswordHash: "x", Role: "admin",
	})

	require.NoError(t, err)
	assert.Equal(t, "ana.souza@example.com", u.Email)
}

func pgCode(err error) string {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		return pgErr.Code
	}
	return ""
}

const (
	uniqueViolation     = "23505"
	checkViolation      = "23514"
	foreignKeyViolation = "23503"
)

func TestClinicConstraints(t *testing.T) {
	t.Parallel()
	ptr := func(s string) *string { return &s }
	valid := func() db.CreateClinicParams {
		return db.CreateClinicParams{TradeName: "Clínica", DocumentType: "cnpj", Document: "12345678000190"}
	}
	tests := []struct {
		name     string
		change   func(*db.CreateClinicParams)
		wantCode string
	}{
		{"cnpj válido", func(*db.CreateClinicParams) {}, ""},
		{"cpf com 11 dígitos", func(p *db.CreateClinicParams) { p.DocumentType, p.Document = "cpf", "12345678901" }, ""},
		{"endereço completo", func(p *db.CreateClinicParams) { p.ZipCode, p.State = ptr("01310100"), ptr("SP") }, ""},
		{"tipo de documento inválido", func(p *db.CreateClinicParams) { p.DocumentType = "rg" }, checkViolation},
		{"cnpj alfanumérico", func(p *db.CreateClinicParams) { p.Document = "12ABC34501DE35" }, ""},
		{"cnpj alfanumérico minúsculo", func(p *db.CreateClinicParams) { p.Document = "12abc34501de35" }, checkViolation},
		{"cnpj com letra no dígito verificador", func(p *db.CreateClinicParams) { p.Document = "12ABC34501DE3X" }, checkViolation},
		{"cpf com letra", func(p *db.CreateClinicParams) { p.DocumentType, p.Document = "cpf", "1234567890A" }, checkViolation},
		{"cnpj com tamanho de cpf", func(p *db.CreateClinicParams) { p.Document = "12345678901" }, checkViolation},
		{"cpf com tamanho de cnpj", func(p *db.CreateClinicParams) { p.DocumentType = "cpf" }, checkViolation},
		{"documento com máscara", func(p *db.CreateClinicParams) { p.Document = "12.345.678/0001-90" }, checkViolation},
		{"cep com máscara", func(p *db.CreateClinicParams) { p.ZipCode = ptr("01310-100") }, checkViolation},
		{"uf minúscula", func(p *db.CreateClinicParams) { p.State = ptr("sp") }, checkViolation},
		{"uf com três letras", func(p *db.CreateClinicParams) { p.State = ptr("SPX") }, checkViolation},
	}
	pool := testutil.NewDB(t)
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			p := valid()
			tt.change(&p)

			_, err := db.New(pool).CreateClinic(context.Background(), p)

			if tt.wantCode == "" {
				assert.NoError(t, err)
			} else {
				assert.Equal(t, tt.wantCode, pgCode(err), "err: %v", err)
			}
		})
	}
}

func TestUserConstraints(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.NewDB(t)
	c := testutil.NewClinic(t, pool)
	q := db.New(pool)
	params := func(email, role string, clinicID uuid.UUID) db.CreateUserParams {
		return db.CreateUserParams{ClinicID: clinicID, Name: "Ana", Email: email, PasswordHash: "x", Role: role}
	}

	_, err := q.CreateUser(ctx, params("ana@example.com", "admin", c.ID))
	require.NoError(t, err)

	other := testutil.NewClinic(t, pool)
	_, err = q.CreateUser(ctx, params("ANA@example.com", "dentist", other.ID))
	assert.Equal(t, uniqueViolation, pgCode(err), "e-mail único na instalação, sem diferenciar maiúsculas")

	_, err = q.CreateUser(ctx, params("bia@example.com", "owner", c.ID))
	assert.Equal(t, checkViolation, pgCode(err), "papel fora da lista")

	_, err = q.CreateUser(ctx, params("caio@example.com", "admin", uuid.New()))
	assert.Equal(t, foreignKeyViolation, pgCode(err), "clínica inexistente")

	_, err = pool.Exec(ctx, "insert into users (clinic_id, name, email, password_hash, role) values ($1, 'D', 'Dan@example.com', 'x', 'admin')", c.ID)
	assert.Equal(t, checkViolation, pgCode(err), "e-mail gravado fora da query também precisa estar minúsculo")
}
