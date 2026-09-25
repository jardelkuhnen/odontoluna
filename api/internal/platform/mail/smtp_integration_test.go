//go:build integration

package mail

import (
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/wait"
)

// Entrega real num mailpit (o mesmo do docker compose) e confere pela API dele.
func TestSMTPSendDeliversToMailpit(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	ctr, err := testcontainers.Run(ctx, "axllent/mailpit:latest",
		testcontainers.WithExposedPorts("1025/tcp", "8025/tcp"),
		testcontainers.WithWaitStrategy(
			wait.ForListeningPort("1025/tcp"),
			wait.ForHTTP("/livez").WithPort("8025/tcp"),
		),
	)
	testcontainers.CleanupContainer(t, ctr)
	require.NoError(t, err)

	smtpAddr, err := ctr.PortEndpoint(ctx, "1025/tcp", "")
	require.NoError(t, err)
	apiURL, err := ctr.PortEndpoint(ctx, "8025/tcp", "http")
	require.NoError(t, err)
	host, portStr, err := net.SplitHostPort(smtpAddr)
	require.NoError(t, err)
	port, err := strconv.Atoi(portStr)
	require.NoError(t, err)

	s, err := NewSMTP(SMTPConfig{Host: host, Port: port, From: "OdontoLuna <nao-responda@odontoluna.dev>"})
	require.NoError(t, err)
	m, err := VerifyEmail("Ana Souza <ana@x.dev>", VerifyEmailData{Name: "Ana", URL: "https://app.odontoluna.dev/verificar?token=abc"})
	require.NoError(t, err)

	require.NoError(t, s.Send(ctx, m))

	var list struct {
		Messages []struct{ ID string }
	}
	getJSON(t, apiURL+"/api/v1/messages", &list)
	require.Len(t, list.Messages, 1)

	var got struct {
		Subject string
		From    struct{ Name, Address string }
		To      []struct{ Name, Address string }
		Text    string
		HTML    string
	}
	getJSON(t, fmt.Sprintf("%s/api/v1/message/%s", apiURL, list.Messages[0].ID), &got)
	assert.Equal(t, m.Subject, got.Subject)
	assert.Equal(t, "OdontoLuna", got.From.Name)
	assert.Equal(t, "nao-responda@odontoluna.dev", got.From.Address)
	require.Len(t, got.To, 1)
	assert.Equal(t, "ana@x.dev", got.To[0].Address)
	// Quoted-printable de texto usa CRLF como quebra de linha (RFC 2045).
	crlf := strings.NewReplacer("\r\n", "\n")
	assert.Equal(t, m.Text, crlf.Replace(got.Text))
	assert.Equal(t, m.HTML, crlf.Replace(got.HTML))
}

func getJSON(t *testing.T, url string, v any) {
	t.Helper()
	resp, err := http.Get(url) //nolint:noctx // teste
	require.NoError(t, err)
	defer func() { _ = resp.Body.Close() }()
	require.Equal(t, http.StatusOK, resp.StatusCode)
	require.NoError(t, json.NewDecoder(resp.Body).Decode(v))
}
