package documents

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jardelkuhnen/odontoluna/api/internal/platform/auth"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/httpx"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/storage"
)

func ftyp(brand string) []byte {
	return append([]byte{0, 0, 0, 0x18, 'f', 't', 'y', 'p'}, []byte(brand)...)
}

func TestDetectContentType(t *testing.T) {
	t.Parallel()
	png := []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1A, '\n', 0, 0}
	tests := []struct {
		name string
		head []byte
		want string
		ok   bool
	}{
		{"pdf", []byte("%PDF-1.7\n"), TypePDF, true},
		{"jpeg", []byte{0xFF, 0xD8, 0xFF, 0xE0}, TypeJPEG, true},
		{"png", png, TypePNG, true},
		{"heic", ftyp("heic"), TypeHEIC, true},
		{"heix", ftyp("heix"), TypeHEIC, true},
		{"mif1", ftyp("mif1"), TypeHEIC, true},
		{"mp4 não é heic", ftyp("isom"), "", false},
		{"ftyp curto", append([]byte{0, 0, 0, 0x18, 'f', 't', 'y', 'p'}, "hei"...), "", false},
		{"png truncado", png[:7], "", false},
		{"jpeg truncado", []byte{0xFF, 0xD8}, "", false},
		{"pdf sem hífen", []byte("%PDF"), "", false},
		{"exe", []byte("MZ\x90\x00"), "", false},
		{"vazio", nil, "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, ok := detectContentType(tt.head)
			assert.Equal(t, tt.want, got)
			assert.Equal(t, tt.ok, ok)
		})
	}
}

func TestValidateObject(t *testing.T) {
	t.Parallel()
	pdf := []byte("%PDF-1.7\n....")
	tests := []struct {
		name string
		doc  Document
		obj  storage.Object
		ok   bool
	}{
		{"ok", Document{ContentType: TypePDF, SizeBytes: 100}, storage.Object{Size: 100, Head: pdf}, true},
		{"no limite", Document{ContentType: TypePDF, SizeBytes: MaxSizeBytes}, storage.Object{Size: MaxSizeBytes, Head: pdf}, true},
		{"tamanho diferente do declarado", Document{ContentType: TypePDF, SizeBytes: 100}, storage.Object{Size: 101, Head: pdf}, false},
		{"acima do limite", Document{ContentType: TypePDF, SizeBytes: MaxSizeBytes + 1}, storage.Object{Size: MaxSizeBytes + 1, Head: pdf}, false},
		{"conteúdo de outro tipo", Document{ContentType: TypePNG, SizeBytes: 100}, storage.Object{Size: 100, Head: pdf}, false},
		{"conteúdo desconhecido", Document{ContentType: TypePDF, SizeBytes: 100}, storage.Object{Size: 100, Head: []byte("MZ")}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			err := validateObject(tt.doc, tt.obj)
			if tt.ok {
				assert.NoError(t, err)
				return
			}
			assert.Same(t, errInvalidFile, err)
		})
	}
}

func TestValidateUpload(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name        string
		contentType string
		size        int64
		fields      map[string]string
	}{
		{"ok", TypeJPEG, 1, nil},
		{"no limite", TypeHEIC, MaxSizeBytes, nil},
		{"acima do limite", TypePDF, MaxSizeBytes + 1, map[string]string{"size_bytes": "Deve ter entre 1 byte e 15 MB"}},
		{"zero", TypePDF, 0, map[string]string{"size_bytes": "Deve ter entre 1 byte e 15 MB"}},
		{"negativo", TypePDF, -5, map[string]string{"size_bytes": "Deve ter entre 1 byte e 15 MB"}},
		{"tipo não aceito", "application/dicom", 10, map[string]string{"content_type": "Aceitos: PDF, JPG, PNG e HEIC"}},
		{"os dois", "text/html", 0, map[string]string{
			"content_type": "Aceitos: PDF, JPG, PNG e HEIC", "size_bytes": "Deve ter entre 1 byte e 15 MB",
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			err := validateUpload(tt.contentType, tt.size)
			if tt.fields == nil {
				assert.NoError(t, err)
				return
			}
			var e *httpx.Error
			require.True(t, errors.As(err, &e))
			assert.Equal(t, tt.fields, e.Fields)
		})
	}
}

