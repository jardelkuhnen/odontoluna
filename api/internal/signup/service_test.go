//go:build integration

package signup

import (
	"context"
	"errors"
	"net/url"
	"regexp"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jardelkuhnen/odontoluna/api/internal/db"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/auth"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/httpx"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/mail"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/testutil"
	"github.com/jardelkuhnen/odontoluna/api/internal/procedures"
	"github.com/jardelkuhnen/odontoluna/api/internal/users"
)

const appURL = "http://localhost:3000"

func newService(pool *pgxpool.Pool, sender mail.Sender) *Service {
	q := db.New(pool)
	return NewService(pool, NewRepository(q), users.NewService(pool, users.NewRepository(q)),
		procedures.NewService(pool, procedures.NewRepository(q)), sender, appURL)
}

var tokenRe = regexp.MustCompile(`\?token=([^\s"]+)`)

// lastToken tira o token do link do último e-mail enviado.
func lastToken(t *testing.T, f *mail.FakeSender) string {
	t.Helper()
	sent := f.Sent()
	require.NotEmpty(t, sent)
	m := tokenRe.FindStringSubmatch(sent[len(sent)-1].Text)
	require.NotNil(t, m, sent[len(sent)-1].Text)
	token, err := url.QueryUnescape(m[1])
	require.NoError(t, err)
	return token
}

func signupInput(email string) Input {
	return Input{
		Clinic: ClinicInput{TradeName: "Sorriso", DocumentType: "cnpj", Document: validCNPJ},
		Admin:  AdminInput{Name: "Ana", Email: email, Password: "senha-segura"},
	}
}

func count(t *testing.T, pool *pgxpool.Pool, sql string, args ...any) int {
	t.Helper()
	var n int
	require.NoError(t, pool.QueryRow(context.Background(), sql, args...).Scan(&n))
	return n
}

func getUser(t *testing.T, pool *pgxpool.Pool, id uuid.UUID) db.User {
	t.Helper()
	u, err := db.New(pool).GetUserByID(context.Background(), id)
	require.NoError(t, err)
	return u
}

func TestSignup(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.NewDB(t)
	sender := &mail.FakeSender{}
	svc := newService(pool, sender)

	res, err := svc.Signup(ctx, signupInput(" Ana@Example.com "))

	require.NoError(t, err)
	assert.Equal(t, "Sorriso", res.Clinic.TradeName)
	assert.Equal(t, "Ana", res.Admin.Name)
	assert.Equal(t, "ana@example.com", res.Admin.Email)

	c, err := db.New(pool).GetClinic(ctx, res.Clinic.ID)
	require.NoError(t, err)
	assert.Equal(t, "cnpj", c.DocumentType)
	assert.Equal(t, "11222333000181", c.Document)

	u := getUser(t, pool, res.Admin.ID)
	assert.Equal(t, res.Clinic.ID, u.ClinicID)
	assert.Equal(t, "admin", u.Role)
	assert.True(t, u.Active)
	assert.Nil(t, u.EmailVerifiedAt, "o e-mail começa sem confirmação")
	assert.True(t, auth.CheckPassword(u.PasswordHash, "senha-segura"))

	assert.NotZero(t, count(t, pool, "select count(*) from procedure_categories where clinic_id = $1", res.Clinic.ID),
		"a clínica nova já tem o catálogo padrão")
	assert.NotZero(t, count(t, pool, "select count(*) from procedures where clinic_id = $1", res.Clinic.ID))

	sent := sender.Sent()
	require.Len(t, sent, 1)
	assert.Equal(t, "ana@example.com", sent[0].To)
	assert.Equal(t, "Confirme seu e-mail no OdontoLuna", sent[0].Subject)
	assert.Contains(t, sent[0].Text, appURL+"/verify-email?token=")
}

func TestSignupDuplicateEmail(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	env := testutil.TwoClinics(t)
	sender := &mail.FakeSender{}
	svc := newService(env.Pool, sender)

	_, err := svc.Signup(ctx, signupInput(env.A.Dentist.Email))

	assert.ErrorIs(t, err, users.ErrEmailTaken)
	assert.Equal(t, 2, count(t, env.Pool, "select count(*) from clinics"), "a clínica não fica gravada")
	assert.Zero(t, count(t, env.Pool, "select count(*) from procedure_categories"))
	assert.Empty(t, sender.Sent())
}

