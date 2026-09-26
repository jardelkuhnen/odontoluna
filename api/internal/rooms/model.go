// Package rooms são as salas (consultórios, cadeiras) da clínica.
package rooms

import (
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/jardelkuhnen/odontoluna/api/internal/platform/httpx"
)

type Room struct {
	ID        uuid.UUID
	ClinicID  uuid.UUID
	Name      string
	Color     string // #rrggbb
	Position  int32
	CreatedAt time.Time
	UpdatedAt time.Time
}

// Data são os campos editáveis. Position nil na criação põe a sala no fim.
type Data struct {
	Name     string
	Color    string
	Position *int32
}

var (
	ErrRoomNotFound  = httpx.NotFound("Sala não encontrada")
	ErrDuplicateName = httpx.Conflict("Já existe uma sala com este nome")
)

// normalize tira espaços do nome e deixa a cor como #rrggbb minúsculo
// (#ABC vira #aabbcc). O formato hex já foi validado no DTO.
func normalize(d Data) (Data, error) {
	d.Name = strings.TrimSpace(d.Name)
	if d.Name == "" {
		return Data{}, httpx.ValidationError(map[string]string{"name": "Campo obrigatório"})
	}
	c := strings.ToLower(d.Color)
	if len(c) == 4 {
		c = string([]byte{'#', c[1], c[1], c[2], c[2], c[3], c[3]})
	}
	d.Color = c
	return d, nil
}
