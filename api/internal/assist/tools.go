package assist

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"time"

	"github.com/google/uuid"

	"github.com/jardelkuhnen/odontoluna/api/internal/ai"
	"github.com/jardelkuhnen/odontoluna/api/internal/appointments"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/httpx"
	"github.com/jardelkuhnen/odontoluna/api/internal/selfschedule"
)

const (
	toolListSlots         = "list_slots"
	toolNextAppointment   = "next_appointment"
	toolProposeSchedule   = "propose_schedule"
	toolProposeCancel     = "propose_cancel"
	toolProposeReschedule = "propose_reschedule"
)

// errInvalidArgs é só interno: o modelo recebe a frase fixa, nunca o valor
// que ele mandou (pode ser texto clínico colado no argumento).
var errInvalidArgs = errors.New("invalid arguments")

func toolDefinitions() []ai.ToolDefinition {
	return []ai.ToolDefinition{
		{
			Name:        toolListSlots,
			Description: "Lista horários livres para uma consulta nova ou para remarcar a consulta informada. Não confirma nada.",
			Schema: json.RawMessage(`{
				"type": "object",
				"additionalProperties": false,
				"properties": {
					"from_date": {"type": "string", "description": "Data inicial no formato AAAA-MM-DD"},
					"days": {"type": "integer", "minimum": 1, "maximum": 14},
					"appointment_id": {"type": "string", "description": "Consulta do próprio paciente, só para remarcar"}
				}
			}`),
		},
		{
			Name:        toolNextAppointment,
			Description: "Mostra a próxima consulta do paciente já identificado: horário, dentista e se ainda pode ser alterada. Não confirma nada.",
			Schema:      json.RawMessage(`{"type":"object","additionalProperties":false,"properties":{}}`),
		},
		{
			Name:        toolProposeSchedule,
			Description: "Prepara uma consulta nova num horário livre. Não grava na agenda; o paciente confirma depois, fora desta função.",
			Schema: json.RawMessage(`{
				"type": "object",
				"additionalProperties": false,
				"required": ["starts_at"],
				"properties": {
					"starts_at": {"type": "string", "description": "Início em RFC3339"}
				}
			}`),
		},
		{
			Name:        toolProposeCancel,
			Description: "Prepara o cancelamento de uma consulta do paciente. Não cancela; o paciente confirma depois, fora desta função.",
			Schema: json.RawMessage(`{
				"type": "object",
				"additionalProperties": false,
				"required": ["appointment_id"],
				"properties": {
					"appointment_id": {"type": "string"}
				}
			}`),
		},
		{
			Name:        toolProposeReschedule,
			Description: "Prepara a remarcação de uma consulta do paciente para outro horário livre. Não grava; o paciente confirma depois, fora desta função.",
			Schema: json.RawMessage(`{
				"type": "object",
				"additionalProperties": false,
				"required": ["appointment_id", "starts_at"],
				"properties": {
					"appointment_id": {"type": "string"},
					"starts_at": {"type": "string", "description": "Novo início em RFC3339"}
				}
			}`),
		},
	}
}

func allowedTool(name string) bool {
	switch name {
	case toolListSlots, toolNextAppointment, toolProposeSchedule, toolProposeCancel, toolProposeReschedule:
		return true
	default:
		return false
	}
}

type callArgs struct {
	name        string
	from        *time.Time
	days        *int
	appointment *uuid.UUID
	starts      *time.Time
}

