//go:build integration

package documents_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jardelkuhnen/odontoluna/api/internal/db"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/logging"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/mail"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/storage"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/testutil"
	"github.com/jardelkuhnen/odontoluna/api/internal/server"
)

var pdfBytes = append([]byte("%PDF-1.7\n"), bytes.Repeat([]byte("x"), 100)...)

type document struct {
	ID             string `json:"id"`
	PatientID      string `json:"patient_id"`
	Category       string `json:"category"`
	Name           string `json:"name"`
	ContentType    string `json:"content_type"`
	SizeBytes      int64  `json:"size_bytes"`
	Status         string `json:"status"`
	UploadedByName string `json:"uploaded_by_name"`
	UploadURL      string `json:"upload_url"`
	ExpiresAt      string `json:"expires_at"`
}

type fixture struct {
	t     *testing.T
	env   testutil.Clinics
	h     http.Handler
	store *storage.S3
	cfg   storage.Config
	// paciente de cada clínica
	patientA, patientB string
}

func newFixture(t *testing.T) fixture {
	t.Helper()
	env := testutil.TwoClinics(t)
	cfg := testutil.ConfigWithStorage(t)
	f := fixture{
		t: t, env: env, cfg: cfg.Storage(), store: storage.NewS3(cfg.Storage()),
		h: server.New(cfg, logging.New(io.Discard), env.Pool, &mail.FakeSender{}),
	}
	f.patientA = f.createPatient(env.A.Admin.Token)
	f.patientB = f.createPatient(env.B.Admin.Token)
	return f
}

func (f fixture) do(token, method, path, body string) *httptest.ResponseRecorder {
	f.t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	w := httptest.NewRecorder()
	f.h.ServeHTTP(w, req)
	return w
}

func decode[T any](t *testing.T, w *httptest.ResponseRecorder) T {
	t.Helper()
	var env struct{ Data T }
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &env), w.Body.String())
	return env.Data
}

func (f fixture) createPatient(token string) string {
	f.t.Helper()
	w := f.do(token, "POST", "/api/v1/patients", `{"full_name":"Paciente Teste"}`)
	require.Equal(f.t, http.StatusCreated, w.Code, w.Body.String())
	return decode[struct{ ID string }](f.t, w).ID
}

func uploadBody(category, name, contentType string, size int) string {
	return fmt.Sprintf(`{"category":%q,"name":%q,"content_type":%q,"size_bytes":%d}`, category, name, contentType, size)
}

// requestUpload pede a URL de envio e exige 201.
func (f fixture) requestUpload(token, patient, category, name, contentType string, size int) document {
	f.t.Helper()
	w := f.do(token, "POST", "/api/v1/patients/"+patient+"/documents", uploadBody(category, name, contentType, size))
	require.Equal(f.t, http.StatusCreated, w.Code, w.Body.String())
	return decode[document](f.t, w)
}

// put envia o arquivo direto à URL assinada, como o navegador faria.
func put(t *testing.T, rawURL, contentType string, body []byte) int {
	t.Helper()
	req, err := http.NewRequest(http.MethodPut, rawURL, bytes.NewReader(body))
	require.NoError(t, err)
	req.Header.Set("Content-Type", contentType)
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer func() { _ = resp.Body.Close() }()
	return resp.StatusCode
}

// uploaded faz o fluxo inteiro até o documento disponível.
func (f fixture) uploaded(token, patient, category, name string) document {
	f.t.Helper()
	d := f.requestUpload(token, patient, category, name, "application/pdf", len(pdfBytes))
	require.Equal(f.t, http.StatusOK, put(f.t, d.UploadURL, "application/pdf", pdfBytes))
	w := f.do(token, "POST", "/api/v1/documents/"+d.ID+"/confirm", "")
	require.Equal(f.t, http.StatusOK, w.Code, w.Body.String())
	return decode[document](f.t, w)
}

func (f fixture) list(token, patient string) []document {
	f.t.Helper()
	w := f.do(token, "GET", "/api/v1/patients/"+patient+"/documents", "")
	require.Equal(f.t, http.StatusOK, w.Code, w.Body.String())
	return decode[[]document](f.t, w)
}

func (f fixture) key(clinic, patient, id string) string { return clinic + "/" + patient + "/" + id }

func (f fixture) objectExists(key string) bool {
	f.t.Helper()
	_, err := f.store.Stat(context.Background(), key, 0)
	if err == storage.ErrObjectNotFound {
		return false
	}
	require.NoError(f.t, err)
	return true
}