func TestSignupValidation(t *testing.T) {
	t.Parallel()
	pool := testutil.NewDB(t)
	svc := newService(pool, &mail.FakeSender{})
	in := signupInput("ana@example.com")
	in.Clinic.Document = "11222333000180"

	_, err := svc.Signup(context.Background(), in)

	var herr *httpx.Error
	require.ErrorAs(t, err, &herr)
	assert.Equal(t, map[string]string{"clinic.document": "CNPJ inválido"}, herr.Fields)
	assert.Zero(t, count(t, pool, "select count(*) from clinics"))
}

type failingSender struct{}

func (failingSender) Send(context.Context, mail.Message) error { return errors.New("smtp fora do ar") }

// Sem o e-mail de confirmação o cadastro é desfeito, para poder ser refeito.
func TestSignupRollsBackWhenMailFails(t *testing.T) {
	t.Parallel()
	pool := testutil.NewDB(t)
	svc := newService(pool, failingSender{})

	_, err := svc.Signup(context.Background(), signupInput("ana@example.com"))

	assert.ErrorContains(t, err, "smtp fora do ar")
	assert.Zero(t, count(t, pool, "select count(*) from clinics"))
	assert.Zero(t, count(t, pool, "select count(*) from users"))
	assert.Zero(t, count(t, pool, "select count(*) from user_tokens"))
	assert.Zero(t, count(t, pool, "select count(*) from procedure_categories"))
	assert.Zero(t, count(t, pool, "select count(*) from procedures"))
}

func TestVerifyEmail(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.NewDB(t)
	sender := &mail.FakeSender{}
	svc := newService(pool, sender)
	res, err := svc.Signup(ctx, signupInput("ana@example.com"))
	require.NoError(t, err)
	token := lastToken(t, sender)

	require.NoError(t, svc.VerifyEmail(ctx, token))

	assert.NotNil(t, getUser(t, pool, res.Admin.ID).EmailVerifiedAt)
	assert.ErrorIs(t, svc.VerifyEmail(ctx, token), ErrTokenUsed, "token de uso único")
	assert.ErrorIs(t, svc.VerifyEmail(ctx, "nao-existe"), ErrInvalidToken)
}

func TestVerifyEmailExpired(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.NewDB(t)
	sender := &mail.FakeSender{}
	svc := newService(pool, sender)
	res, err := svc.Signup(ctx, signupInput("ana@example.com"))
	require.NoError(t, err)
	token := lastToken(t, sender)

	svc.now = func() time.Time { return time.Now().Add(VerifyEmailTTL + time.Minute) }
	assert.ErrorIs(t, svc.VerifyEmail(ctx, token), ErrTokenExpired)
	assert.Nil(t, getUser(t, pool, res.Admin.ID).EmailVerifiedAt)

	svc.now = func() time.Time { return time.Now().Add(VerifyEmailTTL - time.Minute) }
	assert.NoError(t, svc.VerifyEmail(ctx, token), "ainda vale perto das 48 h")
}

// O token de um propósito não serve para o outro.
func TestTokenPurpose(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := testutil.NewDB(t)
	sender := &mail.FakeSender{}
	svc := newService(pool, sender)
	_, err := svc.Signup(ctx, signupInput("ana@example.com"))
	require.NoError(t, err)

	assert.ErrorIs(t, svc.ResetPassword(ctx, lastToken(t, sender), "outra-senha"), ErrInvalidToken)
}

func TestResendVerification(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	env := testutil.TwoClinics(t)
	sender := &mail.FakeSender{}
	svc := newService(env.Pool, sender)
	res, err := svc.Signup(ctx, signupInput("ana@example.com"))
	require.NoError(t, err)
	first := lastToken(t, sender)

	require.NoError(t, svc.ResendVerification(ctx, "ANA@example.com"))

	require.Len(t, sender.Sent(), 2)
	second := lastToken(t, sender)
	assert.NotEqual(t, first, second)
	assert.ErrorIs(t, svc.VerifyEmail(ctx, first), ErrTokenUsed, "o link anterior deixa de valer")
	require.NoError(t, svc.VerifyEmail(ctx, second))
	assert.NotNil(t, getUser(t, env.Pool, res.Admin.ID).EmailVerifiedAt)

	// Sem conta, já confirmado ou inativo: nada é enviado e não há erro.
	_, err = env.Pool.Exec(ctx, "update users set active = false, email_verified_at = null where id = $1", env.A.Reception.ID)
	require.NoError(t, err)
	for _, email := range []string{"ninguem@example.com", "ana@example.com", env.A.Admin.Email, env.A.Reception.Email} {
		assert.NoError(t, svc.ResendVerification(ctx, email), email)
	}
	assert.Len(t, sender.Sent(), 2)
}

