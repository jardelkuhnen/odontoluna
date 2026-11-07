package assist

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jardelkuhnen/odontoluna/api/internal/ai"
	"github.com/jardelkuhnen/odontoluna/api/internal/appointments"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/httpx"
	"github.com/jardelkuhnen/odontoluna/api/internal/selfschedule"
)

func TestToolDefinitionsAreTheAllowlist(t *testing.T) {
	t.Parallel()
	defs := toolDefinitions()
	names := map[string]bool{}
	for _, d := range defs {
		assert.False(t, names[d.Name], d.Name)
		names[d.Name] = true
		assert.NotEmpty(t, d.Description)
		assert.True(t, allowedTool(d.Name), d.Name)
		var schema map[string]any
		require.NoError(t, json.Unmarshal(d.Schema, &schema))
		assert.Equal(t, "object", schema["type"])
	}
	assert.Equal(t, map[string]bool{
		toolListSlots: true, toolNextAppointment: true, toolProposeSchedule: true,
		toolProposeCancel: true, toolProposeReschedule: true,
	}, names)
	for _, blocked := range []string{"confirm", "Confirm", "propose_confirm", "", "get_patient"} {
		assert.False(t, allowedTool(blocked), blocked)
	}
}

func TestDecodeCall(t *testing.T) {
	t.Parallel()
	id := "22222222-2222-2222-2222-222222222222"
	ok := []struct {
		name string
		raw  string
	}{
		{toolNextAppointment, ""},
		{toolNextAppointment, "{}"},
		{toolListSlots, `{"days":1}`},
		{toolListSlots, `{"days":14,"from_date":"2030-03-08"}`},
		{toolListSlots, `{"appointment_id":"` + id + `"}`},
		{toolProposeSchedule, `{"starts_at":"2030-03-08T14:30:00Z"}`},
		{toolProposeSchedule, `{"starts_at":"2030-03-08T14:30:00.5Z"}`},
		{toolProposeCancel, `{"appointment_id":"` + id + `"}`},
		{toolProposeReschedule, `{"appointment_id":"` + id + `","starts_at":"2030-03-08T15:00:00-03:00"}`},
	}
	for _, tc := range ok {
		args, err := decodeCall(tc.name, []byte(tc.raw))
		assert.NoError(t, err, "%s %s", tc.name, tc.raw)
		assert.Equal(t, tc.name, args.name)
	}

	bad := []struct {
		name string
		raw  string
	}{
		{toolNextAppointment, `{"patient_id":"` + id + `"}`},
		{toolNextAppointment, `{"clinic_id":"` + id + `"}`},
		{toolListSlots, `{"days":0}`},
		{toolListSlots, `{"days":15}`},
		{toolListSlots, `{"days":"7"}`},
		{toolListSlots, `{"from_date":"08/03/2030"}`},
		{toolListSlots, `{"appointment_id":"00000000-0000-0000-0000-000000000000"}`},
		{toolListSlots, `[]`},
		{toolListSlots, `null`},
		{toolListSlots, `{}{}`},
		{toolProposeSchedule, `{}`},
		{toolProposeSchedule, `{"starts_at":"amanha"}`},
		{toolProposeSchedule, `{"starts_at":"2030-03-08T14:30:00"}`},
		{toolProposeSchedule, `{"starts_at":"2030-03-08T14:30:00Z","confirmation_id":"` + id + `"}`},
		{toolProposeCancel, `{"appointment_id":"nao-e-uuid"}`},
		{toolProposeReschedule, `{"appointment_id":"` + id + `"}`},
		{"confirm", `{}`},
	}
	for _, tc := range bad {
		_, err := decodeCall(tc.name, []byte(tc.raw))
		assert.ErrorIs(t, err, errInvalidArgs, "%s %s", tc.name, tc.raw)
	}

	big := append([]byte(`{"days":1`), bytesRepeat(maxArgumentBytes)...)
	_, err := decodeCall(toolListSlots, big)
	assert.ErrorIs(t, err, errInvalidArgs)
	spaces := bytesRepeat(maxArgumentBytes)
	_, err = decodeCall(toolNextAppointment, spaces)
	assert.NoError(t, err)
	_, err = decodeCall(toolNextAppointment, append(spaces, ' '))
	assert.ErrorIs(t, err, errInvalidArgs)
}