func (f fixture) accessLogs(id string) []db.DocumentAccessLog {
	f.t.Helper()
	rows, err := db.New(f.env.Pool).ListDocumentAccessLogs(context.Background(), db.ListDocumentAccessLogsParams{
		ClinicID: f.env.A.Clinic.ID, DocumentID: uuid.MustParse(id),
	})
	require.NoError(f.t, err)
	return rows
}

func TestUploadConfirmDownloadFlow(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	admin := f.env.A.Admin.Token

	d := f.requestUpload(admin, f.patientA, "clinical", "Raio-X Panorâmico.pdf", "application/pdf", len(pdfBytes))
	assert.Equal(t, "pending", d.Status)
	assert.Equal(t, "Raio-X Panorâmico.pdf", d.Name)

	// URL de curta duração (5 min) e sem o nome original; a chave é
	// clinic_id/patient_id/id.
	u, err := url.Parse(d.UploadURL)
	require.NoError(t, err)
	assert.Equal(t, "300", u.Query().Get("X-Amz-Expires"))
	key := f.key(f.env.A.Clinic.ID.String(), f.patientA, d.ID)
	assert.True(t, strings.HasSuffix(u.Path, "/"+key), u.Path)
	assert.NotContains(t, d.UploadURL, "Raio")

	// Pendente: fora da lista e sem download.
	assert.Empty(t, f.list(admin, f.patientA))
	assert.Equal(t, http.StatusNotFound, f.do(admin, "GET", "/api/v1/documents/"+d.ID+"/download", "").Code)

	// Confirmar antes de enviar o arquivo.
	w := f.do(admin, "POST", "/api/v1/documents/"+d.ID+"/confirm", "")
	assert.Equal(t, http.StatusConflict, w.Code, w.Body.String())

	require.Equal(t, http.StatusOK, put(t, d.UploadURL, "application/pdf", pdfBytes))
	w = f.do(admin, "POST", "/api/v1/documents/"+d.ID+"/confirm", "")
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	confirmed := decode[document](t, w)
	assert.Equal(t, "available", confirmed.Status)
	assert.Equal(t, f.env.A.Admin.Name, confirmed.UploadedByName)

	// Confirmar de novo é idempotente.
	assert.Equal(t, http.StatusOK, f.do(admin, "POST", "/api/v1/documents/"+d.ID+"/confirm", "").Code)

	docs := f.list(admin, f.patientA)
	require.Len(t, docs, 1)
	assert.Equal(t, d.ID, docs[0].ID)
	assert.Equal(t, f.env.A.Admin.Name, docs[0].UploadedByName)
	assert.Empty(t, docs[0].UploadURL)

	// Download pela URL assinada.
	w = f.do(admin, "GET", "/api/v1/documents/"+d.ID+"/download", "")
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	dl := decode[struct {
		URL       string `json:"url"`
		ExpiresAt string `json:"expires_at"`
	}](t, w)
	du, err := url.Parse(dl.URL)
	require.NoError(t, err)
	assert.Equal(t, "300", du.Query().Get("X-Amz-Expires"))
	resp, err := http.Get(dl.URL)
	require.NoError(t, err)
	defer func() { _ = resp.Body.Close() }()
	got, _ := io.ReadAll(resp.Body)
	assert.Equal(t, http.StatusOK, resp.StatusCode)
	assert.Equal(t, pdfBytes, got)
	assert.Contains(t, resp.Header.Get("Content-Disposition"), "attachment")

	// disposition=inline assina para exibir; valor desconhecido é 422.
	w = f.do(admin, "GET", "/api/v1/documents/"+d.ID+"/download?disposition=inline", "")
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	inl := decode[struct {
		URL string `json:"url"`
	}](t, w)
	respInline, err := http.Get(inl.URL)
	require.NoError(t, err)
	require.NoError(t, respInline.Body.Close())
	assert.Contains(t, respInline.Header.Get("Content-Disposition"), "inline")
	assert.Equal(t, http.StatusUnprocessableEntity,
		f.do(admin, "GET", "/api/v1/documents/"+d.ID+"/download?disposition=bogus", "").Code)

	// Sem a assinatura o arquivo não é público.
	resp2, err := http.Get(strings.SplitN(dl.URL, "?", 2)[0])
	require.NoError(t, err)
	require.NoError(t, resp2.Body.Close())
	assert.NotEqual(t, http.StatusOK, resp2.StatusCode)

	// Cada URL emitida (anexo e inline) fica no log; a recusada não.
	logs := f.accessLogs(d.ID)
	require.Len(t, logs, 2)
	assert.Equal(t, "download", logs[0].Action)
	assert.Equal(t, f.env.A.Admin.ID, logs[0].UserID)
}

