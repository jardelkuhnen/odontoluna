package signup

import (
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jardelkuhnen/odontoluna/api/internal/platform/auth"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/httpx"
	"github.com/jardelkuhnen/odontoluna/api/internal/users"
)

const (
	validCNPJ = "11.222.333/0001-81"
	validCPF  = "529.982.247-25"
)

func validInput() Input {
	return Input{
		Clinic: ClinicInput{TradeName: " Sorriso ", DocumentType: "cnpj", Document: validCNPJ},
		Admin:  AdminInput{Name: " Ana ", Email: " ana@example.com ", Password: " senha com espaços "},
	}
}

func TestNormalize(t *testing.T) {
	t.Parallel()
	got, err := validInput().normalize()

	require.NoError(t, err)
	assert.Equal(t, Input{
		Clinic: ClinicInput{TradeName: "Sorriso", DocumentType: "cnpj", Document: "11222333000181"},
		Admin:  AdminInput{Name: "Ana", Email: "ana@example.com", Password: " senha com espaços "},
	}, got, "a senha não é alterada")
}

func TestNormalizeErrors(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		change func(*Input)
		want   map[string]string
	}{
		{"nome fantasia em branco", func(in *Input) { in.Clinic.TradeName = "  " },
			map[string]string{"clinic.trade_name": "Campo obrigatório"}},
		{"nome do admin em branco", func(in *Input) { in.Admin.Name = "\t" },
			map[string]string{"admin.name": "Campo obrigatório"}},
		{"CNPJ inválido", func(in *Input) { in.Clinic.Document = "11.222.333/0001-80" },
			map[string]string{"clinic.document": "CNPJ inválido"}},
		{"vários campos", func(in *Input) {
			in.Clinic.TradeName = ""
			in.Admin.Name = ""
			in.Clinic.DocumentType = "rg"
		}, map[string]string{
			"clinic.trade_name":    "Campo obrigatório",
			"admin.name":           "Campo obrigatório",
			"clinic.document_type": "Opção inválida",
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			in := validInput()
			tt.change(&in)

			_, err := in.normalize()

			assert.Equal(t, httpx.ValidationError(tt.want), err)
		})
	}
}

func TestNormalizeDocument(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, docType, doc       string
		want, wantField, wantMsg string
	}{
		{"CNPJ com máscara", "cnpj", validCNPJ, "11222333000181", "", ""},
		{"CNPJ alfanumérico", "cnpj", "12.ABC.345/01DE-35", "12ABC34501DE35", "", ""},
		{"CNPJ inválido", "cnpj", "11222333000180", "", "clinic.document", "CNPJ inválido"},
		{"CPF com máscara", "cpf", validCPF, "52998224725", "", ""},
		{"CPF inválido", "cpf", "52998224724", "", "clinic.document", "CPF inválido"},
		{"CPF no tipo CNPJ", "cnpj", validCPF, "", "clinic.document", "CNPJ inválido"},
		{"tipo desconhecido", "rg", validCPF, "", "clinic.document_type", "Opção inválida"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, field, msg := normalizeDocument(tt.docType, tt.doc)
			assert.Equal(t, tt.want, got)
			assert.Equal(t, tt.wantField, field)
			assert.Equal(t, tt.wantMsg, msg)
		})
	}
}

func TestHashPassword(t *testing.T) {
	t.Parallel()
	hash, err := hashPassword("password", "senha-nova")
	require.NoError(t, err)
	assert.True(t, auth.CheckPassword(hash, "senha-nova"))

	// 36 "ç" são 36 caracteres e 72 bytes: passa; 37 não.
	_, err = hashPassword("admin.password", strings.Repeat("ç", 36))
	require.NoError(t, err)
	_, err = hashPassword("admin.password", strings.Repeat("ç", 37))
	assert.Equal(t, httpx.ValidationError(map[string]string{"admin.password": "Senha longa demais"}), err)
}

func TestCheckToken(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 9, 26, 12, 0, 0, 0, time.UTC)
	used := now.Add(-time.Minute)
	tests := []struct {
		name  string
		token userToken
		want  error
	}{
		{"válido", userToken{ExpiresAt: now.Add(time.Second)}, nil},
		{"expira exatamente agora", userToken{ExpiresAt: now}, ErrTokenExpired},
		{"expirado", userToken{ExpiresAt: now.Add(-time.Second)}, ErrTokenExpired},
		{"usado", userToken{ExpiresAt: now.Add(time.Hour), UsedAt: &used}, ErrTokenUsed},
		{"usado e expirado: usado primeiro", userToken{ExpiresAt: now.Add(-time.Hour), UsedAt: &used}, ErrTokenUsed},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.want, checkToken(tt.token, now))
		})
	}
}

