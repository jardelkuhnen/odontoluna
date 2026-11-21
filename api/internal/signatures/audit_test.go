//go:build integration

package signatures_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jardelkuhnen/odontoluna/api/internal/platform/logging"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/mail"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/testutil"
	"github.com/jardelkuhnen/odontoluna/api/internal/server"
)

type auditBody struct {
	Audited         bool   `json:"audited"`
	DocumentID      string `json:"document_id"`
	AppointmentID   string `json:"appointment_id"`
	SignedAt        string `json:"signed_at"`
	UserID          string `json:"user_id"`
	UserName        string `json:"user_name"`
	UserRole        string `json:"user_role"`
	SessionID       string `json:"session_id"`
	ClientIP        string `json:"client_ip"`
	ClientPort      *int   `json:"client_port"`
	UserAgent       string `json:"user_agent"`
	UserAgentShort  string `json:"user_agent_summary"`
	SignatureSHA256 string `json:"signature_sha256"`
	TermVersion     string `json:"term_version"`
	ConsentText     string `json:"consent_text"`
	ConsentAt       string `json:"consent_at"`
	PDFSHA256       string `json:"pdf_sha256"`
}

const chromeAndroid = "Mozilla/5.0 (Linux; Android 14; Pixel 8) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/130.0.0.0 Mobile Safari/537.36"

// complete conclui a consulta com assinatura, com os cabeçalhos dados.
func (c *clinic) complete(token, appt string, hdr map[string]string) *httptest.ResponseRecorder {
	c.t.Helper()
	req := httptest.NewRequest("POST", "/api/v1/appointments/"+appt+"/status", strings.NewReader(c.completeBody(c.t)))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	w := httptest.NewRecorder()
	c.h.ServeHTTP(w, req)
	require.Equal(c.t, http.StatusOK, w.Code, w.Body.String())
	return w
}

func (c *clinic) pdf(docID string) []byte {
	c.t.Helper()
	dl := decode[struct{ URL string }](c.t, c.must(c.tenant.Admin.Token, "GET", "/api/v1/documents/"+docID+"/download", "", http.StatusOK))
	resp, err := http.Get(dl.URL)
	require.NoError(c.t, err)
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(resp.Body)
	require.NoError(c.t, err)
	return body
}

func (c *clinic) audit(docID string) auditBody {
	c.t.Helper()
	return decode[auditBody](c.t, c.must(c.tenant.Admin.Token, "GET", "/api/v1/documents/"+docID+"/signature-audit", "", http.StatusOK))
}

func TestSignatureAuditRecordsOriginAndPDFHash(t *testing.T) {
	t.Parallel()
	a, _ := newClinics(t)
	appt := a.inTreatment()

	a.complete(a.tenant.Reception.Token, appt, map[string]string{"User-Agent": chromeAndroid})

	doc := a.documents(a.tenant.Admin.Token, "")[0]
	got := a.audit(doc.ID)
	assert.True(t, got.Audited)
	assert.Equal(t, doc.ID, got.DocumentID)
	assert.Equal(t, appt, got.AppointmentID)
	assert.Equal(t, a.tenant.Reception.ID.String(), got.UserID)
	assert.Equal(t, a.tenant.Reception.Name, got.UserName)
	assert.Equal(t, "reception", got.UserRole)
	assert.NotEmpty(t, got.SessionID)
	assert.Equal(t, "192.0.2.1", got.ClientIP, "sem proxy confiável vale o socket (httptest)")
	require.NotNil(t, got.ClientPort)
	assert.Equal(t, 1234, *got.ClientPort)
	assert.Equal(t, chromeAndroid, got.UserAgent)
	assert.Equal(t, "Chrome 130 · Android", got.UserAgentShort)
	assert.Equal(t, "2026-11-02.1", got.TermVersion)
	assert.Equal(t, "Li e concordo com o termo de atendimento.", got.ConsentText)
	assert.Equal(t, got.SignedAt, got.ConsentAt)
	assert.Regexp(t, `^[0-9a-f]{64}$`, got.SignatureSHA256)

	sum := sha256.Sum256(a.pdf(doc.ID))
	assert.Equal(t, hex.EncodeToString(sum[:]), got.PDFSHA256, "hash do PDF final guardado no banco")
}

func TestSignatureAuditClientIPFromTrustedProxy(t *testing.T) {
	t.Parallel()
	a, _ := newClinics(t)
	cfg := testutil.ConfigWithStorage(t)
	cfg.TrustedProxies = []netip.Prefix{netip.MustParsePrefix("192.0.2.0/24")} // RemoteAddr do httptest
	a.h = server.New(cfg, logging.New(io.Discard), a.pool, &mail.FakeSender{})
	appt := a.inTreatment()

	a.complete(a.tenant.Admin.Token, appt, map[string]string{
		"X-Forwarded-For":  "6.6.6.6, 7.7.7.7",
		"True-Client-IP":   "203.0.113.9", // nunca vence o CF-Connecting-IP
		"CF-Connecting-IP": "198.51.100.9",
	})

	got := a.audit(a.documents(a.tenant.Admin.Token, "")[0].ID)
	assert.Equal(t, "198.51.100.9", got.ClientIP)
	assert.Nil(t, got.ClientPort, "atrás do proxy a porta de origem fica vazia")
}

