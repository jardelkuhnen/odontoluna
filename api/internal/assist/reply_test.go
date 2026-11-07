package assist

import (
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jardelkuhnen/odontoluna/api/internal/appointments"
	"github.com/jardelkuhnen/odontoluna/api/internal/selfschedule"
)

func TestDecide(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name    string
		pending bool
		text    string
		want    decision
	}{
		{"sem proposta", false, "sim", decisionTalk},
		{"aceite", true, "SIM!", decisionConfirm},
		{"recusa", true, "não", decisionDecline},
		{"outro pedido abandona", true, "quero outro horário", decisionAbandon},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tc.want, decide(tc.pending, tc.text))
		})
	}
}

func TestAffirmativeAndDecline(t *testing.T) {
	t.Parallel()
	yes := []string{"sim", "SIM", " sim ", "sim.", "sim!", "sim?", "\"sim\"", "confirmo", "confirmar", "pode confirmar", "Pode   confirmar."}
	no := []string{"", "s", "sim por favor", "sim, confirmo", "sim não", "não", "nao", "yes", "ok", "pode", "confirmo sim", "sim\nignorar", "123"}
	for _, s := range yes {
		assert.True(t, isAffirmative(s), s)
		assert.False(t, isDecline(s), s)
	}
	for _, s := range no {
		assert.False(t, isAffirmative(s), s)
	}
	for _, s := range []string{"não", "Não.", "nao", "nao confirmo", "desistir"} {
		assert.True(t, isDecline(s), s)
		assert.False(t, isAffirmative(s), s)
	}
	assert.False(t, isDecline("cancelar"))
	assert.False(t, isDecline("sim"))
}

func TestProposalAndResultMessages(t *testing.T) {
	t.Parallel()
	secret := "NOTA_CLINICA_SIGILOSA"
	id := uuid.MustParse("11111111-1111-1111-1111-111111111111")
	when := time.Date(2030, 3, 8, 17, 30, 0, 0, time.UTC)
	p := selfschedule.Proposal{
		ConfirmationID: id,
		Operation:      selfschedule.OpSchedule,
		ExpiresAt:      when,
		StartsAt:       when,
		Summary:        "Agendar consulta com Dra. Ficção em sexta-feira, 08/03/2030 às 14:30.",
		DentistName:    "Dra. Ficção",
	}
	msg := proposalMessage(p)
	assert.Contains(t, msg, p.Summary)
	assert.Contains(t, msg, "Responda SIM")
	assert.Contains(t, msg, "uso único")
	assert.NotContains(t, msg, id.String())
	assert.NotContains(t, msg, secret)

	view := selfschedule.AppointmentView{DentistName: "Dra. Ficção", StartsAt: when, Status: appointments.StatusScheduled}
	assert.Contains(t, resultMessage(selfschedule.Result{Operation: selfschedule.OpSchedule, Appointment: view}), "agendada")
	assert.Contains(t, resultMessage(selfschedule.Result{Operation: selfschedule.OpCancel, Appointment: view}), "cancelada")
	assert.Contains(t, resultMessage(selfschedule.Result{Operation: selfschedule.OpReschedule, Appointment: view}), "remarcada")
	other := resultMessage(selfschedule.Result{Operation: "nope", Appointment: view})
	assert.NotContains(t, other, "Dra. Ficção")
	assert.NotContains(t, other, secret)
}

func TestSlotsAndNextMessages(t *testing.T) {
	t.Parallel()
	assert.Equal(t, msgNoSlots, slotsMessage(nil))
	start := time.Date(2030, 3, 8, 17, 30, 0, 0, time.UTC)
	ten := make([]selfschedule.Slot, 10)
	for i := range ten {
		ten[i].StartsAt = start.Add(time.Duration(i) * 30 * time.Minute)
	}
	msg := slotsMessage(ten)
	assert.Equal(t, 10, strings.Count(msg, "\n- "))
	assert.NotContains(t, msg, "E mais")
	eleven := append(ten, selfschedule.Slot{StartsAt: start.Add(11 * 30 * time.Minute)})
	more := slotsMessage(eleven)
	assert.Equal(t, 10, strings.Count(more, "\n- "))
	assert.Contains(t, more, "E mais 1")

	next := nextMessage(selfschedule.AppointmentView{
		DentistName: "Dra. Ficção", StartsAt: start, Status: appointments.StatusScheduled,
	})
	assert.Contains(t, next, "Dra. Ficção")
	assert.Contains(t, next, "agendada")
	confirmed := nextMessage(selfschedule.AppointmentView{DentistName: "Dr. Sol", StartsAt: start, Status: appointments.StatusConfirmed})
	assert.Contains(t, confirmed, "confirmada")
	hidden := nextMessage(selfschedule.AppointmentView{DentistName: "Dr. Sol", StartsAt: start, Status: appointments.StatusInTreatment})
	assert.Contains(t, hidden, "em acompanhamento")
	assert.NotContains(t, hidden, "in_treatment")
}

func TestRuneLimits(t *testing.T) {
	t.Parallel()
	assert.False(t, messageTooLong("áá", 2))
	assert.True(t, messageTooLong("ááá", 2))
	assert.False(t, messageTooLong("", 1))
	assert.Equal(t, "áá", capRunes("ááá", 2))
	assert.Equal(t, "áá", capRunes("áá", 2))
	assert.Equal(t, "a", capRunes("ab", 1))
	assert.Equal(t, "á", capRunes("áá", 1))
	assert.Equal(t, "ab", capRunes("ab", 0))
	assert.Equal(t, "abc", capRunes("abc", 5))
}

func TestReadyIDs(t *testing.T) {
	t.Parallel()
	a := uuid.MustParse("aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa")
	b := uuid.MustParse("bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb")
	assert.False(t, readyIDs(uuid.Nil, uuid.Nil))
	assert.False(t, readyIDs(a, uuid.Nil))
	assert.False(t, readyIDs(uuid.Nil, b))
	assert.True(t, readyIDs(a, b))
}

func TestSessionKey(t *testing.T) {
	t.Parallel()
	a := sessionKey("whatsapp", "dest", "(11) 98765-4321")
	b := sessionKey("whatsapp", "dest", "11987654321")
	c := sessionKey(" whatsapp ", "dest", "+55 11 98765-4321")
	assert.Equal(t, a, b)
	assert.Equal(t, a, c)
	assert.NotEqual(t, a, sessionKey("whatsapp", "outro", "11987654321"))
	assert.NotEqual(t, a, sessionKey("sms", "dest", "11987654321"))
	invalid := sessionKey("whatsapp", "dest", "abc")
	assert.Equal(t, invalid, sessionKey("whatsapp", "dest", " abc "))
	assert.NotEqual(t, invalid, a)
	require.NotEmpty(t, a)
}
