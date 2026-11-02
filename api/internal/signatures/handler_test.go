//go:build integration

package signatures_test

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jardelkuhnen/odontoluna/api/internal/platform/logging"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/mail"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/testutil"
	"github.com/jardelkuhnen/odontoluna/api/internal/server"
)

type document struct {
	ID             string  `json:"id"`
	Category       string  `json:"category"`
	Name           string  `json:"name"`
	ContentType    string  `json:"content_type"`
	UploadedByName string  `json:"uploaded_by_name"`
	AppointmentID  *string `json:"appointment_id"`
	StartsAt       *string `json:"appointment_starts_at"`
	ContentSHA256  *string `json:"content_sha256"`
	ReopenedAt     *string `json:"reopened_at"`
}

type appointment struct {
	ID                  string  `json:"id"`
	Status              string  `json:"status"`
	Signed              bool    `json:"signed"`
	SignatureDocumentID *string `json:"signature_document_id"`
}

type clinic struct {
	t       *testing.T
	h       http.Handler
	pool    *pgxpool.Pool
	tenant  testutil.Tenant
	patient string
	room    string
	hours   int
}

func newClinics(t *testing.T) (a, b *clinic) {
	t.Helper()
	return newClinicsWithProxyHops(t, 0)
}

func newClinicsWithProxyHops(t *testing.T, hops int) (a, b *clinic) {
	t.Helper()
	env := testutil.TwoClinics(t)
	cfg := testutil.ConfigWithStorage(t)
	cfg.TrustedProxyHops = hops
	h := server.New(cfg, logging.New(io.Discard), env.Pool, &mail.FakeSender{})
	setup := func(tn testutil.Tenant) *clinic {
		c := &clinic{t: t, h: h, pool: env.Pool, tenant: tn}
		c.patient = c.id(tn.Admin.Token, "POST", "/api/v1/patients", `{"full_name":"Maria da Silva"}`)
		c.room = c.id(tn.Admin.Token, "POST", "/api/v1/rooms", `{"name":"Sala 1","color":"#3366ff"}`)
		return c
	}
	return setup(env.A), setup(env.B)
}

func (c *clinic) do(token, method, path, body string) *httptest.ResponseRecorder {
	c.t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)
	w := httptest.NewRecorder()
	c.h.ServeHTTP(w, req)
	return w
}

func (c *clinic) must(token, method, path, body string, want int) *httptest.ResponseRecorder {
	c.t.Helper()
	w := c.do(token, method, path, body)
	require.Equal(c.t, want, w.Code, w.Body.String())
	return w
}

func decode[T any](t *testing.T, w *httptest.ResponseRecorder) T {
	t.Helper()
	var env struct{ Data T }
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &env), w.Body.String())
	return env.Data
}

func (c *clinic) id(token, method, path, body string) string {
	c.t.Helper()
	return decode[struct{ ID string }](c.t, c.must(token, method, path, body, http.StatusCreated)).ID
}

// inTreatment agenda uma consulta e a leva até em atendimento.
func (c *clinic) inTreatment() string {
	c.t.Helper()
	tok := c.tenant.Admin.Token
	start := time.Date(2030, 3, 4, 12, 0, 0, 0, time.UTC).Add(time.Duration(c.hours) * time.Hour)
	c.hours++
	id := c.id(tok, "POST", "/api/v1/appointments", fmt.Sprintf(
		`{"patient_id":%q,"dentist_id":%q,"room_id":%q,"starts_at":%q,"ends_at":%q}`,
		c.patient, c.tenant.Dentist.ID, c.room, start.Format(time.RFC3339), start.Add(30*time.Minute).Format(time.RFC3339)))
	for _, st := range []string{"confirmed", "checked_in", "in_treatment"} {
		c.must(tok, "POST", "/api/v1/appointments/"+id+"/status", fmt.Sprintf(`{"status":%q}`, st), http.StatusOK)
	}
	return id
}

func pngBase64(t *testing.T) string {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 40, 20))
	for x := 0; x < 40; x++ {
		img.Set(x, 10, color.Black)
	}
	var buf bytes.Buffer
	require.NoError(t, png.Encode(&buf, img))
	return base64.StdEncoding.EncodeToString(buf.Bytes())
}