func TestSignatureAuditIgnoresProxyHeadersWithoutTrustedProxies(t *testing.T) {
	t.Parallel()
	a, _ := newClinics(t) // sem TRUSTED_PROXIES (padrão)
	appt := a.inTreatment()

	a.complete(a.tenant.Admin.Token, appt, map[string]string{
		"True-Client-IP":   "203.0.113.9",
		"CF-Connecting-IP": "203.0.113.9",
	})

	got := a.audit(a.documents(a.tenant.Admin.Token, "")[0].ID)
	assert.Equal(t, "192.0.2.1", got.ClientIP, "vale o socket")
	assert.NotNil(t, got.ClientPort, "do socket vem a porta")
}

func TestSignatureAuditIgnoresForgedForwardedFor(t *testing.T) {
	t.Parallel()
	a, _ := newClinics(t)
	appt := a.inTreatment()

	a.complete(a.tenant.Admin.Token, appt, map[string]string{"X-Forwarded-For": "6.6.6.6"})

	got := a.audit(a.documents(a.tenant.Admin.Token, "")[0].ID)
	assert.NotEqual(t, "6.6.6.6", got.ClientIP, "vale o socket")
	assert.NotNil(t, got.ClientPort, "do socket vem a porta")
}

func TestSignatureAuditRequiresConsent(t *testing.T) {
	t.Parallel()
	a, _ := newClinics(t)
	appt := a.inTreatment()
	body := strings.Replace(a.completeBody(t), `"consent":true,`, "", 1)

	w := a.must(a.tenant.Admin.Token, "POST", "/api/v1/appointments/"+appt+"/status", body, http.StatusUnprocessableEntity)

	assert.Contains(t, w.Body.String(), "signature.consent")
	assert.Equal(t, "in_treatment", a.appointment(appt).Status)
	assert.Empty(t, a.documents(a.tenant.Admin.Token, ""))
}

func TestSignatureAuditIsAdminOnly(t *testing.T) {
	t.Parallel()
	a, _ := newClinics(t)
	a.complete(a.tenant.Admin.Token, a.inTreatment(), nil)
	doc := a.documents(a.tenant.Admin.Token, "")[0]
	path := "/api/v1/documents/" + doc.ID + "/signature-audit"

	a.must(a.tenant.Dentist.Token, "GET", path, "", http.StatusForbidden)
	a.must(a.tenant.Reception.Token, "GET", path, "", http.StatusForbidden)
	a.must(a.tenant.Admin.Token, "GET", path, "", http.StatusOK)
	a.must("", "GET", path, "", http.StatusUnauthorized)
}

func TestSignatureAuditIsIsolatedByClinic(t *testing.T) {
	t.Parallel()
	a, b := newClinics(t)
	a.complete(a.tenant.Admin.Token, a.inTreatment(), nil)
	doc := a.documents(a.tenant.Admin.Token, "")[0]

	b.must(b.tenant.Admin.Token, "GET", "/api/v1/documents/"+doc.ID+"/signature-audit", "", http.StatusNotFound)
	b.must(b.tenant.Admin.Token, "GET", "/api/v1/documents/not-a-uuid/signature-audit", "", http.StatusNotFound)
}

func TestSignatureAuditTableIsAppendOnly(t *testing.T) {
	t.Parallel()
	a, _ := newClinics(t)
	a.complete(a.tenant.Admin.Token, a.inTreatment(), nil)
	ctx := context.Background()

	for _, stmt := range []string{
		"update signature_audits set user_name = 'outro'",
		"delete from signature_audits",
		"truncate signature_audits",
	} {
		_, err := a.pool.Exec(ctx, stmt)
		require.Error(t, err, stmt)
		assert.Contains(t, err.Error(), "append-only", stmt)
	}
	var n int
	require.NoError(t, a.pool.QueryRow(ctx, "select count(*) from signature_audits").Scan(&n))
	assert.Equal(t, 1, n)
}

func TestVisitTermBeforeAuditIsMarkedWithoutAudit(t *testing.T) {
	t.Parallel()
	a, b := newClinics(t)
	appt := a.inTreatment()
	a.must(a.tenant.Admin.Token, "POST", "/api/v1/appointments/"+appt+"/status", `{"status":"completed"}`, http.StatusOK)
	var docID string
	require.NoError(t, a.pool.QueryRow(context.Background(), fmt.Sprintf(`
		insert into patient_documents (clinic_id, patient_id, category, name, content_type, size_bytes, status,
		  uploaded_by, appointment_id, content_sha256, without_audit)
		values ($1, $2, 'visit_term', 'Termo antigo', 'application/pdf', 1, 'available', $3, $4, '%s', true)
		returning id`, strings.Repeat("a", 64)),
		a.tenant.Clinic.ID, a.patient, a.tenant.Admin.ID, appt).Scan(&docID))

	got := a.audit(docID)

	assert.False(t, got.Audited)
	assert.Empty(t, got.UserName)
	b.must(b.tenant.Admin.Token, "GET", "/api/v1/documents/"+docID+"/signature-audit", "", http.StatusNotFound)
}

func TestSignatureAuditOfOrdinaryDocumentIsNotFound(t *testing.T) {
	t.Parallel()
	a, _ := newClinics(t)
	d := decode[struct{ ID string }](t, a.must(a.tenant.Admin.Token, "POST", "/api/v1/patients/"+a.patient+"/documents",
		`{"category":"administrative","name":"rg.pdf","content_type":"application/pdf","size_bytes":10}`, http.StatusCreated))

	a.must(a.tenant.Admin.Token, "GET", "/api/v1/documents/"+d.ID+"/signature-audit", "", http.StatusNotFound)
}