func TestConfirmRejectsInvalidFile(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	admin := f.env.A.Admin.Token
	exe := append([]byte("MZ\x90\x00"), bytes.Repeat([]byte("x"), 100)...)

	d := f.requestUpload(admin, f.patientA, "clinical", "exame.pdf", "application/pdf", len(exe))
	require.Equal(t, http.StatusOK, put(t, d.UploadURL, "application/pdf", exe))
	key := f.key(f.env.A.Clinic.ID.String(), f.patientA, d.ID)
	require.True(t, f.objectExists(key))

	w := f.do(admin, "POST", "/api/v1/documents/"+d.ID+"/confirm", "")

	assert.Equal(t, http.StatusUnprocessableEntity, w.Code, w.Body.String())
	assert.False(t, f.objectExists(key), "arquivo recusado é apagado do storage")
	assert.Empty(t, f.list(admin, f.patientA))
	assert.Equal(t, http.StatusNotFound, f.do(admin, "POST", "/api/v1/documents/"+d.ID+"/confirm", "").Code)
}

func TestUploadURLPinsSizeAndType(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	d := f.requestUpload(f.env.A.Admin.Token, f.patientA, "clinical", "a.pdf", "application/pdf", len(pdfBytes))

	// O storage recusa corpo de outro tamanho ou outro Content-Type.
	assert.Equal(t, http.StatusForbidden, put(t, d.UploadURL, "application/pdf", pdfBytes[:50]))
	assert.Equal(t, http.StatusForbidden, put(t, d.UploadURL, "text/html", pdfBytes))
}

func TestUploadValidation(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	admin := f.env.A.Admin.Token
	path := "/api/v1/patients/" + f.patientA + "/documents"
	tests := []struct {
		name, body string
		want       int
	}{
		{"acima de 15 MB", uploadBody("clinical", "a.pdf", "application/pdf", 15<<20+1), http.StatusUnprocessableEntity},
		{"zero byte", uploadBody("clinical", "a.pdf", "application/pdf", 0), http.StatusUnprocessableEntity},
		{"DICOM", uploadBody("clinical", "a.dcm", "application/dicom", 10), http.StatusUnprocessableEntity},
		{"categoria inválida", uploadBody("secret", "a.pdf", "application/pdf", 10), http.StatusUnprocessableEntity},
		{"sem nome", uploadBody("clinical", "  ", "application/pdf", 10), http.StatusUnprocessableEntity},
		{"corpo vazio", `{}`, http.StatusUnprocessableEntity},
		{"no limite", uploadBody("clinical", "a.pdf", "application/pdf", 15<<20), http.StatusCreated},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := f.do(admin, "POST", path, tt.body)
			assert.Equal(t, tt.want, w.Code, w.Body.String())
		})
	}
	// paciente que não é UUID
	assert.Equal(t, http.StatusNotFound, f.do(admin, "POST", "/api/v1/patients/x/documents", uploadBody("clinical", "a.pdf", "application/pdf", 10)).Code)
}

func TestNameIsStoredWithoutDirectories(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	d := f.requestUpload(f.env.A.Admin.Token, f.patientA, "clinical", "../../etc/passwd", "application/pdf", 10)
	assert.Equal(t, "passwd", d.Name)
}