func (c *clinic) completeBody(t *testing.T) string {
	return fmt.Sprintf(`{"status":"completed","signature":{"consent":true,"guidance":"Evitar alimentos duros por 24h.","image":%q}}`, pngBase64(t))
}

func (c *clinic) appointment(id string) appointment {
	c.t.Helper()
	return decode[appointment](c.t, c.must(c.tenant.Admin.Token, "GET", "/api/v1/appointments/"+id, "", http.StatusOK))
}

func (c *clinic) documents(token, query string) []document {
	c.t.Helper()
	return decode[[]document](c.t, c.must(token, "GET", "/api/v1/patients/"+c.patient+"/documents"+query, "", http.StatusOK))
}

var termName = regexp.MustCompile(`^Termo de atendimento \d{2}/\d{2}/\d{4} \d{2}:\d{2}$`)

func TestCompleteWithSignatureStoresTerm(t *testing.T) {
	t.Parallel()
	a, _ := newClinics(t)
	admin := a.tenant.Admin.Token
	appt := a.inTreatment()

	a.must(a.tenant.Reception.Token, "POST", "/api/v1/appointments/"+appt+"/status", a.completeBody(t), http.StatusOK)

	got := a.appointment(appt)
	assert.True(t, got.Signed)
	require.NotNil(t, got.SignatureDocumentID)

	docs := a.documents(a.tenant.Reception.Token, "")
	require.Len(t, docs, 1, "a recepção vê o termo")
	d := docs[0]
	assert.Equal(t, *got.SignatureDocumentID, d.ID)
	assert.Equal(t, "visit_term", d.Category)
	assert.Equal(t, "application/pdf", d.ContentType)
	assert.Regexp(t, termName, d.Name)
	assert.Equal(t, a.tenant.Reception.Name, d.UploadedByName, "quem coletou")
	require.NotNil(t, d.AppointmentID)
	assert.Equal(t, appt, *d.AppointmentID)
	require.NotNil(t, d.StartsAt)
	assert.Equal(t, "2030-03-04T12:00:00Z", *d.StartsAt, "horário da consulta, para o vínculo na lista")
	require.NotNil(t, d.ContentSHA256)
	assert.Regexp(t, `^[0-9a-f]{64}$`, *d.ContentSHA256)
	assert.Nil(t, d.ReopenedAt)

	// O PDF está no bucket privado e abre pela URL assinada.
	dl := decode[struct{ URL string }](t, a.must(a.tenant.Dentist.Token, "GET", "/api/v1/documents/"+d.ID+"/download?disposition=inline", "", http.StatusOK))
	resp, err := http.Get(dl.URL)
	require.NoError(t, err)
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	assert.True(t, bytes.HasPrefix(body, []byte("%PDF-")))

	// Filtro por categoria.
	assert.Len(t, a.documents(admin, "?category=visit_term"), 1)
	assert.Empty(t, a.documents(admin, "?category=clinical"))
	assert.Empty(t, a.documents(a.tenant.Reception.Token, "?category=clinical"), "categoria que o papel não vê")
	a.must(admin, "GET", "/api/v1/patients/"+a.patient+"/documents?category=xyz", "", http.StatusUnprocessableEntity)

	// Imutável: nem admin exclui.
	a.must(admin, "DELETE", "/api/v1/documents/"+d.ID, "", http.StatusConflict)
	assert.Len(t, a.documents(admin, ""), 1)
}

func TestCompleteWithoutSignature(t *testing.T) {
	t.Parallel()
	a, _ := newClinics(t)
	appt := a.inTreatment()
	a.must(a.tenant.Admin.Token, "POST", "/api/v1/appointments/"+appt+"/status", `{"status":"completed"}`, http.StatusOK)

	got := a.appointment(appt)
	assert.Equal(t, "completed", got.Status)
	assert.False(t, got.Signed)
	assert.Nil(t, got.SignatureDocumentID)
	assert.Empty(t, a.documents(a.tenant.Admin.Token, ""))
}

