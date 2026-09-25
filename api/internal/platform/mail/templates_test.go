package mail

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestTemplates(t *testing.T) {
	t.Parallel()
	const url = "https://app.odontoluna.dev/verificar?token=abc&x=1"
	tests := []struct {
		name    string
		render  func() (Message, error)
		subject string
		phrase  string
	}{
		{
			name:    "verify_email",
			render:  func() (Message, error) { return VerifyEmail("ana@x.dev", VerifyEmailData{Name: "Ana", URL: url}) },
			subject: "Confirme seu e-mail no OdontoLuna",
			phrase:  "Confirme seu e-mail para começar a usar o OdontoLuna",
		},
		{
			name:    "reset_password",
			render:  func() (Message, error) { return ResetPassword("ana@x.dev", ResetPasswordData{Name: "Ana", URL: url}) },
			subject: "Redefinição de senha do OdontoLuna",
			phrase:  "redefinir a senha da sua conta",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			m, err := tc.render()

			require.NoError(t, err)
			assert.Equal(t, "ana@x.dev", m.To)
			assert.Equal(t, tc.subject, m.Subject)
			assert.Contains(t, m.Text, "Olá, Ana!")
			assert.Contains(t, m.Text, tc.phrase)
			assert.Contains(t, m.Text, url, "texto leva a URL sem escape")
			assert.Contains(t, m.HTML, "Olá, Ana!")
			assert.Contains(t, m.HTML, tc.phrase)
			assert.Contains(t, m.HTML, `href="https://app.odontoluna.dev/verificar?token=abc&amp;x=1"`)
		})
	}
}

func TestTemplateHTMLEscapesName(t *testing.T) {
	t.Parallel()
	m, err := VerifyEmail("a@x.dev", VerifyEmailData{Name: `<script>alert(1)</script>`, URL: "https://x.dev"})

	require.NoError(t, err)
	assert.NotContains(t, m.HTML, "<script>")
	assert.Contains(t, m.HTML, "&lt;script&gt;")
}

func TestTemplateHTMLRejectsUnsafeURL(t *testing.T) {
	t.Parallel()
	m, err := ResetPassword("a@x.dev", ResetPasswordData{Name: "Ana", URL: "javascript:alert(1)"})

	require.NoError(t, err)
	assert.NotContains(t, m.HTML, `href="javascript:`)
	assert.Contains(t, m.HTML, `href="#ZgotmplZ"`)
}