func bytesRepeat(n int) []byte {
	return []byte(strings.Repeat(" ", n))
}

func TestReusable(t *testing.T) {
	t.Parallel()
	start := time.Date(2030, 3, 8, 17, 30, 0, 0, time.UTC)
	appt := uuid.MustParse("33333333-3333-3333-3333-333333333333")
	sched := &selfschedule.Proposal{Operation: selfschedule.OpSchedule, ExpiresAt: start.Add(time.Hour), StartsAt: start}
	cancel := &selfschedule.Proposal{
		Operation: selfschedule.OpCancel, ExpiresAt: start.Add(time.Hour),
		Appointment: &selfschedule.AppointmentView{ID: appt},
	}
	move := &selfschedule.Proposal{
		Operation: selfschedule.OpReschedule, ExpiresAt: start.Add(time.Hour), StartsAt: start,
		Appointment: &selfschedule.AppointmentView{ID: appt},
	}
	now := start
	assert.True(t, reusable(sched, now, callArgs{name: toolProposeSchedule, starts: &start}))
	later := start.Add(time.Second)
	assert.False(t, reusable(sched, now, callArgs{name: toolProposeSchedule, starts: &later}))
	assert.False(t, reusable(sched, sched.ExpiresAt, callArgs{name: toolProposeSchedule, starts: &start}))
	assert.False(t, reusable(nil, now, callArgs{name: toolProposeSchedule, starts: &start}))
	assert.True(t, reusable(cancel, now, callArgs{name: toolProposeCancel, appointment: &appt}))
	other := uuid.MustParse("44444444-4444-4444-4444-444444444444")
	assert.False(t, reusable(cancel, now, callArgs{name: toolProposeCancel, appointment: &other}))
	assert.True(t, reusable(move, now, callArgs{name: toolProposeReschedule, appointment: &appt, starts: &start}))
	assert.False(t, reusable(move, now, callArgs{name: toolProposeReschedule, appointment: &appt, starts: &later}))
	assert.False(t, reusable(sched, now, callArgs{name: toolProposeCancel, appointment: &appt}))
	assert.False(t, reusable(sched, now, callArgs{name: toolListSlots}))
}

func TestEncodedResultsStayOnTheAllowlist(t *testing.T) {
	t.Parallel()
	secret := "MOTIVO_CLINICO_SIGILOSO"
	confirmID := uuid.MustParse("55555555-5555-5555-5555-555555555555")
	appt := uuid.MustParse("66666666-6666-6666-6666-666666666666")
	start := time.Date(2030, 3, 8, 17, 30, 0, 0, time.UTC)
	view := selfschedule.AppointmentView{
		ID: appt, StartsAt: start, EndsAt: start.Add(30 * time.Minute),
		DentistName: "Dra. Ficção", Status: appointments.StatusScheduled, CanChange: true,
	}
	prop := selfschedule.Proposal{
		ConfirmationID: confirmID, Operation: selfschedule.OpCancel, ExpiresAt: start,
		Summary:     "Cancelar a consulta com Dra. Ficção de sexta-feira, 08/03/2030 às 14:30.",
		Appointment: &view, DentistName: view.DentistName,
	}
	for _, raw := range []string{encodeAppointment(view), encodeSlots([]selfschedule.Slot{{StartsAt: start, EndsAt: start.Add(30 * time.Minute)}}), encodeProposal(prop), encodeNone(), toolErr("c", "not_allowed", "Função não permitida").Content} {
		assert.NotContains(t, raw, secret)
		assert.NotContains(t, raw, confirmID.String())
		assert.NotContains(t, raw, "room")
		assert.NotContains(t, raw, "notes")
		assert.NotContains(t, raw, "reason")
		assert.NotContains(t, raw, "procedure")
		assert.NotContains(t, raw, "document")
		assert.NotContains(t, raw, "cpf")
		var obj map[string]any
		require.NoError(t, json.Unmarshal([]byte(raw), &obj))
	}
	assert.Contains(t, encodeAppointment(view), appt.String())
	assert.NotContains(t, encodeProposal(prop), appt.String())
}