func TestResetPassword(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	env := testutil.TwoClinics(t)
	sender := &mail.FakeSender{}
	svc := newService(env.Pool, sender)
	admin := env.A.Admin
	for _, id := range []uuid.UUID{admin.ID, admin.ID, env.A.Dentist.ID} {
		_, hash := auth.NewRefreshToken()
		_, err := db.New(env.Pool).CreateRefreshToken(ctx, db.CreateRefreshTokenParams{
			UserID: id, TokenHash: hash, ExpiresAt: time.Now().Add(time.Hour),
		})
		require.NoError(t, err)
	}

	require.NoError(t, svc.ForgotPassword(ctx, admin.Email))
	sent := sender.Sent()
	require.Len(t, sent, 1)
	assert.Equal(t, admin.Email, sent[0].To)
	assert.Contains(t, sent[0].Text, appURL+"/reset-password?token=")
	token := lastToken(t, sender)

	require.NoError(t, svc.ResetPassword(ctx, token, "senha-nova-123"))

	u := getUser(t, env.Pool, admin.ID)
	assert.True(t, auth.CheckPassword(u.PasswordHash, "senha-nova-123"))
	assert.False(t, auth.CheckPassword(u.PasswordHash, testutil.Password))
	activeSessions := "select count(*) from refresh_tokens where user_id = $1 and revoked_at is null"
	assert.Zero(t, count(t, env.Pool, activeSessions, admin.ID), "as sessões do usuário são encerradas")
	assert.Equal(t, 1, count(t, env.Pool, activeSessions, env.A.Dentist.ID), "as de outros usuários continuam")

	assert.ErrorIs(t, svc.ResetPassword(ctx, token, "mais-uma-senha"), ErrTokenUsed, "token de uso único")
	assert.True(t, auth.CheckPassword(getUser(t, env.Pool, admin.ID).PasswordHash, "senha-nova-123"))
}

func TestResetPasswordExpired(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	env := testutil.TwoClinics(t)
	sender := &mail.FakeSender{}
	svc := newService(env.Pool, sender)
	require.NoError(t, svc.ForgotPassword(ctx, env.A.Admin.Email))
	token := lastToken(t, sender)

	svc.now = func() time.Time { return time.Now().Add(ResetPasswordTTL + time.Minute) }

	assert.ErrorIs(t, svc.ResetPassword(ctx, token, "senha-nova-123"), ErrTokenExpired)
	assert.True(t, auth.CheckPassword(getUser(t, env.Pool, env.A.Admin.ID).PasswordHash, testutil.Password))
}

func TestForgotPasswordOnlyLastLinkWorks(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	env := testutil.TwoClinics(t)
	sender := &mail.FakeSender{}
	svc := newService(env.Pool, sender)
	require.NoError(t, svc.ForgotPassword(ctx, env.A.Admin.Email))
	first := lastToken(t, sender)
	require.NoError(t, svc.ForgotPassword(ctx, env.A.Admin.Email))

	assert.ErrorIs(t, svc.ResetPassword(ctx, first, "senha-nova-123"), ErrTokenUsed)
	assert.NoError(t, svc.ResetPassword(ctx, lastToken(t, sender), "senha-nova-123"))
}

func TestForgotPasswordSilent(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	env := testutil.TwoClinics(t)
	sender := &mail.FakeSender{}
	svc := newService(env.Pool, sender)
	_, err := env.Pool.Exec(ctx, "update users set active = false where id = $1", env.A.Reception.ID)
	require.NoError(t, err)

	assert.NoError(t, svc.ForgotPassword(ctx, "ninguem@example.com"))
	assert.NoError(t, svc.ForgotPassword(ctx, env.A.Reception.Email))
	assert.Empty(t, sender.Sent(), "sem conta ou inativo: nada é enviado")
}
