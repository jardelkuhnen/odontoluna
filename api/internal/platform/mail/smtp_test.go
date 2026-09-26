package mail

import (
	"bytes"
	"io"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net/mail"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var (
	from = &mail.Address{Name: "OdontoLuna", Address: "nao-responda@odontoluna.dev"}
	to   = &mail.Address{Address: "ana@x.dev"}
	now  = time.Date(2026, 9, 25, 12, 0, 0, 0, time.UTC)
)

func TestNewSMTP(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		cfg      SMTPConfig
		wantErr  bool
		wantAddr string
		wantAuth bool
	}{
		{"sem autenticação", SMTPConfig{Host: "localhost", Port: 1025, From: "OdontoLuna <a@x.dev>"}, false, "localhost:1025", false},
		{"com autenticação", SMTPConfig{Host: "smtp.x.dev", Port: 587, Username: "u", Password: "p", From: "a@x.dev"}, false, "smtp.x.dev:587", true},
		{"remetente inválido", SMTPConfig{Host: "localhost", Port: 1025, From: "não é e-mail"}, true, "", false},
		{"remetente vazio", SMTPConfig{Host: "localhost", Port: 1025}, true, "", false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			s, err := NewSMTP(tc.cfg)
			if tc.wantErr {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tc.wantAddr, s.addr)
			assert.Equal(t, tc.cfg.Host, s.host)
			assert.Equal(t, tc.wantAuth, s.auth != nil)
		})
	}
}

func TestSMTPSendRejectsInvalidRecipient(t *testing.T) {
	t.Parallel()
	s, err := NewSMTP(SMTPConfig{Host: "localhost", Port: 1025, From: "a@x.dev"})
	require.NoError(t, err)

	// Falha antes de conectar: o endereço é validado primeiro.
	err = s.Send(t.Context(), Message{To: "ana@x.dev\r\nBcc: b@x.dev", Subject: "Oi"})

	require.ErrorContains(t, err, "destinatário inválido")
}

func TestCompose(t *testing.T) {
	t.Parallel()
	m := Message{
		To:      "ana@x.dev",
		Subject: "Redefinição de senha",
		Text:    "Olá, Ana! Linha longa " + strings.Repeat("x", 100),
		HTML:    `<p>Olá, <a href="https://x.dev/?a=1&amp;b=2">Ana</a>!</p>`,
	}

	raw, err := compose(from, to, m, now)
	require.NoError(t, err)

	msg, err := mail.ReadMessage(bytes.NewReader(raw))
	require.NoError(t, err)
	assert.Equal(t, `"OdontoLuna" <nao-responda@odontoluna.dev>`, msg.Header.Get("From"))
	assert.Equal(t, "<ana@x.dev>", msg.Header.Get("To"))
	assert.Equal(t, "1.0", msg.Header.Get("MIME-Version"))
	subject, err := new(mime.WordDecoder).DecodeHeader(msg.Header.Get("Subject"))
	require.NoError(t, err)
	assert.Equal(t, m.Subject, subject)
	date, err := msg.Header.Date()
	require.NoError(t, err)
	assert.True(t, now.Equal(date))

	mediaType, params, err := mime.ParseMediaType(msg.Header.Get("Content-Type"))
	require.NoError(t, err)
	assert.Equal(t, "multipart/alternative", mediaType)

	type part struct{ contentType, body string }
	var parts []part
	mr := multipart.NewReader(msg.Body, params["boundary"])
	for {
		p, err := mr.NextRawPart()
		if err == io.EOF {
			break
		}
		require.NoError(t, err)
		assert.Equal(t, "quoted-printable", p.Header.Get("Content-Transfer-Encoding"))
		body, err := io.ReadAll(quotedprintable.NewReader(p))
		require.NoError(t, err)
		parts = append(parts, part{p.Header.Get("Content-Type"), string(body)})
	}
	assert.Equal(t, []part{
		{"text/plain; charset=utf-8", m.Text},
		{"text/html; charset=utf-8", m.HTML},
	}, parts)

	for line := range strings.SplitSeq(string(raw), "\r\n") {
		assert.LessOrEqual(t, len(line), 998, "RFC 5322 limita a linha a 998 bytes")
	}
}

func TestComposeRejectsHeaderInjection(t *testing.T) {
	t.Parallel()
	for _, subject := range []string{"Oi\r\nBcc: b@x.dev", "Oi\nBcc: b@x.dev", "Oi\rX"} {
		_, err := compose(from, to, Message{Subject: subject}, now)
		assert.Error(t, err, "%q", subject)
	}
}