func TestClassifyHidesUnknownText(t *testing.T) {
	t.Parallel()
	secret := "NOTA_CLINICA_SIGILOSA"
	cases := []struct {
		err  error
		code string
		msg  string
	}{
		{selfschedule.ErrSlotUnavailable, "slot_unavailable", "Horário indisponível"},
		{selfschedule.ErrPatientBusy, "patient_busy", "O paciente já tem uma consulta neste horário"},
		{selfschedule.ErrSameSlot, "same_slot", "Escolha um horário diferente do atual"},
		{selfschedule.ErrNotChangeable, "not_changeable", "Esta consulta não pode ser alterada pelo atendimento automático"},
		{selfschedule.ErrTooLate, "too_late", "O prazo para alterar esta consulta já passou"},
		{selfschedule.ErrChangedMeanwhile, "changed", "A consulta foi alterada por outra pessoa"},
		{selfschedule.ErrNoUpcoming, "no_upcoming", "Nenhuma consulta futura"},
		{selfschedule.ErrConfirmationNotFound, "not_found", "Confirmação não encontrada"},
		{selfschedule.ErrConfirmationExpired, "expired", "A confirmação expirou"},
		{selfschedule.ErrConfirmationUsed, "used", "A confirmação já foi usada"},
		{appointments.ErrAppointmentNotFound, "not_found", "Consulta não encontrada"},
		{httpx.ValidationError(map[string]string{"reason": secret}), "validation_error", "Dados inválidos"},
		{httpx.NotFound(secret), "failed", "Não foi possível concluir"},
		{errors.New(secret), "failed", "Não foi possível concluir"},
	}
	for _, tc := range cases {
		code, msg := classify(tc.err)
		assert.Equal(t, tc.code, code, tc.err)
		assert.Equal(t, tc.msg, msg, tc.err)
		assert.NotContains(t, msg, secret)
	}

	assert.Equal(t, msgExpired, confirmFailureText(selfschedule.ErrConfirmationExpired))
	assert.Contains(t, confirmFailureText(selfschedule.ErrConfirmationUsed), "já foi usada")
	assert.Contains(t, confirmFailureText(selfschedule.ErrTooLate), "prazo")
	assert.Contains(t, confirmFailureText(selfschedule.ErrSlotUnavailable), "não está mais livre")
	assert.Contains(t, confirmFailureText(selfschedule.ErrPatientBusy), "não está mais livre")
	assert.Contains(t, confirmFailureText(selfschedule.ErrChangedMeanwhile), "não pode mais ser alterada")
	assert.Contains(t, confirmFailureText(selfschedule.ErrNotChangeable), "não pode mais ser alterada")
	assert.Contains(t, confirmFailureText(selfschedule.ErrConfirmationNotFound), "Não encontrei")
	assert.Contains(t, confirmFailureText(appointments.ErrAppointmentNotFound), "Não encontrei")
	generic := confirmFailureText(errors.New(secret))
	assert.NotContains(t, generic, secret)
	assert.Contains(t, generic, "Nada foi alterado")
}

func TestToolCallsWellFormed(t *testing.T) {
	t.Parallel()
	call := func(ids ...string) []ai.ToolCall {
		out := make([]ai.ToolCall, len(ids))
		for i, id := range ids {
			out[i] = ai.ToolCall{ID: id, Name: toolListSlots}
		}
		return out
	}
	assert.True(t, toolCallsWellFormed(call("a", "b")))
	assert.False(t, toolCallsWellFormed(call("", "b")))
	assert.False(t, toolCallsWellFormed(call("a", "a")))
	assert.True(t, toolCallsWellFormed(nil))
}