func TestRoles(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	a := f.env.A
	clinical := f.uploaded(a.Dentist.Token, f.patientA, "clinical", "raio-x.pdf")
	admin := f.uploaded(a.Reception.Token, f.patientA, "administrative", "rg.pdf")

	t.Run("recepção não envia clínico", func(t *testing.T) {
		w := f.do(a.Reception.Token, "POST", "/api/v1/patients/"+f.patientA+"/documents",
			uploadBody("clinical", "x.pdf", "application/pdf", 10))
		assert.Equal(t, http.StatusForbidden, w.Code)
	})
	t.Run("recepção lista só administrativos", func(t *testing.T) {
		docs := f.list(a.Reception.Token, f.patientA)
		require.Len(t, docs, 1)
		assert.Equal(t, admin.ID, docs[0].ID)
	})
	t.Run("dentista e admin listam tudo", func(t *testing.T) {
		assert.Len(t, f.list(a.Dentist.Token, f.patientA), 2)
		assert.Len(t, f.list(a.Admin.Token, f.patientA), 2)
	})
	t.Run("recepção não baixa nem confirma clínico", func(t *testing.T) {
		assert.Equal(t, http.StatusNotFound, f.do(a.Reception.Token, "GET", "/api/v1/documents/"+clinical.ID+"/download", "").Code)
		assert.Equal(t, http.StatusNotFound, f.do(a.Reception.Token, "POST", "/api/v1/documents/"+clinical.ID+"/confirm", "").Code)
	})
	t.Run("recepção baixa administrativo", func(t *testing.T) {
		assert.Equal(t, http.StatusOK, f.do(a.Reception.Token, "GET", "/api/v1/documents/"+admin.ID+"/download", "").Code)
	})
	t.Run("recepção não exclui", func(t *testing.T) {
		assert.Equal(t, http.StatusForbidden, f.do(a.Reception.Token, "DELETE", "/api/v1/documents/"+admin.ID, "").Code)
	})
	t.Run("sem token", func(t *testing.T) {
		assert.Equal(t, http.StatusUnauthorized, f.do("", "GET", "/api/v1/patients/"+f.patientA+"/documents", "").Code)
		assert.Equal(t, http.StatusUnauthorized, f.do("", "GET", "/api/v1/documents/"+admin.ID+"/download", "").Code)
	})
}

func TestDelete(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	a := f.env.A
	d := f.uploaded(a.Admin.Token, f.patientA, "clinical", "raio-x.pdf")
	key := f.key(a.Clinic.ID.String(), f.patientA, d.ID)
	require.True(t, f.objectExists(key))

	w := f.do(a.Dentist.Token, "DELETE", "/api/v1/documents/"+d.ID, "")

	require.Equal(t, http.StatusNoContent, w.Code, w.Body.String())
	assert.False(t, f.objectExists(key))
	assert.Empty(t, f.list(a.Admin.Token, f.patientA))
	assert.Equal(t, http.StatusNotFound, f.do(a.Admin.Token, "GET", "/api/v1/documents/"+d.ID+"/download", "").Code)
	assert.Equal(t, http.StatusNotFound, f.do(a.Admin.Token, "DELETE", "/api/v1/documents/"+d.ID, "").Code)
	logs := f.accessLogs(d.ID)
	require.Len(t, logs, 1)
	assert.Equal(t, "delete", logs[0].Action)
	assert.Equal(t, a.Dentist.ID, logs[0].UserID)
}

// TestIsolation: a clínica B não lê, altera nem lista documentos da A (AGENTS.md §6).
func TestIsolation(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	d := f.uploaded(f.env.A.Admin.Token, f.patientA, "administrative", "rg.pdf")
	pending := f.requestUpload(f.env.A.Admin.Token, f.patientA, "administrative", "outro.pdf", "application/pdf", len(pdfBytes))
	tokenB := f.env.B.Admin.Token

	t.Run("listar paciente da A", func(t *testing.T) {
		assert.Equal(t, http.StatusNotFound, f.do(tokenB, "GET", "/api/v1/patients/"+f.patientA+"/documents", "").Code)
	})
	t.Run("enviar para paciente da A", func(t *testing.T) {
		w := f.do(tokenB, "POST", "/api/v1/patients/"+f.patientA+"/documents", uploadBody("administrative", "x.pdf", "application/pdf", 10))
		assert.Equal(t, http.StatusNotFound, w.Code)
	})
	t.Run("lista da B vazia", func(t *testing.T) {
		assert.Empty(t, f.list(tokenB, f.patientB))
	})
	t.Run("baixar, confirmar e excluir por id", func(t *testing.T) {
		assert.Equal(t, http.StatusNotFound, f.do(tokenB, "GET", "/api/v1/documents/"+d.ID+"/download", "").Code)
		assert.Equal(t, http.StatusNotFound, f.do(tokenB, "POST", "/api/v1/documents/"+pending.ID+"/confirm", "").Code)
		assert.Equal(t, http.StatusNotFound, f.do(tokenB, "DELETE", "/api/v1/documents/"+d.ID, "").Code)
	})
	t.Run("documento da A intacto", func(t *testing.T) {
		require.Len(t, f.list(f.env.A.Admin.Token, f.patientA), 1)
		assert.True(t, f.objectExists(f.key(f.env.A.Clinic.ID.String(), f.patientA, d.ID)))
		assert.Empty(t, f.accessLogs(d.ID))
	})
}