func decodeCall(name string, raw json.RawMessage) (callArgs, error) {
	if len(raw) > maxArgumentBytes {
		return callArgs{}, errInvalidArgs
	}
	out := callArgs{name: name}
	switch name {
	case toolListSlots:
		var body struct {
			FromDate      *string `json:"from_date"`
			Days          *int    `json:"days"`
			AppointmentID *string `json:"appointment_id"`
		}
		if err := decodeObject(raw, &body); err != nil {
			return callArgs{}, err
		}
		if body.FromDate != nil {
			t, err := time.Parse("2006-01-02", *body.FromDate)
			if err != nil {
				return callArgs{}, errInvalidArgs
			}
			out.from = &t
		}
		if body.Days != nil && (*body.Days < 1 || *body.Days > selfschedule.MaxSlotDays) {
			return callArgs{}, errInvalidArgs
		}
		out.days = body.Days
		id, err := optionalUUID(body.AppointmentID)
		if err != nil {
			return callArgs{}, err
		}
		out.appointment = id
	case toolNextAppointment:
		var body struct{}
		if err := decodeObject(raw, &body); err != nil {
			return callArgs{}, err
		}
	case toolProposeSchedule:
		var body struct {
			StartsAt string `json:"starts_at"`
		}
		if err := decodeObject(raw, &body); err != nil {
			return callArgs{}, err
		}
		t, err := parseInstant(body.StartsAt)
		if err != nil {
			return callArgs{}, err
		}
		out.starts = &t
	case toolProposeCancel:
		var body struct {
			AppointmentID string `json:"appointment_id"`
		}
		if err := decodeObject(raw, &body); err != nil {
			return callArgs{}, err
		}
		id, err := requiredUUID(body.AppointmentID)
		if err != nil {
			return callArgs{}, err
		}
		out.appointment = &id
	case toolProposeReschedule:
		var body struct {
			AppointmentID string `json:"appointment_id"`
			StartsAt      string `json:"starts_at"`
		}
		if err := decodeObject(raw, &body); err != nil {
			return callArgs{}, err
		}
		id, err := requiredUUID(body.AppointmentID)
		if err != nil {
			return callArgs{}, err
		}
		t, err := parseInstant(body.StartsAt)
		if err != nil {
			return callArgs{}, err
		}
		out.appointment = &id
		out.starts = &t
	default:
		return callArgs{}, errInvalidArgs
	}
	return out, nil
}

func decodeObject(raw json.RawMessage, dest any) error {
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 {
		raw = []byte(`{}`)
	}
	if raw[0] != '{' {
		return errInvalidArgs
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dest); err != nil {
		return errInvalidArgs
	}
	var extra any
	if err := dec.Decode(&extra); !errors.Is(err, io.EOF) {
		return errInvalidArgs
	}
	return nil
}

func parseInstant(s string) (time.Time, error) {
	t, err := time.Parse(time.RFC3339Nano, s)
	if err != nil || t.IsZero() {
		return time.Time{}, errInvalidArgs
	}
	return t, nil
}

func optionalUUID(s *string) (*uuid.UUID, error) {
	if s == nil {
		return nil, nil
	}
	id, err := requiredUUID(*s)
	if err != nil {
		return nil, err
	}
	return &id, nil
}

func requiredUUID(s string) (uuid.UUID, error) {
	id, err := uuid.Parse(s)
	if err != nil || id == uuid.Nil {
		return uuid.Nil, errInvalidArgs
	}
	return id, nil
}

// reusable diz se a proposta pendente já é exatamente esta operação, para
// uma segunda chamada igual não criar outra confirmação.
func reusable(p *selfschedule.Proposal, now time.Time, args callArgs) bool {
	if p == nil || !now.Before(p.ExpiresAt) {
		return false
	}
	switch args.name {
	case toolProposeSchedule:
		return p.Operation == selfschedule.OpSchedule && args.starts != nil && p.StartsAt.Equal(*args.starts)
	case toolProposeCancel:
		return p.Operation == selfschedule.OpCancel && p.Appointment != nil && args.appointment != nil && p.Appointment.ID == *args.appointment
	case toolProposeReschedule:
		return p.Operation == selfschedule.OpReschedule && p.Appointment != nil && args.appointment != nil &&
			p.Appointment.ID == *args.appointment && args.starts != nil && p.StartsAt.Equal(*args.starts)
	default:
		return false
	}
}

func toolOK(id, content string) ai.ToolResult {
	return ai.ToolResult{CallID: id, Content: content}
}

func toolErr(id, code, message string) ai.ToolResult {
	return ai.ToolResult{CallID: id, Content: mustJSON(errorBody{Error: code, Message: message}), IsError: true}
}

type errorBody struct {
	Error   string `json:"error"`
	Message string `json:"message"`
}

type appointmentBody struct {
	ID          string `json:"id"`
	StartsAt    string `json:"starts_at"`
	EndsAt      string `json:"ends_at"`
	DentistName string `json:"dentist_name"`
	Status      string `json:"status"`
	CanChange   bool   `json:"can_change"`
}

type slotBody struct {
	StartsAt string `json:"starts_at"`
	EndsAt   string `json:"ends_at"`
}

type slotsBody struct {
	Slots []slotBody `json:"slots"`
}

type proposalBody struct {
	Status      string `json:"status"`
	Operation   string `json:"operation"`
	Summary     string `json:"summary"`
	ExpiresAt   string `json:"expires_at"`
	StartsAt    string `json:"starts_at,omitempty"`
	EndsAt      string `json:"ends_at,omitempty"`
	DentistName string `json:"dentist_name,omitempty"`
}

