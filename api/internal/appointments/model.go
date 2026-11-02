// Package appointments é a agenda: consultas, seus estados e conflitos de
// horário.
package appointments

import (
	"math"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/jardelkuhnen/odontoluna/api/internal/inventory"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/auth"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/httpx"
)

type Status string

// Espelham o check de appointments.status (migração 00006).
const (
	StatusScheduled   Status = "scheduled"
	StatusConfirmed   Status = "confirmed"
	StatusCheckedIn   Status = "checked_in"
	StatusInTreatment Status = "in_treatment"
	StatusCompleted   Status = "completed"
	StatusCancelled   Status = "cancelled"
	StatusNoShow      Status = "no_show"
)

// transitions são as mudanças de status permitidas; status ausente é final.
var transitions = map[Status][]Status{
	StatusScheduled:   {StatusConfirmed, StatusCancelled, StatusNoShow, StatusCheckedIn},
	StatusConfirmed:   {StatusCheckedIn, StatusCancelled, StatusNoShow},
	StatusCheckedIn:   {StatusInTreatment, StatusCancelled},
	StatusInTreatment: {StatusCompleted},
}

// CanTransitionTo diz se a consulta pode ir de s para to.
func (s Status) CanTransitionTo(to Status) bool {
	for _, t := range transitions[s] {
		if t == to {
			return true
		}
	}
	return false
}

// Final diz se a consulta já terminou (concluída, cancelada ou falta) e não
// muda mais de horário, sala ou dentista.
func (s Status) Final() bool {
	return len(transitions[s]) == 0
}

type Appointment struct {
	ID        uuid.UUID
	ClinicID  uuid.UUID
	PatientID uuid.UUID
	Schedule
	Status             Status
	StatusChangedAt    time.Time
	CancellationReason *string
	// TreatmentPlanID e Maintenance marcam a próxima manutenção de um plano.
	TreatmentPlanID *uuid.UUID
	Maintenance     bool
	// SignatureDocumentID é o termo assinado vigente da consulta; nil quando
	// ela não tem assinatura (ou o termo é de uma consulta reaberta).
	SignatureDocumentID *uuid.UUID
	PatientName         string
	DentistName         string
	RoomName            string
	CreatedAt           time.Time
	UpdatedAt           time.Time
}

// Schedule são os campos que a consulta muda ao ser movida ou redimensionada.
type Schedule struct {
	DentistID uuid.UUID
	RoomID    uuid.UUID
	StartsAt  time.Time
	EndsAt    time.Time
	Reason    *string
}

// Followup é a próxima manutenção pedida junto com a conclusão da consulta:
// o plano e o novo horário. Dentista e sala são os da consulta concluída.
type Followup struct {
	PlanID           uuid.UUID
	StartsAt, EndsAt time.Time
}

// Signature é o termo de atendimento assinado na conclusão da consulta:
// as orientações ao paciente, a imagem PNG da assinatura e quem coletou.
// Ausente na conclusão sem assinatura.
type Signature struct {
	Guidance    string
	Image       []byte
	CollectedBy uuid.UUID
	// Origem da assinatura, preenchida pelo handler a partir do token e da
	// requisição, para a trilha de auditoria (internal/signatures).
	CollectedByRole string
	SessionID       string
	Client          httpx.ClientInfo
}

// maxSignatureImage é o maior PNG de assinatura aceito.
const maxSignatureImage = 512 << 10

// signatureError: o termo assinado só existe na conclusão; em outra mudança
// de status é erro de validação, em vez de ser descartado.
func signatureError(to Status, sig *Signature) error {
	if sig != nil && to != StatusCompleted {
		return httpx.ValidationError(map[string]string{"signature": "Só é aceito na conclusão"})
	}
	return nil
}

// followupError: a próxima manutenção só existe na conclusão; em outra
// mudança de status é erro de validação, em vez de ser descartada.
func followupError(to Status, f *Followup) error {
	if f != nil && to != StatusCompleted {
		return httpx.ValidationError(map[string]string{"next_maintenance": "Só é aceito na conclusão"})
	}
	return nil
}

// ListFilter: consultas que se sobrepõem a [From, To).
type ListFilter struct {
	From, To  time.Time
	RoomID    *uuid.UUID
	DentistID *uuid.UUID
	PatientID *uuid.UUID
}

// maxListRange é o maior intervalo da listagem da agenda.
const maxListRange = 31 * 24 * time.Hour

