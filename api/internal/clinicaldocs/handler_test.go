//go:build integration

package clinicaldocs_test

import (
	"bytes"
	"compress/zlib"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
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
}

type prescription struct {
	ID            string  `json:"id"`
	PatientID     string  `json:"patient_id"`
	DocumentID    string  `json:"document_id"`
	Kind          string  `json:"kind"`
	Subtype       string  `json:"subtype"`
	AppointmentID *string `json:"appointment_id"`
	DentistID     string  `json:"dentist_id"`
	DentistName   string  `json:"dentist_name"`
	DentistCRO    string  `json:"dentist_cro"`
	Items         []struct {
		Medication   string `json:"medication"`
		Dosage       string `json:"dosage"`
		Quantity     string `json:"quantity"`
		Instructions string `json:"instructions"`
	} `json:"items"`
	Notes    string `json:"notes"`
	IssuedAt string `json:"issued_at"`
}

type clinic struct {
	t       *testing.T
	h       http.Handler
	env     testutil.Clinics
	tenant  testutil.Tenant
	patient string
	room    string
	hours   int
}

func newClinics(t *testing.T) (a, b *clinic) {
	t.Helper()
	env := testutil.TwoClinics(t)
	cfg := testutil.ConfigWithStorage(t)
	h := server.New(cfg, logging.New(io.Discard), env.Pool, &mail.FakeSender{})
	setup := func(tn testutil.Tenant) *clinic {
		c := &clinic{t: t, h: h, env: env, tenant: tn}
		c.patient = c.id(tn.Admin.Token, "POST", "/api/v1/patients", `{"full_name":"Maria da Silva","birth_date":"1990-03-07"}`)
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

func (c *clinic) appointment() string {
	c.t.Helper()
	start := time.Date(2030, 3, 4, 12, 0, 0, 0, time.UTC).Add(time.Duration(c.hours) * time.Hour)
	c.hours++
	return c.id(c.tenant.Admin.Token, "POST", "/api/v1/appointments", fmt.Sprintf(
		`{"patient_id":%q,"dentist_id":%q,"room_id":%q,"starts_at":%q,"ends_at":%q}`,
		c.patient, c.tenant.Dentist.ID, c.room, start.Format(time.RFC3339), start.Add(30*time.Minute).Format(time.RFC3339)))
}

const items = `[{"medication":"Amoxicilina","dosage":"500 mg","quantity":"21 cápsulas","instructions":"1 cápsula de 8 em 8 horas por 7 dias"},` +
	`{"medication":"Ibuprofeno","dosage":"600 mg","quantity":"10 comprimidos"}]`

func body(extra string) string {
	return fmt.Sprintf(`{"items":%s,"notes":"Evitar bebida alcoólica."%s}`, items, extra)
}

func (c *clinic) prescribe(token, patient, payload string) *httptest.ResponseRecorder {
	c.t.Helper()
	return c.do(token, "POST", "/api/v1/patients/"+patient+"/prescriptions", payload)
}

func (c *clinic) documents(token string) []document {
	c.t.Helper()
	return decode[[]document](c.t, c.must(token, "GET", "/api/v1/patients/"+c.patient+"/documents", "", http.StatusOK))
}

// pdf baixa o PDF pela URL assinada de /documents/{id}/download.
func (c *clinic) pdf(token, id string) []byte {
	c.t.Helper()
	dl := decode[struct{ URL string }](c.t, c.must(token, "GET", "/api/v1/documents/"+id+"/download?disposition=inline", "", http.StatusOK))
	resp, err := http.Get(dl.URL)
	require.NoError(c.t, err)
	defer func() { _ = resp.Body.Close() }()
	require.Equal(c.t, http.StatusOK, resp.StatusCode)
	out, err := io.ReadAll(resp.Body)
	require.NoError(c.t, err)
	return out
}

// pdfText devolve o texto das páginas do PDF: as streams vêm compactadas
// (flate) e o texto em cp1252 (á é \xe1, Ç é \xc7).
func pdfText(t *testing.T, pdf []byte) string {
	t.Helper()
	var all strings.Builder
	rest := pdf
	for {
		i := bytes.Index(rest, []byte("stream\n"))
		if i < 0 {
			return all.String()
		}
		rest = rest[i+len("stream\n"):]
		r, err := zlib.NewReader(bytes.NewReader(rest))
		if err != nil {
			continue
		}
		b, err := io.ReadAll(r)
		require.NoError(t, err)
		all.Write(b)
	}
}

var issuedName = regexp.MustCompile(`^Receituário simples \d{2}/\d{2}/\d{4} \d{2}:\d{2}$`)

func TestDentistIssuesPrescription(t *testing.T) {
	t.Parallel()
	a, _ := newClinics(t)
	dentist := a.tenant.Dentist
	appt := a.appointment()

	w := a.prescribe(dentist.Token, a.patient, body(fmt.Sprintf(`,"appointment_id":%q`, appt)))
	require.Equal(t, http.StatusCreated, w.Code, w.Body.String())
	p := decode[prescription](t, w)
	assert.Equal(t, "prescription", p.Kind)
	assert.Equal(t, "simple", p.Subtype)
	assert.Equal(t, a.patient, p.PatientID)
	assert.Equal(t, dentist.ID.String(), p.DentistID)
	assert.Equal(t, dentist.Name, p.DentistName)
	require.NotNil(t, dentist.Cro)
	assert.Equal(t, *dentist.Cro, p.DentistCRO)
	require.NotNil(t, p.AppointmentID)
	assert.Equal(t, appt, *p.AppointmentID)
	require.Len(t, p.Items, 2)
	assert.Equal(t, "Amoxicilina", p.Items[0].Medication)
	assert.Equal(t, "Evitar bebida alcoólica.", p.Notes)

	// O PDF está no histórico do paciente, com nome, categoria e autor.
	docs := a.documents(dentist.Token)
	require.Len(t, docs, 1)
	d := docs[0]
	assert.Equal(t, p.DocumentID, d.ID)
	assert.Equal(t, "issued", d.Category)
	assert.Equal(t, "application/pdf", d.ContentType)
	assert.Regexp(t, issuedName, d.Name)
	assert.Equal(t, dentist.Name, d.UploadedByName)

	// O PDF traz clínica, paciente, itens e dentista com CRO.
	file := a.pdf(dentist.Token, d.ID)
	require.True(t, bytes.HasPrefix(file, []byte("%PDF-")))
	text := pdfText(t, file)
	for _, want := range []string{
		strings.TrimPrefix(a.tenant.Clinic.TradeName, "Clínica "), "Maria da Silva", "07/03/1990", "1. Amoxicilina - 500 mg",
		"Quantidade: 10 comprim", dentist.Name, *dentist.Cro,
	} {
		assert.Contains(t, text, want)
	}

	// Sem categoria que o cliente possa enviar ou excluir: é imutável.
	a.must(dentist.Token, "DELETE", "/api/v1/documents/"+d.ID, "", http.StatusConflict)
	a.must(a.tenant.Admin.Token, "DELETE", "/api/v1/documents/"+d.ID, "", http.StatusConflict)
	assert.Len(t, a.documents(dentist.Token), 1)
	a.must(dentist.Token, "POST", "/api/v1/patients/"+a.patient+"/documents",
		`{"category":"issued","name":"x.pdf","content_type":"application/pdf","size_bytes":10}`, http.StatusUnprocessableEntity)
}

func TestAdminIssuesOnBehalfOfDentist(t *testing.T) {
	t.Parallel()
	a, _ := newClinics(t)
	admin, dentist := a.tenant.Admin, a.tenant.Dentist

	a.must(admin.Token, "POST", "/api/v1/patients/"+a.patient+"/prescriptions", body(""), http.StatusUnprocessableEntity)

	w := a.prescribe(admin.Token, a.patient, body(fmt.Sprintf(`,"dentist_id":%q`, dentist.ID)))
	require.Equal(t, http.StatusCreated, w.Code, w.Body.String())
	p := decode[prescription](t, w)
	assert.Equal(t, dentist.ID.String(), p.DentistID)
	assert.Equal(t, dentist.Name, p.DentistName)
	docs := a.documents(admin.Token)
	require.Len(t, docs, 1)
	assert.Equal(t, admin.Name, docs[0].UploadedByName, "quem emitiu")

	// Admin não emite em nome de quem não é dentista.
	a.must(admin.Token, "POST", "/api/v1/patients/"+a.patient+"/prescriptions",
		body(fmt.Sprintf(`,"dentist_id":%q`, a.tenant.Reception.ID)), http.StatusUnprocessableEntity)
}

func TestDentistCannotIssueForAnotherDentist(t *testing.T) {
	t.Parallel()
	a, _ := newClinics(t)
	other := testutil.NewUser(t, a.env.Pool, a.tenant.Clinic.ID, "dentist")
	a.must(a.tenant.Dentist.Token, "POST", "/api/v1/patients/"+a.patient+"/prescriptions",
		body(fmt.Sprintf(`,"dentist_id":%q`, other.ID)), http.StatusForbidden)
}

func TestReceptionCannotIssue(t *testing.T) {
	t.Parallel()
	a, _ := newClinics(t)
	a.must(a.tenant.Reception.Token, "POST", "/api/v1/patients/"+a.patient+"/prescriptions", body(""), http.StatusForbidden)
	a.must("", "POST", "/api/v1/patients/"+a.patient+"/prescriptions", body(""), http.StatusUnauthorized)
	for _, role := range []string{a.tenant.Admin.Token, a.tenant.Dentist.Token} {
		assert.Empty(t, a.documents(role))
	}
}

func TestDentistWithoutCRODoesNotGeneratePDF(t *testing.T) {
	t.Parallel()
	a, _ := newClinics(t)
	_, err := a.env.Pool.Exec(context.Background(), `update users set cro = $2 where id = $1`, a.tenant.Dentist.ID, "  ")
	require.NoError(t, err)

	w := a.prescribe(a.tenant.Dentist.Token, a.patient, body(""))
	require.Equal(t, http.StatusUnprocessableEntity, w.Code, w.Body.String())
	assert.Contains(t, w.Body.String(), "dentist_without_cro")
	assert.Contains(t, w.Body.String(), "CRO")
	assert.Empty(t, a.documents(a.tenant.Admin.Token), "nenhum PDF incompleto")
}

func TestInactiveDentistCannotBeIssuer(t *testing.T) {
	t.Parallel()
	a, _ := newClinics(t)
	_, err := a.env.Pool.Exec(context.Background(), `update users set active = false where id = $1`, a.tenant.Dentist.ID)
	require.NoError(t, err)
	a.must(a.tenant.Admin.Token, "POST", "/api/v1/patients/"+a.patient+"/prescriptions",
		body(fmt.Sprintf(`,"dentist_id":%q`, a.tenant.Dentist.ID)), http.StatusUnprocessableEntity)
}

func TestValidation(t *testing.T) {
	t.Parallel()
	a, _ := newClinics(t)
	tok := a.tenant.Dentist.Token
	for name, payload := range map[string]string{
		"sem itens":       `{"items":[]}`,
		"item incompleto": `{"items":[{"medication":"Dipirona"}]}`,
		"corpo inválido":  `{"items":`,
	} {
		w := a.prescribe(tok, a.patient, payload)
		assert.Contains(t, []int{http.StatusUnprocessableEntity, http.StatusBadRequest}, w.Code, name+": "+w.Body.String())
	}
	a.must(tok, "POST", "/api/v1/patients/"+a.patient+"/prescriptions", `{"items":[{"medication":"Dipirona"}]}`, http.StatusUnprocessableEntity)
	assert.Empty(t, a.documents(tok))
}

func TestAppointmentOfAnotherPatientIsNotFound(t *testing.T) {
	t.Parallel()
	a, _ := newClinics(t)
	appt := a.appointment()
	other := a.id(a.tenant.Admin.Token, "POST", "/api/v1/patients", `{"full_name":"João Souza"}`)
	a.must(a.tenant.Dentist.Token, "POST", "/api/v1/patients/"+other+"/prescriptions",
		body(fmt.Sprintf(`,"appointment_id":%q`, appt)), http.StatusNotFound)
	assert.Empty(t, a.documents(a.tenant.Dentist.Token))
}

// Isolamento (AGENTS.md, multi-tenancy): a clínica B não emite para paciente
// da A, não usa consulta nem dentista da A, e não vê o PDF da A.
func TestTenantIsolation(t *testing.T) {
	t.Parallel()
	a, b := newClinics(t)
	apptA := a.appointment()
	bAdmin, bDentist := b.tenant.Admin.Token, b.tenant.Dentist.Token

	issued := decode[prescription](t, a.must(a.tenant.Dentist.Token, "POST", "/api/v1/patients/"+a.patient+"/prescriptions", body(""), http.StatusCreated))

	t.Run("paciente da A", func(t *testing.T) {
		for _, tok := range []string{bAdmin, bDentist} {
			b.must(tok, "POST", "/api/v1/patients/"+a.patient+"/prescriptions",
				body(fmt.Sprintf(`,"dentist_id":%q`, b.tenant.Dentist.ID)), http.StatusNotFound)
		}
	})
	t.Run("consulta da A em paciente da B", func(t *testing.T) {
		b.must(bDentist, "POST", "/api/v1/patients/"+b.patient+"/prescriptions",
			body(fmt.Sprintf(`,"appointment_id":%q`, apptA)), http.StatusNotFound)
	})
	t.Run("dentista da A como emissor na B", func(t *testing.T) {
		b.must(bAdmin, "POST", "/api/v1/patients/"+b.patient+"/prescriptions",
			body(fmt.Sprintf(`,"dentist_id":%q`, a.tenant.Dentist.ID)), http.StatusNotFound)
	})
	t.Run("PDF da A", func(t *testing.T) {
		b.must(bAdmin, "GET", "/api/v1/documents/"+issued.DocumentID+"/download", "", http.StatusNotFound)
		b.must(bAdmin, "DELETE", "/api/v1/documents/"+issued.DocumentID, "", http.StatusNotFound)
		b.must(bAdmin, "GET", "/api/v1/patients/"+a.patient+"/documents", "", http.StatusNotFound)
	})
	t.Run("nada vazou para a B", func(t *testing.T) {
		assert.Empty(t, b.documents(bAdmin))
		var n int
		require.NoError(t, b.env.Pool.QueryRow(context.Background(),
			`select count(*) from clinical_documents where clinic_id = $1`, b.tenant.Clinic.ID).Scan(&n))
		assert.Zero(t, n)
	})
	t.Run("id que não é UUID", func(t *testing.T) {
		b.must(bAdmin, "POST", "/api/v1/patients/"+uuid.NewString()+"/prescriptions",
			body(fmt.Sprintf(`,"dentist_id":%q`, b.tenant.Dentist.ID)), http.StatusNotFound)
		b.must(bAdmin, "POST", "/api/v1/patients/xyz/prescriptions", body(""), http.StatusNotFound)
	})
}

// Quem não vê a categoria issued (recepção) não a lista nem a baixa.
func TestReceptionDoesNotSeeIssuedDocuments(t *testing.T) {
	t.Parallel()
	a, _ := newClinics(t)
	issued := decode[prescription](t, a.must(a.tenant.Dentist.Token, "POST", "/api/v1/patients/"+a.patient+"/prescriptions", body(""), http.StatusCreated))
	assert.Empty(t, a.documents(a.tenant.Reception.Token))
	a.must(a.tenant.Reception.Token, "GET", "/api/v1/documents/"+issued.DocumentID+"/download", "", http.StatusNotFound)
	a.must(a.tenant.Reception.Token, "GET", "/api/v1/patients/"+a.patient+"/documents?category=issued", "", http.StatusOK)
	assert.Empty(t, decode[[]document](t, a.must(a.tenant.Reception.Token, "GET", "/api/v1/patients/"+a.patient+"/documents?category=issued", "", http.StatusOK)))
}