func TestTokenErrors(t *testing.T) {
	t.Parallel()
	for code, err := range map[string]*httpx.Error{
		"invalid_token": ErrInvalidToken, "token_expired": ErrTokenExpired, "token_used": ErrTokenUsed,
	} {
		assert.Equal(t, 422, err.Status)
		assert.Equal(t, code, err.Code)
		assert.NotEmpty(t, err.Message)
	}
}

func TestCanReceiveLinks(t *testing.T) {
	t.Parallel()
	verified := time.Now()
	tests := []struct {
		name                  string
		user                  users.User
		wantResend, wantReset bool
	}{
		{"ativo sem confirmar", users.User{Active: true}, true, true},
		{"ativo confirmado", users.User{Active: true, EmailVerifiedAt: &verified}, false, true},
		{"inativo sem confirmar", users.User{}, false, false},
		{"inativo confirmado", users.User{EmailVerifiedAt: &verified}, false, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.wantResend, canResendVerification(tt.user), "resend")
			assert.Equal(t, tt.wantReset, canResetPassword(tt.user), "reset")
		})
	}
}

func TestPurposeTTL(t *testing.T) {
	t.Parallel()
	assert.Equal(t, 48*time.Hour, PurposeVerifyEmail.ttl())
	assert.Equal(t, time.Hour, PurposeResetPassword.ttl())
}

func TestLink(t *testing.T) {
	t.Parallel()
	tests := []struct{ appURL, token, want string }{
		{"http://localhost:3000", "abc_-1", "http://localhost:3000/verify-email?token=abc_-1"},
		{"https://app.odontoluna.com.br/", "abc", "https://app.odontoluna.com.br/verify-email?token=abc"},
		{"http://x", "a+b/c=", "http://x/verify-email?token=a%2Bb%2Fc%3D"},
	}
	for _, tt := range tests {
		assert.Equal(t, tt.want, link(tt.appURL, "/verify-email", tt.token))
	}
}

func TestMessage(t *testing.T) {
	t.Parallel()
	to := Account{Name: "Ana", Email: "ana@example.com"}
	tests := []struct {
		purpose     Purpose
		wantSubject string
		wantURL     string
	}{
		{PurposeVerifyEmail, "Confirme seu e-mail no OdontoLuna", "http://app/verify-email?token=tok"},
		{PurposeResetPassword, "Redefinição de senha do OdontoLuna", "http://app/reset-password?token=tok"},
	}
	for _, tt := range tests {
		t.Run(string(tt.purpose), func(t *testing.T) {
			t.Parallel()
			m, err := message(tt.purpose, to, "http://app", "tok")
			require.NoError(t, err)
			assert.Equal(t, "ana@example.com", m.To)
			assert.Equal(t, tt.wantSubject, m.Subject)
			assert.Contains(t, m.Text, "Olá, Ana!")
			assert.Contains(t, m.Text, tt.wantURL)
			assert.Contains(t, m.HTML, tt.wantURL)
		})
	}
}

func TestToAccount(t *testing.T) {
	t.Parallel()
	id := uuid.New()
	got := toAccount(users.User{ID: id, Name: "Ana", Email: "ana@example.com", PasswordHash: "x"})
	assert.Equal(t, Account{ID: id, Name: "Ana", Email: "ana@example.com"}, got)
}

func TestSignupRequestInput(t *testing.T) {
	t.Parallel()
	var req signupRequest
	req.Clinic.TradeName, req.Clinic.DocumentType, req.Clinic.Document = "Sorriso", "cpf", validCPF
	req.Admin.Name, req.Admin.Email, req.Admin.Password = "Ana", "ana@example.com", "12345678"

	assert.Equal(t, Input{
		Clinic: ClinicInput{TradeName: "Sorriso", DocumentType: "cpf", Document: validCPF},
		Admin:  AdminInput{Name: "Ana", Email: "ana@example.com", Password: "12345678"},
	}, req.input())
}

func TestToSignupResponse(t *testing.T) {
	t.Parallel()
	clinicID, userID := uuid.New(), uuid.New()
	got := toSignupResponse(Result{
		Clinic: Clinic{ID: clinicID, TradeName: "Sorriso"},
		Admin:  Account{ID: userID, Name: "Ana", Email: "ana@example.com"},
	})
	assert.Equal(t, signupResponse{
		Clinic: clinicResponse{ID: clinicID, TradeName: "Sorriso"},
		Admin:  accountResponse{ID: userID, Name: "Ana", Email: "ana@example.com"},
	}, got)
}