func TestInvalidSignatureRollsBackCompletion(t *testing.T) {
	t.Parallel()
	a, _ := newClinics(t)
	admin := a.tenant.Admin.Token
	appt := a.inTreatment()
	path := "/api/v1/appointments/" + appt + "/status"

	notBase64 := `{"status":"completed","signature":{"consent":true,"guidance":"","image":"@@@"}}`
	a.must(admin, "POST", path, notBase64, http.StatusUnprocessableEntity)
	notPNG := fmt.Sprintf(`{"status":"completed","signature":{"consent":true,"guidance":"","image":%q}}`, base64.StdEncoding.EncodeToString([]byte("nada")))
	a.must(admin, "POST", path, notPNG, http.StatusUnprocessableEntity)
	// PNG só no começo: passa o prefixo, mas não decodifica.
	truncated := append([]byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1A, '\n'}, []byte("lixo")...)
	a.must(admin, "POST", path, fmt.Sprintf(`{"status":"completed","signature":{"consent":true,"guidance":"","image":%q}}`, base64.StdEncoding.EncodeToString(truncated)), http.StatusUnprocessableEntity)
	// Assinatura só vale na conclusão.
	a.must(admin, "POST", "/api/v1/appointments/"+a.inTreatment()+"/status",
		fmt.Sprintf(`{"status":"cancelled","signature":{"consent":true,"guidance":"","image":%q}}`, pngBase64(t)), http.StatusUnprocessableEntity)

	assert.Equal(t, "in_treatment", a.appointment(appt).Status, "a conclusão volta junto")
	assert.Empty(t, a.documents(admin, ""))
}

func TestReopenKeepsTermAsReopenedAndSignsAgain(t *testing.T) {
	t.Parallel()
	a, _ := newClinics(t)
	admin := a.tenant.Admin.Token
	appt := a.inTreatment()
	path := "/api/v1/appointments/" + appt
	a.must(admin, "POST", path+"/status", a.completeBody(t), http.StatusOK)
	first := a.documents(admin, "")[0]

	a.must(admin, "POST", path+"/reopen", "", http.StatusOK)
	got := a.appointment(appt)
	assert.False(t, got.Signed, "consulta reaberta volta a ficar sem assinatura")
	docs := a.documents(admin, "")
	require.Len(t, docs, 1, "o termo anterior nunca é apagado")
	assert.NotNil(t, docs[0].ReopenedAt)
	a.must(admin, "DELETE", "/api/v1/documents/"+first.ID, "", http.StatusConflict)

	a.must(admin, "POST", path+"/status", a.completeBody(t), http.StatusOK)
	docs = a.documents(admin, "")
	require.Len(t, docs, 2)
	var active, reopened int
	for _, d := range docs {
		if d.ReopenedAt == nil {
			active++
		} else {
			reopened++
		}
	}
	assert.Equal(t, 1, active)
	assert.Equal(t, 1, reopened)
	assert.True(t, a.appointment(appt).Signed)
}

func TestClientCannotUploadVisitTerm(t *testing.T) {
	t.Parallel()
	a, _ := newClinics(t)
	a.must(a.tenant.Admin.Token, "POST", "/api/v1/patients/"+a.patient+"/documents",
		`{"category":"visit_term","name":"x.pdf","content_type":"application/pdf","size_bytes":10}`, http.StatusUnprocessableEntity)
}

func TestSignedTermIsIsolatedByClinic(t *testing.T) {
	t.Parallel()
	a, b := newClinics(t)
	appt := a.inTreatment()
	a.must(a.tenant.Admin.Token, "POST", "/api/v1/appointments/"+appt+"/status", a.completeBody(t), http.StatusOK)
	doc := a.documents(a.tenant.Admin.Token, "")[0]

	bt := b.tenant.Admin.Token
	b.must(bt, "GET", "/api/v1/documents/"+doc.ID+"/download", "", http.StatusNotFound)
	b.must(bt, "DELETE", "/api/v1/documents/"+doc.ID, "", http.StatusNotFound)
	b.must(bt, "GET", "/api/v1/appointments/"+appt, "", http.StatusNotFound)
	b.must(bt, "GET", "/api/v1/patients/"+a.patient+"/documents", "", http.StatusNotFound)
	assert.Empty(t, b.documents(bt, ""))
}
