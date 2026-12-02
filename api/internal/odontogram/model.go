// Package odontogram é o odontograma do paciente: o estado atual de cada
// dente (numeração FDI) e o histórico de alterações, só de inclusão.
package odontogram

import (
	"time"

	"github.com/google/uuid"

	"github.com/jardelkuhnen/odontoluna/api/internal/platform/httpx"
)

type Kind string

// Espelham o check de odontogram_marks.kind (migração create_odontogram).
const (
	// Marcações de face: exigem surface.
	KindCavity      Kind = "cavity"
	KindRestoration Kind = "restoration"
	KindSealant     Kind = "sealant"
	// Estado do dente: um por dente; "presente" é não ter nenhum.
	KindAbsent     Kind = "absent"
	KindImplant    Kind = "implant"
	KindCrown      Kind = "crown"
	KindExtraction Kind = "extraction_indicated"
	// Ortodontia: um aparelho por dente.
	KindBracket Kind = "bracket"
	KindBand    Kind = "band"
)

type Status string

// Espelham o check de odontogram_marks.status.
const (
	StatusExisting Status = "existing"
	StatusPlanned  Status = "planned"
)

// Faces, espelhando o check de odontogram_marks.surface. Surface vazia é o
// dente inteiro.
const (
	SurfaceMesial   = "mesial"
	SurfaceDistal   = "distal"
	SurfaceOcclusal = "occlusal" // oclusal ou incisal
	SurfaceBuccal   = "buccal"   // vestibular
	SurfaceLingual  = "lingual"  // lingual ou palatina
)

var (
	ErrMarkNotFound   = httpx.NotFound("Marcação não encontrada")
	ErrToothAbsent    = httpx.Conflict("Dente ausente não aceita marcação de face nem ortodontia")
	ErrToothHasMarks  = httpx.Conflict("Remova as marcações de face e a ortodontia do dente antes de marcá-lo como ausente")
	ErrMarkNotPlanned = httpx.Conflict("Só uma marcação planejada pode ser marcada como realizada")
)

// Mark é a marcação atual de um dente. Surface vazia: dente inteiro.
type Mark struct {
	ID        uuid.UUID
	ClinicID  uuid.UUID
	PatientID uuid.UUID
	Tooth     int16
	Surface   string
	Kind      Kind
	Status    Status
	CreatedAt time.Time
	UpdatedAt time.Time
}

// Event é uma linha do histórico do dente. FromStatus e ToStatus vazios
// significam "sem a marcação" (criada ou removida).
type Event struct {
	ID            uuid.UUID
	Tooth         int16
	Surface       string
	Kind          Kind
	FromStatus    Status
	ToStatus      Status
	AppointmentID *uuid.UUID
	CreatedBy     uuid.UUID
	// AuthorName é nil se o autor não é mais da clínica.
	AuthorName *string
	CreatedAt  time.Time
}

// ValidTooth diz se t é um dente FDI: permanentes 11–18, 21–28, 31–38 e
// 41–48; decíduos 51–55, 61–65, 71–75 e 81–85.
func ValidTooth(t int16) bool {
	quadrant, n := t/10, t%10
	switch {
	case quadrant >= 1 && quadrant <= 4:
		return n >= 1 && n <= 8
	case quadrant >= 5 && quadrant <= 8:
		return n >= 1 && n <= 5
	}
	return false
}

func validSurface(s string) bool {
	switch s {
	case SurfaceMesial, SurfaceDistal, SurfaceOcclusal, SurfaceBuccal, SurfaceLingual:
		return true
	}
	return false
}

func (k Kind) onSurface() bool {
	return k == KindCavity || k == KindRestoration || k == KindSealant
}

func (k Kind) isState() bool {
	return k == KindAbsent || k == KindImplant || k == KindCrown || k == KindExtraction
}

func (k Kind) isOrtho() bool { return k == KindBracket || k == KindBand }

func (k Kind) valid() bool { return k.onSurface() || k.isState() || k.isOrtho() }

// sameGroup: duas marcações que não convivem no mesmo dente (um estado, um
// aparelho).
func sameGroup(a, b Kind) bool {
	return a.isState() && b.isState() || a.isOrtho() && b.isOrtho()
}

// Change é o pedido de pôr uma marcação (ou trocar a situação da existente).
type Change struct {
	Tooth   int16
	Surface string
	Kind    Kind
	Status  Status
}

// Validate confere o pedido sem olhar o estado atual do dente.
func (c Change) Validate() error {
	fields := map[string]string{}
	if !ValidTooth(c.Tooth) {
		fields["tooth"] = "Dente inválido"
	}
	if !c.Kind.valid() {
		fields["kind"] = "Tipo de marcação inválido"
	}
	if c.Status != StatusExisting && c.Status != StatusPlanned {
		fields["status"] = "Situação inválida"
	}
	switch {
	case c.Kind.valid() && c.Kind.onSurface() && !validSurface(c.Surface):
		fields["surface"] = "Informe a face do dente"
	case c.Kind.valid() && !c.Kind.onSurface() && c.Surface != "":
		fields["surface"] = "Este tipo de marcação vale para o dente inteiro"
	}
	if len(fields) > 0 {
		return httpx.ValidationError(fields)
	}
	return nil
}

func (c Change) targets(m Mark) bool {
	return m.Surface == c.Surface && m.Kind == c.Kind
}

// Resolve aplica as regras do dente à mudança, dadas as marcações atuais
// dele. Devolve as marcações que a mudança substitui (outro estado, outro
// aparelho) e a marcação atual do mesmo tipo e face, se houver.
//
// Dente ausente não aceita face nem ortodontia; marcar como ausente exige
// o dente sem face nem ortodontia (clínico: nada é apagado em silêncio).
func (c Change) Resolve(current []Mark) (replaced []Mark, same *Mark, err error) {
	for i, m := range current {
		switch {
		case c.targets(m):
			same = &current[i]
		case sameGroup(c.Kind, m.Kind):
			replaced = append(replaced, m)
		case m.Kind == KindAbsent && (c.Kind.onSurface() || c.Kind.isOrtho()):
			return nil, nil, ErrToothAbsent
		case c.Kind == KindAbsent && (m.Kind.onSurface() || m.Kind.isOrtho()):
			return nil, nil, ErrToothHasMarks
		}
	}
	return replaced, same, nil
}

// Perform é a mudança que realiza a marcação planejada: a mesma marcação
// (dente, face e tipo) passa a existente. Marcação que não está planejada
// é ErrMarkNotPlanned.
func (m Mark) Perform() (Change, error) {
	if m.Status != StatusPlanned {
		return Change{}, ErrMarkNotPlanned
	}
	return Change{Tooth: m.Tooth, Surface: m.Surface, Kind: m.Kind, Status: StatusExisting}, nil
}