func encodeAppointment(v selfschedule.AppointmentView) string {
	return mustJSON(appointmentBody{
		ID: v.ID.String(), StartsAt: v.StartsAt.UTC().Format(time.RFC3339), EndsAt: v.EndsAt.UTC().Format(time.RFC3339),
		DentistName: v.DentistName, Status: string(v.Status), CanChange: v.CanChange,
	})
}

func encodeSlots(slots []selfschedule.Slot) string {
	body := slotsBody{Slots: make([]slotBody, 0, len(slots))}
	for _, s := range slots {
		body.Slots = append(body.Slots, slotBody{
			StartsAt: s.StartsAt.UTC().Format(time.RFC3339),
			EndsAt:   s.EndsAt.UTC().Format(time.RFC3339),
		})
	}
	return mustJSON(body)
}

func encodeProposal(p selfschedule.Proposal) string {
	body := proposalBody{
		Status: "pending_confirmation", Operation: string(p.Operation), Summary: p.Summary,
		ExpiresAt: p.ExpiresAt.UTC().Format(time.RFC3339), DentistName: p.DentistName,
	}
	if !p.StartsAt.IsZero() {
		body.StartsAt = p.StartsAt.UTC().Format(time.RFC3339)
		body.EndsAt = p.EndsAt.UTC().Format(time.RFC3339)
	}
	return mustJSON(body)
}

func encodeNone() string {
	return `{"status":"none"}`
}

func mustJSON(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		return `{"error":"failed","message":"Não foi possível concluir"}`
	}
	return string(b)
}

// classify traduz um erro do autoatendimento para um código fixo. Mensagem
// de erro desconhecida não é repassada: pode carregar detalhe interno.
func classify(err error) (code, message string) {
	switch {
	case errors.Is(err, selfschedule.ErrSlotUnavailable):
		return "slot_unavailable", "Horário indisponível"
	case errors.Is(err, selfschedule.ErrPatientBusy):
		return "patient_busy", "O paciente já tem uma consulta neste horário"
	case errors.Is(err, selfschedule.ErrSameSlot):
		return "same_slot", "Escolha um horário diferente do atual"
	case errors.Is(err, selfschedule.ErrNotChangeable):
		return "not_changeable", "Esta consulta não pode ser alterada pelo atendimento automático"
	case errors.Is(err, selfschedule.ErrTooLate):
		return "too_late", "O prazo para alterar esta consulta já passou"
	case errors.Is(err, selfschedule.ErrChangedMeanwhile):
		return "changed", "A consulta foi alterada por outra pessoa"
	case errors.Is(err, selfschedule.ErrNoUpcoming):
		return "no_upcoming", "Nenhuma consulta futura"
	case errors.Is(err, selfschedule.ErrConfirmationNotFound):
		return "not_found", "Confirmação não encontrada"
	case errors.Is(err, selfschedule.ErrConfirmationExpired):
		return "expired", "A confirmação expirou"
	case errors.Is(err, selfschedule.ErrConfirmationUsed):
		return "used", "A confirmação já foi usada"
	case errors.Is(err, appointments.ErrAppointmentNotFound):
		return "not_found", "Consulta não encontrada"
	default:
		var ve *httpx.Error
		if errors.As(err, &ve) && ve.Code == "validation_error" {
			return "validation_error", "Dados inválidos"
		}
		return "failed", "Não foi possível concluir"
	}
}

func confirmFailureText(err error) string {
	switch {
	case errors.Is(err, selfschedule.ErrConfirmationExpired):
		return msgExpired
	case errors.Is(err, selfschedule.ErrConfirmationUsed):
		return "Essa confirmação já foi usada. Nada foi alterado de novo."
	case errors.Is(err, selfschedule.ErrTooLate):
		return "O prazo para alterar essa consulta já passou. Nada foi alterado."
	case errors.Is(err, selfschedule.ErrSlotUnavailable), errors.Is(err, selfschedule.ErrPatientBusy):
		return "Esse horário não está mais livre. Nada foi alterado."
	case errors.Is(err, selfschedule.ErrChangedMeanwhile), errors.Is(err, selfschedule.ErrNotChangeable):
		return "Essa consulta não pode mais ser alterada por aqui. Nada foi alterado."
	case errors.Is(err, selfschedule.ErrConfirmationNotFound), errors.Is(err, appointments.ErrAppointmentNotFound):
		return "Não encontrei essa confirmação. Nada foi alterado."
	default:
		return "Não foi possível concluir a confirmação. Nada foi alterado."
	}
}

func toolCallsWellFormed(calls []ai.ToolCall) bool {
	seen := make(map[string]bool, len(calls))
	for _, c := range calls {
		if c.ID == "" || seen[c.ID] {
			return false
		}
		seen[c.ID] = true
	}
	return true
}
