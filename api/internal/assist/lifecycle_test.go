package assist

import (
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"

	"github.com/jardelkuhnen/odontoluna/api/internal/selfschedule"
)

func TestSessionAliveBoundaries(t *testing.T) {
	t.Parallel()
	created := time.Date(2030, 1, 2, 12, 0, 0, 0, time.UTC)
	expires := created.Add(sessionIdleTTL)
	assert.True(t, sessionAlive(expires.Add(-time.Nanosecond), created, expires))
	assert.False(t, sessionAlive(expires, created, expires))
	assert.False(t, sessionAlive(expires.Add(time.Nanosecond), created, expires))

	abs := created.Add(sessionMaxLifetime)
	later := abs.Add(time.Minute)
	assert.True(t, sessionAlive(abs.Add(-time.Nanosecond), created, later))
	assert.False(t, sessionAlive(abs, created, later))
}

func TestSessionExpiryPicksTheSoonerBound(t *testing.T) {
	t.Parallel()
	created := time.Date(2030, 1, 2, 12, 0, 0, 0, time.UTC)
	assert.Equal(t, created.Add(sessionIdleTTL), sessionExpiry(created, created))

	almost := created.Add(sessionMaxLifetime - sessionIdleTTL + time.Nanosecond)
	assert.Equal(t, created.Add(sessionMaxLifetime), sessionExpiry(almost, created))

	exact := created.Add(sessionMaxLifetime - sessionIdleTTL)
	assert.Equal(t, created.Add(sessionMaxLifetime), sessionExpiry(exact, created))
}

func TestMessageFingerprintDoesNotKeepTheText(t *testing.T) {
	t.Parallel()
	got := messageFingerprint("sim")
	assert.Equal(t, "507a9a8be3d145a86daa9644b28bf42a8dc0720d8baeabdf0406c393692bf082", got)
	assert.NotContains(t, got, "sim")
	assert.NotEqual(t, got, messageFingerprint("SIM"))
	assert.Equal(t, "bc5e446ac5061fef505aba29a431b34dac819a191ff6d5458a839ac7c86fda68", messageFingerprint("SIM"))
}

func TestCallMemoryBounds(t *testing.T) {
	t.Parallel()
	assert.True(t, callIDAllowed("a"))
	assert.True(t, callIDAllowed(strings.Repeat("x", maxCallIDBytes)))
	assert.False(t, callIDAllowed(""))
	assert.False(t, callIDAllowed(strings.Repeat("x", maxCallIDBytes+1)))
	assert.True(t, canRememberCall(maxRememberedCalls-1))
	assert.False(t, canRememberCall(maxRememberedCalls))
	assert.False(t, canRememberCall(maxRememberedCalls+1))
}

func TestPendingOpenBoundary(t *testing.T) {
	t.Parallel()
	exp := time.Date(2030, 3, 1, 10, 0, 0, 0, time.UTC)
	assert.True(t, pendingOpen(true, exp, exp.Add(-time.Nanosecond)))
	assert.False(t, pendingOpen(true, exp, exp))
	assert.False(t, pendingOpen(false, exp, exp.Add(-time.Hour)))
}

func TestShouldReplaySkipsNameAnswer(t *testing.T) {
	t.Parallel()
	fp := messageFingerprint("Maria Silva")
	_, ok := shouldReplay(true, fp, msgNeedName, OutcomeReply, "Maria Silva")
	assert.False(t, ok)
	got, ok := shouldReplay(false, fp, "Consulta agendada.", OutcomeReply, "Maria Silva")
	assert.True(t, ok)
	assert.Equal(t, "Consulta agendada.", got.Text)
	_, ok = shouldReplay(false, fp, "Consulta agendada.", OutcomeReply, "outro")
	assert.False(t, ok)
}

func TestReplayReply(t *testing.T) {
	t.Parallel()
	fp := messageFingerprint("sim")
	_, ok := replayReply("", "oi", OutcomeReply, "sim")
	assert.False(t, ok)
	_, ok = replayReply(fp, "", OutcomeReply, "sim")
	assert.False(t, ok)
	_, ok = replayReply(fp, "pronto", OutcomeReply, "não")
	assert.False(t, ok)
	got, ok := replayReply(fp, "Consulta agendada.", OutcomeReply, "sim")
	assert.True(t, ok)
	assert.Equal(t, "Consulta agendada.", got.Text)
	assert.Equal(t, OutcomeReply, got.Outcome)
	got, ok = replayReply(fp, msgHandoff, OutcomeHandoff, "sim")
	assert.True(t, ok)
	assert.Equal(t, OutcomeHandoff, got.Outcome)
	got, ok = replayReply(fp, "x", "estranho", "sim")
	assert.True(t, ok)
	assert.Equal(t, OutcomeReply, got.Outcome)
}

func TestRememberedResultHidesTheOldPayload(t *testing.T) {
	t.Parallel()
	ok := rememberedResult("call-1", false)
	assert.Equal(t, "call-1", ok.CallID)
	assert.False(t, ok.IsError)
	assert.Equal(t, `{"status":"already_handled"}`, ok.Content)
	assert.NotContains(t, ok.Content, "NOTA")
	bad := rememberedResult("call-2", true)
	assert.True(t, bad.IsError)
	assert.Contains(t, bad.Content, "already_handled")
	assert.NotContains(t, bad.Content, "NOTA")
}

func TestStoredOutcome(t *testing.T) {
	t.Parallel()
	assert.Equal(t, OutcomeHandoff, storedOutcome(OutcomeHandoff))
	assert.Equal(t, OutcomeReply, storedOutcome(OutcomeReply))
	assert.Equal(t, OutcomeReply, storedOutcome(""))
	assert.Equal(t, OutcomeReply, storedOutcome("outro"))
}

func TestDurableProposalDropsClinicalFields(t *testing.T) {
	t.Parallel()
	id := uuid.MustParse("aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa")
	appt := uuid.MustParse("bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb")
	start := time.Date(2030, 4, 1, 15, 0, 0, 0, time.UTC)
	src := &selfschedule.Proposal{
		ConfirmationID: id,
		Operation:      selfschedule.OpReschedule,
		ExpiresAt:      start,
		StartsAt:       start,
		Summary:        strings.Repeat("á", maxSummaryRunes+5),
		DentistName:    "Dra. Segredo",
		Appointment: &selfschedule.AppointmentView{
			ID: appt, DentistName: "Dra. Segredo", Status: "in_treatment",
		},
	}
	got := durableProposal(src)
	assert.Equal(t, id, got.ConfirmationID)
	assert.Equal(t, appt, got.Appointment.ID)
	assert.Empty(t, got.Appointment.DentistName)
	assert.Empty(t, got.DentistName)
	assert.Equal(t, maxSummaryRunes, len([]rune(got.Summary)))
	assert.NotContains(t, got.Summary, "Segredo")
	assert.Nil(t, durableProposal(nil))

	bare := durableProposal(&selfschedule.Proposal{Operation: selfschedule.OpSchedule})
	assert.Nil(t, bare.Appointment)
}