var (
	ErrAppointmentNotFound = httpx.NotFound("Consulta não encontrada")
	ErrInvalidTransition   = httpx.Conflict("Esta mudança de status não é permitida")
	ErrNotCompleted        = httpx.Conflict("Só uma consulta concluída pode ser reaberta")
	ErrFinal               = httpx.Conflict("Consulta concluída, cancelada ou com falta não pode ser alterada")
	ErrChanged             = httpx.Conflict("A consulta foi alterada por outra pessoa. Recarregue e tente de novo.")
	// ErrSlotTaken é o conflito de horário quando a consulta conflitante não
	// é mais encontrada (foi cancelada logo depois).
	ErrSlotTaken = httpx.Conflict("Horário indisponível")
)

// ConflictError é o conflito de horário (409) com a consulta que ocupa a
// sala ou o dentista no período.
type ConflictError struct {
	Message  string
	Conflict Appointment
}

func (e *ConflictError) Error() string { return "schedule_conflict: " + e.Message }

// newConflictError explica o conflito pela sala, se for ela, ou pelo dentista.
func newConflictError(s Schedule, conflict Appointment) *ConflictError {
	msg := "O dentista já tem consulta neste horário"
	if conflict.RoomID == s.RoomID {
		msg = "A sala já tem consulta neste horário"
	}
	return &ConflictError{Message: msg, Conflict: conflict}
}

// normalize limpa o motivo e confere o período.
func (s Schedule) normalize() (Schedule, error) {
	s.Reason = clean(s.Reason)
	if !s.EndsAt.After(s.StartsAt) {
		return Schedule{}, httpx.ValidationError(map[string]string{"ends_at": "Deve ser depois do início"})
	}
	return s, nil
}

// validate confere o período da listagem.
func (f ListFilter) validate() error {
	switch {
	case !f.To.After(f.From):
		return httpx.ValidationError(map[string]string{"to": "Deve ser depois de from"})
	case f.To.Sub(f.From) > maxListRange:
		return httpx.ValidationError(map[string]string{"to": "Intervalo máximo de 31 dias"})
	}
	return nil
}

// activeDentist: só dentista ativo atende consulta.
func activeDentist(role auth.Role, active bool) bool {
	return role == auth.Dentist && active
}

// cancellationReason limpa o motivo da mudança de status. Ele só existe no
// cancelamento; em outra mudança é erro de validação, em vez de ser
// descartado sem aviso. Motivo em branco é o mesmo que ausente.
func cancellationReason(to Status, reason *string) (*string, error) {
	r := clean(reason)
	if r != nil && to != StatusCancelled {
		return nil, httpx.ValidationError(map[string]string{"reason": "Só é aceito no cancelamento"})
	}
	return r, nil
}

// materialsError: a correção dos materiais usados só existe na conclusão; em
// outra mudança de status é erro de validação, em vez de ser descartada.
func materialsError(to Status, materials []inventory.Usage) error {
	if materials != nil && to != StatusCompleted {
		return httpx.ValidationError(map[string]string{"materials": "Só é aceito na conclusão"})
	}
	return nil
}

// clean tira espaços das pontas; texto vazio vira nil.
func clean(s *string) *string {
	if s == nil {
		return nil
	}
	v := strings.TrimSpace(*s)
	if v == "" {
		return nil
	}
	return &v
}

// PerformedProcedure é uma linha do que foi feito na consulta. PlanItemID só
// existe nas linhas geradas pelo registro de sessão do plano.
type PerformedProcedure struct {
	ID            uuid.UUID
	ProcedureID   uuid.UUID
	ProcedureName string
	PlanItemID    *uuid.UUID
	Quantity      float64
	CreatedBy     uuid.UUID
	CreatedAt     time.Time
}

// ProcedureEntry é o que o cliente lança à mão.
type ProcedureEntry struct {
	ProcedureID uuid.UUID
	Quantity    float64
}

// maxProcedureQuantity é o maior valor de numeric(10,2) que a API aceita.
const maxProcedureQuantity = 99999999.99

// ErrProceduresLocked: consulta concluída, cancelada ou com falta não muda mais.
var ErrProceduresLocked = httpx.Conflict("Não é possível alterar os procedimentos de uma consulta concluída ou encerrada")

// quantityError confere a quantidade lançada: maior que zero, com no máximo
// duas casas decimais. Devolve a mensagem do campo, ou "".
func quantityError(q float64) string {
	switch {
	case q <= 0:
		return "Deve ser maior que zero"
	case q > maxProcedureQuantity:
		return "Valor muito alto"
	case math.Abs(q*100-math.Round(q*100)) > 1e-6:
		return "No máximo duas casas decimais"
	}
	return ""
}
