package signup

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/jardelkuhnen/odontoluna/api/internal/db"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/auth"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/database"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/mail"
	"github.com/jardelkuhnen/odontoluna/api/internal/procedures"
	"github.com/jardelkuhnen/odontoluna/api/internal/users"
)

type Service struct {
	pool       *pgxpool.Pool
	repo       *Repository
	users      *users.Service
	procedures *procedures.Service
	mail       mail.Sender
	appURL     string // origem do frontend, base dos links dos e-mails
	now        func() time.Time
}

func NewService(pool *pgxpool.Pool, repo *Repository, usersSvc *users.Service, proceduresSvc *procedures.Service, sender mail.Sender, appURL string) *Service {
	return &Service{pool: pool, repo: repo, users: usersSvc, procedures: proceduresSvc, mail: sender, appURL: appURL, now: time.Now}
}

// Signup cria a clínica, o seu admin e o catálogo padrão de procedimentos e
// envia o link de confirmação do e-mail, tudo na mesma transação: se o envio
// falha, nada fica gravado e o cadastro pode ser refeito.
func (s *Service) Signup(ctx context.Context, in Input) (Result, error) {
	in, err := in.normalize()
	if err != nil {
		return Result{}, err
	}
	hash, err := hashPassword("admin.password", in.Admin.Password)
	if err != nil {
		return Result{}, err
	}
	var res Result
	err = database.WithTx(ctx, s.pool, func(q *db.Queries) error {
		repo := s.repo.with(q)
		if res.Clinic, err = repo.CreateClinic(ctx, in.Clinic); err != nil {
			return err
		}
		if res.Admin, err = repo.CreateAdmin(ctx, res.Clinic.ID, in.Admin, hash); err != nil {
			return err
		}
		if err := s.procedures.SeedDefaults(ctx, q, res.Clinic.ID); err != nil {
			return err
		}
		return s.sendToken(ctx, repo, res.Admin, PurposeVerifyEmail)
	})
	if err != nil {
		return Result{}, err
	}
	return res, nil
}

// VerifyEmail confirma o e-mail do usuário dono do token.
func (s *Service) VerifyEmail(ctx context.Context, token string) error {
	return database.WithTx(ctx, s.pool, func(q *db.Queries) error {
		repo := s.repo.with(q)
		t, err := s.useToken(ctx, repo, PurposeVerifyEmail, token)
		if err != nil {
			return err
		}
		return repo.MarkEmailVerified(ctx, t.UserID)
	})
}

// ResendVerification envia outro link de confirmação; o anterior deixa de
// valer. E-mail sem conta, já confirmado ou de usuário inativo não recebe
// nada, e a resposta é a mesma.
func (s *Service) ResendVerification(ctx context.Context, email string) error {
	return s.sendTokenByEmail(ctx, email, PurposeVerifyEmail, canResendVerification)
}

// ForgotPassword envia o link para criar uma senha nova, com a mesma
// resposta exista ou não a conta.
func (s *Service) ForgotPassword(ctx context.Context, email string) error {
	return s.sendTokenByEmail(ctx, email, PurposeResetPassword, canResetPassword)
}

// ResetPassword troca a senha do usuário dono do token e encerra todas as
// suas sessões.
func (s *Service) ResetPassword(ctx context.Context, token, password string) error {
	hash, err := hashPassword("password", password)
	if err != nil {
		return err
	}
	return database.WithTx(ctx, s.pool, func(q *db.Queries) error {
		repo := s.repo.with(q)
		t, err := s.useToken(ctx, repo, PurposeResetPassword, token)
		if err != nil {
			return err
		}
		if err := repo.SetPassword(ctx, t.UserID, hash); err != nil {
			return err
		}
		return repo.RevokeSessions(ctx, t.UserID)
	})
}

// sendTokenByEmail envia um link de propósito p ao dono do e-mail, se
// allowed deixar.
func (s *Service) sendTokenByEmail(ctx context.Context, email string, p Purpose, allowed func(users.User) bool) error {
	u, err := s.users.ByEmail(ctx, email)
	if errors.Is(err, users.ErrUserNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	if !allowed(u) {
		return nil
	}
	return database.WithTx(ctx, s.pool, func(q *db.Queries) error {
		return s.sendToken(ctx, s.repo.with(q), toAccount(u), p)
	})
}

// sendToken emite um token de propósito p para o usuário e envia o link
// por e-mail. Só o último link de cada propósito vale.
func (s *Service) sendToken(ctx context.Context, repo *Repository, to Account, p Purpose) error {
	token, hash := auth.NewRefreshToken() // mesmo formato: 256 bits aleatórios, SHA-256 no banco
	if err := repo.UseTokens(ctx, to.ID, p); err != nil {
		return err
	}
	if err := repo.CreateToken(ctx, to.ID, p, hash, s.now().Add(p.ttl())); err != nil {
		return err
	}
	msg, err := message(p, to, s.appURL, token)
	if err != nil {
		return err
	}
	return s.mail.Send(ctx, msg)
}

// useToken confere o token e o marca como usado, junto com os outros
// pendentes do mesmo propósito.
func (s *Service) useToken(ctx context.Context, repo *Repository, p Purpose, token string) (userToken, error) {
	t, err := repo.GetTokenForUpdate(ctx, p, auth.HashRefreshToken(token))
	if err != nil {
		return userToken{}, err
	}
	if err := checkToken(t, s.now()); err != nil {
		return userToken{}, err
	}
	return t, repo.UseTokens(ctx, t.UserID, p)
}
