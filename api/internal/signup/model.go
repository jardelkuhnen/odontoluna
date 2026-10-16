// Package signup é o cadastro SaaS (clínica nova com o seu admin), a
// confirmação de e-mail e a recuperação de senha. Os dois últimos usam
// tokens de uso único enviados por e-mail.
package signup

import (
	"errors"
	"net/url"
	"strings"
	"time"

	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"

	"github.com/jardelkuhnen/odontoluna/api/internal/platform/auth"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/br"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/httpx"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/mail"
	"github.com/jardelkuhnen/odontoluna/api/internal/users"
)

// Purpose é para que serve um token enviado por e-mail.
type Purpose string

const (
	PurposeVerifyEmail   Purpose = "verify_email"
	PurposeResetPassword Purpose = "reset_password"
)

// Validade de cada link enviado por e-mail.
const (
	VerifyEmailTTL   = 48 * time.Hour
	ResetPasswordTTL = time.Hour
)

var (
	ErrInvalidToken = httpx.Unprocessable("invalid_token", "Link inválido. Solicite um novo.")
	ErrTokenExpired = httpx.Unprocessable("token_expired", "Link expirado. Solicite um novo.")
	ErrTokenUsed    = httpx.Unprocessable("token_used", "Este link já foi usado.")
)

// Input são os dados do cadastro: a clínica e o seu primeiro admin.
type Input struct {
	Clinic ClinicInput
	Admin  AdminInput
}

type ClinicInput struct {
	TradeName    string
	DocumentType string // "cnpj" ou "cpf"
	Document     string
}

type AdminInput struct {
	Name     string
	Email    string
	Password string
}

// Result é a clínica e o admin criados no cadastro.
type Result struct {
	Clinic Clinic
	Admin  Account
}

type Clinic struct {
	ID        uuid.UUID
	TradeName string
}

// Account é o usuário que recebe o e-mail com o link.
type Account struct {
	ID    uuid.UUID
	Name  string
	Email string
}

type userToken struct {
	UserID    uuid.UUID
	ExpiresAt time.Time
	UsedAt    *time.Time
}

// normalize tira espaços das pontas e guarda o documento sem pontuação,
// conforme o tipo. Os campos do erro seguem o JSON do cadastro.
func (in Input) normalize() (Input, error) {
	in.Clinic.TradeName = strings.TrimSpace(in.Clinic.TradeName)
	in.Admin.Name = strings.TrimSpace(in.Admin.Name)
	in.Admin.Email = strings.TrimSpace(in.Admin.Email)
	fields := map[string]string{}
	if in.Clinic.TradeName == "" {
		fields["clinic.trade_name"] = "Campo obrigatório"
	}
	if in.Admin.Name == "" {
		fields["admin.name"] = "Campo obrigatório"
	}
	doc, field, msg := normalizeDocument(in.Clinic.DocumentType, in.Clinic.Document)
	if msg != "" {
		fields[field] = msg
	}
	if len(fields) > 0 {
		return in, httpx.ValidationError(fields)
	}
	in.Clinic.Document = doc
	return in, nil
}

// normalizeDocument valida o CPF ou CNPJ da clínica. Com erro, devolve o
// campo e a mensagem.
func normalizeDocument(docType, doc string) (normalized, field, msg string) {
	var ok bool
	switch docType {
	case "cnpj":
		normalized, ok = br.NormalizeCNPJ(doc)
		msg = "CNPJ inválido"
	case "cpf":
		normalized, ok = br.NormalizeCPF(doc)
		msg = "CPF inválido"
	default:
		return "", "clinic.document_type", "Opção inválida"
	}
	if !ok {
		return "", "clinic.document", msg
	}
	return normalized, "", ""
}

// hashPassword gera o hash da senha; senha acima de 72 bytes (limite do
// bcrypt, em que acentos contam mais de 1) é erro de validação em field.
func hashPassword(field, password string) (string, error) {
	hash, err := auth.HashPassword(password)
	if errors.Is(err, bcrypt.ErrPasswordTooLong) {
		return "", httpx.ValidationError(map[string]string{field: "Senha longa demais"})
	}
	return hash, err
}

// checkToken diz se o token ainda pode ser usado em now.
func checkToken(t userToken, now time.Time) error {
	if t.UsedAt != nil {
		return ErrTokenUsed
	}
	if !now.Before(t.ExpiresAt) {
		return ErrTokenExpired
	}
	return nil
}

// canResendVerification diz se o usuário deve receber outro link de
// confirmação: só quem está ativo e ainda não confirmou.
func canResendVerification(u users.User) bool {
	return u.Active && u.EmailVerifiedAt == nil
}

// canResetPassword diz se o usuário pode receber o link de nova senha.
func canResetPassword(u users.User) bool {
	return u.Active
}

func toAccount(u users.User) Account {
	return Account{ID: u.ID, Name: u.Name, Email: u.Email}
}

// ttl é a validade do link de cada propósito.
func (p Purpose) ttl() time.Duration {
	if p == PurposeResetPassword {
		return ResetPasswordTTL
	}
	return VerifyEmailTTL
}

// message monta o e-mail com o link do frontend para o token.
func message(p Purpose, to Account, appURL, token string) (mail.Message, error) {
	if p == PurposeResetPassword {
		return mail.ResetPassword(to.Email, mail.ResetPasswordData{
			Name: to.Name, URL: link(appURL, "/reset-password", token),
		})
	}
	return mail.VerifyEmail(to.Email, mail.VerifyEmailData{
		Name: to.Name, URL: link(appURL, "/verify-email", token),
	})
}

// link monta a URL da página do frontend que recebe o token.
func link(appURL, path, token string) string {
	return strings.TrimRight(appURL, "/") + path + "?token=" + url.QueryEscape(token)
}
