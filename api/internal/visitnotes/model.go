// Package visitnotes é a nota da visita: texto livre do dentista sobre a
// consulta, uma por consulta.
package visitnotes

import (
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/jardelkuhnen/odontoluna/api/internal/platform/httpx"
)

type Note struct {
	ID                  uuid.UUID
	ClinicID            uuid.UUID
	AppointmentID       uuid.UUID
	PatientID           uuid.UUID
	AppointmentStartsAt time.Time
	// AuthorID é quem gravou a última versão. AuthorName é nil se o autor
	// não é mais da clínica.
	AuthorID   uuid.UUID
	AuthorName *string
	Body       string
	CreatedAt  time.Time
	UpdatedAt  time.Time
}

// errNoteNotFound: a consulta existe e ainda não tem nota. O service devolve
// nil em vez do erro.
var errNoteNotFound = errors.New("visitnotes: note not found")

// maxBodyLength é o tamanho máximo da nota, em caracteres, já sem os
// espaços das pontas.
const maxBodyLength = 10000

// normalizeBody tira espaços das pontas e confere o tamanho do resultado:
// vazio ou acima de maxBodyLength é erro de validação.
func normalizeBody(body string) (string, error) {
	b := strings.TrimSpace(body)
	if b == "" {
		return "", httpx.ValidationError(map[string]string{"body": "Campo obrigatório"})
	}
	if utf8.RuneCountInString(b) > maxBodyLength {
		return "", httpx.ValidationError(map[string]string{"body": "Deve ter no máximo 10000 caracteres"})
	}
	return b, nil
}