func TestCleanName(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, in, want string
		ok             bool
	}{
		{"simples", "raio-x.png", "raio-x.png", true},
		{"espaços das pontas", "  rg frente.jpg  ", "rg frente.jpg", true},
		{"diretório unix", "../../etc/passwd", "passwd", true},
		{"diretório windows", `C:\fotos\rg.jpg`, "rg.jpg", true},
		{"controle", "a\x00b\nc.pdf", "abc.pdf", true},
		{"vazio", "   ", "", false},
		{"só ponto", ".", "", false},
		{"só barra", "///", "", false},
		{"só controle", "\x00\x01", "", false},
		{"200 caracteres", strings.Repeat("é", 200), strings.Repeat("é", 200), true},
		{"201 caracteres", strings.Repeat("é", 201), "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := cleanName(tt.in)
			if !tt.ok {
				var e *httpx.Error
				require.True(t, errors.As(err, &e))
				assert.Contains(t, e.Fields, "name")
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestCanAccess(t *testing.T) {
	t.Parallel()
	tests := []struct {
		role     auth.Role
		category string
		want     bool
	}{
		{auth.Admin, CategoryClinical, true},
		{auth.Admin, CategoryAdministrative, true},
		{auth.Dentist, CategoryClinical, true},
		{auth.Dentist, CategoryAdministrative, true},
		{auth.Reception, CategoryClinical, false},
		{auth.Reception, CategoryAdministrative, true},
		{auth.Role("outro"), CategoryAdministrative, false},
		{auth.Admin, "outra", false},
	}
	for _, tt := range tests {
		t.Run(string(tt.role)+"/"+tt.category, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.want, canAccess(tt.role, tt.category))
		})
	}
}

func TestObjectKey(t *testing.T) {
	t.Parallel()
	c, p, d := uuid.New(), uuid.New(), uuid.New()
	assert.Equal(t, c.String()+"/"+p.String()+"/"+d.String(), objectKey(c, p, d))
}

func TestParseDisposition(t *testing.T) {
	t.Parallel()
	tests := []struct {
		in         string
		inline, ok bool
	}{
		{"", false, true},
		{"attachment", false, true},
		{"inline", true, true},
		{"Inline", false, false},
		{"bogus", false, false},
	}
	for _, tt := range tests {
		inline, ok := parseDisposition(tt.in)
		assert.Equal(t, tt.inline, inline, tt.in)
		assert.Equal(t, tt.ok, ok, tt.in)
	}
}

func TestListCategories(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		role     auth.Role
		category string
		want     []string
		invalid  bool
	}{
		{"admin sem filtro", auth.Admin, "", []string{CategoryClinical, CategoryAdministrative, CategoryVisitTerm, CategoryIssued}, false},
		{"dentista sem filtro", auth.Dentist, "", []string{CategoryClinical, CategoryAdministrative, CategoryVisitTerm, CategoryIssued}, false},
		{"recepção sem filtro", auth.Reception, "", []string{CategoryAdministrative, CategoryVisitTerm}, false},
		{"admin filtra termo", auth.Admin, CategoryVisitTerm, []string{CategoryVisitTerm}, false},
		{"recepção filtra termo", auth.Reception, CategoryVisitTerm, []string{CategoryVisitTerm}, false},
		{"recepção filtra clínico", auth.Reception, CategoryClinical, []string{}, false},
		{"dentista filtra emitido", auth.Dentist, CategoryIssued, []string{CategoryIssued}, false},
		{"recepção filtra emitido", auth.Reception, CategoryIssued, []string{}, false},
		{"categoria inexistente", auth.Admin, "xyz", nil, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := listCategories(tt.role, tt.category)
			if tt.invalid {
				var e *httpx.Error
				require.ErrorAs(t, err, &e)
				assert.Equal(t, "Categoria inválida", e.Fields["category"])
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
			assert.NotNil(t, got, "lista vazia, não nil: o SQL filtra por any(array)")
		})
	}
}

func TestSignedTermName(t *testing.T) {
	t.Parallel()
	// 17:05 UTC = 14:05 em São Paulo; 02:30 UTC do dia 2 = 23:30 do dia 1.
	assert.Equal(t, "Termo de atendimento 01/11/2026 14:05", signedTermName(time.Date(2026, 11, 1, 17, 5, 0, 0, time.UTC)))
	assert.Equal(t, "Termo de atendimento 01/11/2026 23:30", signedTermName(time.Date(2026, 11, 2, 2, 30, 0, 0, time.UTC)))
}

func TestDocumentSigned(t *testing.T) {
	t.Parallel()
	id := uuid.New()
	assert.False(t, Document{}.Signed())
	assert.True(t, Document{AppointmentID: &id}.Signed())
}

func TestDocumentGenerated(t *testing.T) {
	t.Parallel()
	id := uuid.New()
	assert.False(t, Document{Category: CategoryClinical}.Generated())
	assert.False(t, Document{Category: CategoryAdministrative}.Generated())
	assert.True(t, Document{Category: CategoryVisitTerm, AppointmentID: &id}.Generated())
	assert.True(t, Document{Category: CategoryIssued}.Generated())
}

func TestIssuedName(t *testing.T) {
	t.Parallel()
	assert.Equal(t, "Receituário simples 29/11/2026 23:30", issuedName("Receituário simples", time.Date(2026, 11, 30, 2, 30, 0, 0, time.UTC)))
}
