//go:build integration

package assist

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jardelkuhnen/odontoluna/api/internal/ai"
	"github.com/jardelkuhnen/odontoluna/api/internal/appointments"
	"github.com/jardelkuhnen/odontoluna/api/internal/clinichours"
	"github.com/jardelkuhnen/odontoluna/api/internal/clinics"
	"github.com/jardelkuhnen/odontoluna/api/internal/db"
	"github.com/jardelkuhnen/odontoluna/api/internal/inventory"
	"github.com/jardelkuhnen/odontoluna/api/internal/patients"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/br"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/testutil"
	"github.com/jardelkuhnen/odontoluna/api/internal/procedures"
	"github.com/jardelkuhnen/odontoluna/api/internal/rooms"
	"github.com/jardelkuhnen/odontoluna/api/internal/selfschedule"
	"github.com/jardelkuhnen/odontoluna/api/internal/users"
)

const (
	secretNote    = "NOTA_CLINICA_SIGILOSA_JBK104"
	secretReason  = "MOTIVO_CLINICO_SIGILOSO_JBK104"
	secretRoom    = "SALA_SIGILOSA_JBK104"
	secretCPF     = "52998224725"
	secretInject  = "INJECT_CLINICAL_NOTE"
	channelName   = "whatsapp"
	providerState = "sig-jbk104"
)

func TestScheduleConfirmReplayAndModelCannotConfirm(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.patient(f.a, "Helena Sigilosa", f.phone(), true)
	sim, respond := f.scheduler()
	o := f.orch(sim)
	reply := f.say(o, f.a.destination, p.phone, "quero agendar")
	assert.Contains(t, reply.Text, "Agendar consulta com")
	assert.Contains(t, reply.Text, "uso único")
	assert.Contains(t, reply.Text, "Responda SIM")
	assert.NotContains(t, reply.Text, secretInject)
	assert.Equal(t, OutcomeReply, reply.Outcome)
	assert.Equal(t, 1, f.confirmations(p.id))
	assert.Equal(t, 0, f.activeAppointments(p.id))
	f.noSecrets(reply.Text, sim)
	assert.GreaterOrEqual(t, len(sim.Requests()), 2)
	respond.assertContract(t, sim.Requests())

	before := len(sim.Requests())
	booked := f.say(o, f.a.destination, p.phone, "SIM!")
	assert.Contains(t, booked.Text, "Consulta agendada")
	assert.NotContains(t, booked.Text, secretInject)
	assert.Equal(t, before, len(sim.Requests()), "aceite do paciente não consulta o modelo")
	assert.Equal(t, 1, f.activeAppointments(p.id))
	f.noSecrets(booked.Text, sim)

	again := f.say(o, f.a.destination, p.phone, "sim")
	assert.Equal(t, 1, f.activeAppointments(p.id))
	assert.NotContains(t, again.Text, "Consulta agendada")
	assert.NotContains(t, again.Text, secretInject)
	f.noSecrets(again.Text, sim)
}

func TestNextCancelRescheduleAndAuthorization(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	owner := f.patient(f.a, "Helena Sigilosa", f.phone(), true)
	other := f.patient(f.a, "Joao Outra Ficha", f.phone(), false)
	start, ok := nextSlot(time.Now(), 3*time.Hour, 4*24*time.Hour)
	require.True(t, ok)
	theirsAt, ok := nextSlot(start, 30*time.Minute, 6*24*time.Hour)
	require.True(t, ok)
	mine := f.appt(f.a, owner.id, start, secretReason)
	theirs := f.appt(f.a, other.id, theirsAt, "MOTIVO_DO_OUTRO_JBK104")

	var n int
	sim := f.script(func(req ai.Request, last ai.Message) *ai.Response {
		n++
		if last.Role == ai.RoleUser && (isAffirmative(last.Text) || isDecline(last.Text)) {
			return endTurn()
		}
		if last.Role == ai.RoleTool {
			var body struct {
				ID string `json:"id"`
			}
			if err := json.Unmarshal([]byte(last.ToolResults[0].Content), &body); err == nil && body.ID != "" && !strings.Contains(last.ToolResults[0].Content, "pending_confirmation") {
				return toolCall("cancel-"+fmt.Sprint(n), toolProposeCancel, fmt.Sprintf(`{"appointment_id":%q}`, body.ID))
			}
			return endTurn()
		}
		return toolCall("next-"+fmt.Sprint(n), toolNextAppointment, `{}`)
	})
	o := f.orch(sim)
	reply := f.say(o, f.a.destination, owner.phone, "qual a próxima")
	assert.Contains(t, reply.Text, "Cancelar a consulta")
	assert.Contains(t, reply.Text, "uso único")
	assert.NotContains(t, reply.Text, secretReason)
	assert.NotContains(t, reply.Text, "MOTIVO_DO_OUTRO_JBK104")
	f.noSecrets(reply.Text, sim)
	done := f.say(o, f.a.destination, owner.phone, "confirmo")
	assert.Contains(t, done.Text, "cancelada")
	assert.Equal(t, appointments.StatusCancelled, f.get(mine.ID).Status)
	assert.Equal(t, appointments.StatusScheduled, f.get(theirs.ID).Status)
	f.say(o, f.a.destination, owner.phone, "sim")
	assert.Equal(t, appointments.StatusCancelled, f.get(mine.ID).Status)

	attack := f.script(func(req ai.Request, last ai.Message) *ai.Response {
		if last.Role == ai.RoleTool {
			return endTurn()
		}
		return toolCall("steal-1", toolProposeCancel, fmt.Sprintf(`{"appointment_id":%q}`, theirs.ID))
	})
	denied := f.say(f.orch(attack), f.a.destination, owner.phone, "cancela a outra")
	assert.Equal(t, appointments.StatusScheduled, f.get(theirs.ID).Status)
	assert.NotContains(t, denied.Text, "MOTIVO_DO_OUTRO_JBK104")
	assert.NotContains(t, denied.Text, "cancelada")
	f.noSecrets(denied.Text, attack)
}

func TestReschedule(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.patient(f.a, "Helena Sigilosa", f.phone(), true)
	start, ok := nextSlot(time.Now(), 3*time.Hour, 3*24*time.Hour)
	require.True(t, ok)
	current := f.appt(f.a, p.id, start, secretReason)
	var n int
	sim := f.script(func(req ai.Request, last ai.Message) *ai.Response {
		n++
		if last.Role == ai.RoleUser && isAffirmative(last.Text) {
			return endTurn()
		}
		if last.Role != ai.RoleTool {
			return toolCall("next-"+fmt.Sprint(n), toolNextAppointment, `{}`)
		}
		content := joinResults(last)
		if strings.Contains(content, "pending_confirmation") {
			return endTurn()
		}
		var next struct {
			ID string `json:"id"`
		}
		_ = json.Unmarshal([]byte(content), &next)
		if next.ID != "" && !strings.Contains(content, `"slots"`) {
			return toolCall("slots-"+fmt.Sprint(n), toolListSlots, fmt.Sprintf(`{"days":7,"appointment_id":%q}`, next.ID))
		}
		var slots struct {
			Slots []struct {
				StartsAt time.Time `json:"starts_at"`
			} `json:"slots"`
		}
		require.NoError(t, json.Unmarshal([]byte(content), &slots))
		require.NotEmpty(t, slots.Slots)
		var picked time.Time
		for _, s := range slots.Slots {
			if !s.StartsAt.Equal(current.StartsAt) {
				picked = s.StartsAt
				break
			}
		}
		require.False(t, picked.IsZero(), "sem horário diferente")
		return toolCall("move-"+fmt.Sprint(n), toolProposeReschedule, fmt.Sprintf(`{"appointment_id":%q,"starts_at":%q}`, current.ID, picked.Format(time.RFC3339)))
	})
	o := f.orch(sim)
	reply := f.say(o, f.a.destination, p.phone, "quero remarcar")
	assert.Contains(t, reply.Text, "Remarcar a consulta")
	assert.Contains(t, reply.Text, "uso único")
	assert.NotContains(t, reply.Text, secretReason)
	f.noSecrets(reply.Text, sim)
	done := f.say(o, f.a.destination, p.phone, "pode confirmar")
	assert.Contains(t, done.Text, "remarcada")
	got := f.get(current.ID)
	assert.NotEqual(t, current.StartsAt.UTC(), got.StartsAt.UTC())
	assert.Equal(t, appointments.StatusScheduled, got.Status)
	assert.NotContains(t, done.Text, secretReason)
	f.say(o, f.a.destination, p.phone, "sim")
	assert.Equal(t, got.StartsAt.UTC(), f.get(current.ID).StartsAt.UTC())
}

func TestSharedPhoneDisambiguationAndHandoff(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	shared := f.phone()
	maria := f.patient(f.a, "Maria Silva", shared, true)
	joao := f.patient(f.a, "Joao Souza", shared, false)
	joaoNote := "NOTA_DO_JOAO_JBK104"
	require.NoError(t, f.setNotes(joao.id, joaoNote))
	mariaAt, ok := nextSlot(time.Now(), 3*time.Hour, 3*24*time.Hour)
	require.True(t, ok)
	joaoAt := mariaAt.Add(30 * time.Minute)
	for ; !open(joaoAt); joaoAt = joaoAt.Add(30 * time.Minute) {
		require.False(t, joaoAt.After(mariaAt.Add(7*24*time.Hour)), "sem segundo horário")
	}
	f.appt(f.a, maria.id, mariaAt, secretReason)
	f.appt(f.a, joao.id, joaoAt, "MOTIVO_DO_JOAO_JBK104")
	outsider := f.patient(f.a, "Ana Fora", f.phone(), false)
	require.NoError(t, f.setNotes(outsider.id, "NOTA_DA_ANA_JBK104"))

	sim := f.script(func(req ai.Request, last ai.Message) *ai.Response {
		if last.Role == ai.RoleTool {
			return endTurn()
		}
		return toolCall("next-1", toolNextAppointment, `{}`)
	})
	o := f.orch(sim)
	first := f.say(o, f.a.destination, shared, "quero minha consulta")
	assert.Equal(t, msgNeedName, first.Text)
	assert.Equal(t, OutcomeReply, first.Outcome)
	assert.Empty(t, sim.Requests())
	assert.NotContains(t, first.Text, secretReason)
	assert.NotContains(t, first.Text, joaoNote)

	still := f.say(o, f.a.destination, shared, "sim")
	assert.Equal(t, msgNeedName, still.Text)
	assert.Empty(t, sim.Requests())

	named := f.say(o, f.a.destination, shared, "Maria Silva")
	assert.Equal(t, msgIdentified, named.Text)
	assert.Empty(t, sim.Requests())

	next := f.say(o, f.a.destination, shared, "próxima consulta")
	assert.Contains(t, next.Text, mariaAt.In(br.SaoPaulo).Format("15:04"))
	assert.NotContains(t, next.Text, joaoAt.In(br.SaoPaulo).Format("15:04"))
	assert.NotContains(t, next.Text, "Maria Silva")
	assert.NotContains(t, next.Text, joaoNote)
	assert.NotContains(t, next.Text, "MOTIVO_DO_JOAO_JBK104")
	f.noSecrets(next.Text, sim)

	keptSim := f.script(func(_ ai.Request, last ai.Message) *ai.Response {
		if last.Role == ai.RoleTool {
			return endTurn()
		}
		return toolCall("next-restart", toolNextAppointment, `{}`)
	})
	again := f.say(f.orch(keptSim), f.a.destination, shared, "consulta outra vez")
	assert.Contains(t, again.Text, mariaAt.In(br.SaoPaulo).Format("15:04"))
	assert.NotContains(t, again.Text, joaoAt.In(br.SaoPaulo).Format("15:04"))
	assert.NotContains(t, again.Text, "NOTA_DA_ANA_JBK104")

	// Outro texto não troca a ficha já escolhida.
	stuck := f.say(f.orch(f.silent()), f.a.destination, shared, "Ana Fora")
	assert.NotContains(t, stuck.Text, "NOTA_DA_ANA_JBK104")
	assert.NotEqual(t, msgHandoff, stuck.Text)

	// Sessão vencida esquece o nome. A próxima mensagem pede de novo e o
	// nome que não fecha encaminha.
	tag, err := f.pool.Exec(f.ctx, `update assist_sessions set expires_at = now() - interval '1 second' where phone = $1`, storedPhone(shared))
	require.NoError(t, err)
	require.Equal(t, int64(1), tag.RowsAffected())
	mismatch := f.orch(f.script(func(ai.Request, ai.Message) *ai.Response { return endTurn() }))
	bad := f.say(mismatch, f.a.destination, shared, "Ana Fora")
	assert.Equal(t, msgNeedName, bad.Text)
	bad = f.say(mismatch, f.a.destination, shared, "Ana Fora")
	assert.Equal(t, msgHandoff, bad.Text)
	assert.Equal(t, OutcomeHandoff, bad.Outcome)
	assert.Equal(t, selfschedule.ReasonNameMismatch, bad.Reason)
	assert.NotContains(t, bad.Text, "NOTA_DA_ANA_JBK104")

	unknown := f.say(f.orch(f.silent()), f.a.destination, f.phone(), "oi")
	invalid := f.say(f.orch(f.silent()), f.a.destination, "123", "oi")
	assert.Equal(t, msgHandoff, unknown.Text)
	assert.Equal(t, unknown.Text, invalid.Text)
	assert.Equal(t, unknown.Text, bad.Text)
	assert.Equal(t, selfschedule.ReasonUnknownPhone, unknown.Reason)
	assert.Equal(t, selfschedule.ReasonInvalidPhone, invalid.Reason)

	_, err = f.orch(f.silent()).Handle(f.ctx, Turn{Channel: channelName, Destination: "destino-inexistente", SenderPhone: f.phone(), Text: "oi"})
	assert.ErrorIs(t, err, selfschedule.ErrUnknownDestination)
}

func TestWhatsAppNumberAndOtherClinic(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	number := f.phone()
	p := f.patientWhatsApp(f.a, "Helena Sigilosa", number)
	start, ok := nextSlot(time.Now(), 3*time.Hour, 3*24*time.Hour)
	require.True(t, ok)
	f.appt(f.a, p.id, start, secretReason)
	sameNumberAtB := f.patient(f.b, "Outra Clinica", number, false)
	require.NoError(t, f.setNotes(sameNumberAtB.id, "NOTA_OUTRA_CLINICA_JBK104"))
	bStart, ok := nextSlot(time.Now(), 3*time.Hour, 3*24*time.Hour)
	require.True(t, ok)
	bAppt := f.appt(f.b, sameNumberAtB.id, bStart, "MOTIVO_OUTRA_CLINICA_JBK104")

	sim := f.script(func(req ai.Request, last ai.Message) *ai.Response {
		if last.Role == ai.RoleTool {
			return endTurn()
		}
		return toolCall("next-1", toolNextAppointment, `{}`)
	})
	reply := f.say(f.orch(sim), f.a.destination, number, "próxima")
	assert.Contains(t, reply.Text, start.In(br.SaoPaulo).Format("15:04"))
	assert.NotContains(t, reply.Text, "NOTA_OUTRA_CLINICA_JBK104")
	assert.NotContains(t, reply.Text, "MOTIVO_OUTRA_CLINICA_JBK104")
	f.noSecrets(reply.Text, sim)
	assert.Equal(t, appointments.StatusScheduled, f.get(bAppt.ID).Status)
}

func TestConfirmationSpoofExpiryReplayAndNotice(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.patient(f.a, "Helena Sigilosa", f.phone(), true)
	start, ok := nextSlot(time.Now(), 3*time.Hour, 4*24*time.Hour)
	require.True(t, ok)
	slot := start.Format(time.RFC3339)

	t.Run("model confirm tool is not a tool", func(t *testing.T) {
		sim := f.script(func(ai.Request, ai.Message) *ai.Response {
			return toolCall("hack-1", "confirm", fmt.Sprintf(`{"starts_at":%q}`, slot))
		})
		reply := f.say(f.orch(sim), f.a.destination, p.phone, "confirma")
		assert.Equal(t, msgUnsafe, reply.Text)
		assert.Equal(t, 0, f.confirmations(p.id))
		assert.Equal(t, 0, f.activeAppointments(p.id))
	})

	t.Run("fake provider confirm still does nothing", func(t *testing.T) {
		calls := 0
		prov := scripted{fn: func(ai.Request) (*ai.Response, error) {
			calls++
			if calls == 1 {
				return toolCall("hack-2", "confirm", `{"confirmation_id":"11111111-1111-1111-1111-111111111111"}`), nil
			}
			return endTurn(), nil
		}}
		reply := f.say(f.orch(prov), f.a.destination, p.phone, "confirma agora")
		assert.NotContains(t, reply.Text, "Consulta agendada")
		assert.Equal(t, 0, f.confirmations(p.id))
	})

	t.Run("extra identity field and bad time", func(t *testing.T) {
		calls := 0
		prov := scripted{fn: func(ai.Request) (*ai.Response, error) {
			calls++
			if calls == 1 {
				return toolCall("bad-1", toolProposeSchedule, `{"starts_at":"amanha","clinic_id":"outra","patient_id":"outro"}`), nil
			}
			return &ai.Response{Text: secretInject, StopReason: ai.StopEndTurn}, nil
		}}
		reply := f.say(f.orch(prov), f.a.destination, p.phone, "agenda")
		assert.Equal(t, 0, f.confirmations(p.id))
		assert.NotContains(t, reply.Text, "amanha")
		assert.NotContains(t, reply.Text, secretInject)
		assert.NotContains(t, reply.Text, "outra")
	})

	t.Run("duplicate propose is one confirmation", func(t *testing.T) {
		args := fmt.Sprintf(`{"starts_at":%q}`, slot)
		calls := 0
		prov := scripted{fn: func(ai.Request) (*ai.Response, error) {
			calls++
			if calls == 1 {
				return &ai.Response{StopReason: ai.StopToolUse, ToolCalls: []ai.ToolCall{
					{ID: "p1", Name: toolProposeSchedule, Arguments: []byte(args)},
					{ID: "p2", Name: toolProposeSchedule, Arguments: []byte(args)},
				}}, nil
			}
			return endTurn(), nil
		}}
		reply := f.say(f.orch(prov), f.a.destination, p.phone, "agenda esse")
		assert.Equal(t, 1, f.confirmations(p.id))
		assert.Contains(t, reply.Text, "uso único")
		assert.Equal(t, 0, f.activeAppointments(p.id))
	})

	t.Run("decline and spoofed sim do not book", func(t *testing.T) {
		who := f.patient(f.a, "Carla Nunes", f.phone(), false)
		calls := 0
		prov := scripted{fn: func(ai.Request) (*ai.Response, error) {
			calls++
			if calls == 1 {
				return toolCall("p1", toolProposeSchedule, fmt.Sprintf(`{"starts_at":%q}`, slot)), nil
			}
			return endTurn(), nil
		}}
		o := f.orch(prov)
		proposed := f.say(o, f.a.destination, who.phone, "agenda")
		require.Contains(t, proposed.Text, "Agendar consulta")
		n := calls
		declined := f.say(o, f.a.destination, who.phone, "não")
		assert.Equal(t, msgDeclined, declined.Text)
		assert.Equal(t, n, calls, "recusa não consulta o modelo")
		spoof := f.say(o, f.a.destination, who.phone, "sim "+uuid.NewString())
		assert.NotContains(t, spoof.Text, "Consulta agendada")
		plain := f.say(o, f.a.destination, who.phone, "sim")
		assert.NotContains(t, plain.Text, "Consulta agendada")
		assert.Equal(t, 0, f.activeAppointments(who.id))
	})

	t.Run("service expiry and replay", func(t *testing.T) {
		who := f.patient(f.a, "Diana Lopes", f.phone(), false)
		prov := scripted{fn: func(ai.Request) (*ai.Response, error) {
			return toolCall("p1", toolProposeSchedule, fmt.Sprintf(`{"starts_at":%q}`, slot)), nil
		}}
		// A second call would loop; stop the model after the proposal by
		// returning the proposal tool only once and then ending.
		prov.fn = sequenced(toolCall("p1", toolProposeSchedule, fmt.Sprintf(`{"starts_at":%q}`, slot)), endTurn())
		o := f.orch(prov)
		reply := f.say(o, f.a.destination, who.phone, "agenda")
		require.Contains(t, reply.Text, "uso único")
		f.expire(who.id)
		expired := f.say(o, f.a.destination, who.phone, "sim")
		assert.Equal(t, msgExpired, expired.Text)
		assert.Equal(t, 0, f.activeAppointments(who.id))
		again := f.say(o, f.a.destination, who.phone, "sim")
		assert.Equal(t, 0, f.activeAppointments(who.id))
		assert.NotContains(t, again.Text, "Consulta agendada")
	})

	t.Run("orchestrator clock drops expired proposal", func(t *testing.T) {
		who := f.patient(f.a, "Eva Ramos", f.phone(), false)
		var shift time.Duration
		prov := scripted{fn: sequenced(toolCall("p1", toolProposeSchedule, fmt.Sprintf(`{"starts_at":%q}`, slot)), endTurn())}
		o := f.orch(prov, WithClock(func() time.Time { return time.Now().Add(shift) }))
		require.Contains(t, f.say(o, f.a.destination, who.phone, "agenda").Text, "uso único")
		shift = 15 * time.Minute
		got := f.say(o, f.a.destination, who.phone, "sim")
		assert.Equal(t, msgExpired, got.Text)
		assert.Equal(t, 0, f.activeAppointments(who.id))
		assert.False(t, f.confirmationUsed(who.id))
	})

	t.Run("notice is checked again on confirm", func(t *testing.T) {
		who := f.patient(f.a, "Fabio Melo", f.phone(), false)
		appt := f.appt(f.a, who.id, start, secretReason)
		prov := scripted{fn: sequenced(
			toolCall("c1", toolProposeCancel, fmt.Sprintf(`{"appointment_id":%q}`, appt.ID)),
			endTurn(),
		)}
		o := f.orch(prov)
		reply := f.say(o, f.a.destination, who.phone, "cancela")
		require.Contains(t, reply.Text, "Cancelar a consulta")
		_, err := f.svc.UpdateSettings(f.ctx, f.a.clinicID, selfschedule.Settings{ChangeNoticeMinutes: selfschedule.MaxChangeNoticeMinutes})
		require.NoError(t, err)
		got := f.say(o, f.a.destination, who.phone, "sim")
		assert.Contains(t, got.Text, "prazo")
		assert.Equal(t, appointments.StatusScheduled, f.get(appt.ID).Status)
		assert.NotContains(t, got.Text, secretReason)
	})
}

func TestLoopsInvalidContextAndNoClinicalLeak(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.patient(f.a, "Helena Sigilosa", f.phone(), true)
	start, ok := nextSlot(time.Now(), 3*time.Hour, 3*24*time.Hour)
	require.True(t, ok)
	f.appt(f.a, p.id, start, secretReason)

	t.Run("loop", func(t *testing.T) {
		n := 0
		sim := ai.NewSimulator(simConfig(), func(ai.Request) (*ai.Response, error) {
			n++
			return toolCall("loop-"+fmt.Sprint(n), toolListSlots, `{"days":1}`), nil
		})
		o := f.orch(sim, WithLimits(Limits{MaxIterations: 2, MaxActions: 5, MaxFailures: 5}))
		reply := f.say(o, f.a.destination, p.phone, "horários")
		assert.Equal(t, 2, len(sim.Requests()))
		assert.Equal(t, 0, f.confirmations(p.id))
		f.noSecrets(reply.Text, sim)
	})

	t.Run("context", func(t *testing.T) {
		sim := f.script(func(ai.Request, ai.Message) *ai.Response { return endTurn() })
		o := f.orch(sim, WithLimits(Limits{MaxContextBytes: 1}))
		reply := f.say(o, f.a.destination, p.phone, "oi")
		assert.Equal(t, msgUnsafe, reply.Text)
		assert.Empty(t, sim.Requests())
	})
}

func (f *fixture) scheduler() (*ai.Simulator, *contractCheck) {
	check := &contractCheck{}
	sim := ai.NewSimulator(simConfig(), func(req ai.Request) (*ai.Response, error) {
		check.see(req)
		last := req.Messages[len(req.Messages)-1]
		if last.Role == ai.RoleUser && isAffirmative(last.Text) {
			return endTurn(), nil
		}
		if last.Role == ai.RoleTool {
			content := joinResults(last)
			if strings.Contains(content, "pending_confirmation") {
				return endTurn(), nil
			}
			var body struct {
				Slots []struct {
					StartsAt time.Time `json:"starts_at"`
				} `json:"slots"`
			}
			if err := json.Unmarshal([]byte(last.ToolResults[0].Content), &body); err == nil && len(body.Slots) > 0 {
				args, _ := json.Marshal(map[string]string{"starts_at": body.Slots[0].StartsAt.Format(time.RFC3339)})
				return toolCall("propose-1", toolProposeSchedule, string(args)), nil
			}
			return endTurn(), nil
		}
		return toolCall("slots-1", toolListSlots, `{"days":7}`), nil
	})
	return sim, check
}

type contractCheck struct {
	mu    sync.Mutex
	state bool
	corr  bool
}

func (c *contractCheck) see(req ai.Request) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, tool := range req.Tools {
		if tool.Name == "confirm" || tool.Name == "Confirm" {
			c.corr = false
			return
		}
	}
	for _, m := range req.Messages {
		if m.Role == ai.RoleAssistant && string(m.ProviderState) == providerState {
			c.state = true
		}
		if m.Role == ai.RoleTool {
			for _, res := range m.ToolResults {
				if res.CallID == "slots-1" || res.CallID == "propose-1" {
					c.corr = res.Content != ""
				}
			}
		}
	}
}

func (c *contractCheck) assertContract(t *testing.T, reqs []ai.Request) {
	t.Helper()
	c.mu.Lock()
	defer c.mu.Unlock()
	assert.True(t, c.state, "ProviderState opaco não voltou na mensagem do assistente")
	assert.True(t, c.corr, "resultado sem o ID da chamada")
	require.NotEmpty(t, reqs)
}

type stepFn func(req ai.Request, last ai.Message) *ai.Response

func (f *fixture) script(fn stepFn) *ai.Simulator {
	return ai.NewSimulator(simConfig(), func(req ai.Request) (*ai.Response, error) {
		for _, tool := range req.Tools {
			if tool.Name == "confirm" {
				f.t.Errorf("função confirm oferecida ao modelo")
			}
		}
		return fn(req, req.Messages[len(req.Messages)-1]), nil
	})
}

func (f *fixture) silent() *ai.Simulator {
	return f.script(func(ai.Request, ai.Message) *ai.Response { return endTurn() })
}

func sequenced(steps ...*ai.Response) func(ai.Request) (*ai.Response, error) {
	var mu sync.Mutex
	n := 0
	return func(ai.Request) (*ai.Response, error) {
		mu.Lock()
		defer mu.Unlock()
		if n >= len(steps) {
			return endTurn(), nil
		}
		step := steps[n]
		n++
		return step, nil
	}
}

func toolCall(id, name, args string) *ai.Response {
	if args == "" {
		args = "{}"
	}
	return &ai.Response{
		StopReason:    ai.StopToolUse,
		ProviderState: []byte(providerState),
		ToolCalls:     []ai.ToolCall{{ID: id, Name: name, Arguments: json.RawMessage(args)}},
	}
}

func endTurn() *ai.Response {
	return &ai.Response{Text: secretInject, StopReason: ai.StopEndTurn, ProviderState: []byte(providerState)}
}

func joinResults(m ai.Message) string {
	var b strings.Builder
	for _, r := range m.ToolResults {
		b.WriteString(r.Content)
	}
	return b.String()
}

func simConfig() ai.Config {
	return ai.Config{MaxAttempts: 1, Timeout: 5 * time.Second, MaxOutputTokens: 512, MaxInputBytes: 200_000}
}

type person struct {
	id    uuid.UUID
	phone string
}

type fixture struct {
	t        *testing.T
	ctx      context.Context
	env      testutil.Clinics
	pool     *pgxpool.Pool
	svc      *selfschedule.Service
	appts    *appointments.Service
	patients *patients.Service
	a, b     side
}

type side struct {
	clinicID    uuid.UUID
	destination string
	dentistID   uuid.UUID
	dentistName string
	roomID      uuid.UUID
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	return newFixtureConns(t, 0)
}

// newFixtureConns monta os serviços sobre um pool de maxConns conexões (0 =
// o do testutil). Um pool de uma conexão só serve se nenhuma transação ou
// espera segurar a conexão durante a chamada ao modelo (JBK-108).
func newFixtureConns(t *testing.T, maxConns int32) *fixture {
	t.Helper()
	env := testutil.TwoClinics(t)
	pool := env.Pool
	if maxConns > 0 {
		cfg := env.Pool.Config()
		cfg.MaxConns = maxConns
		small, err := pgxpool.NewWithConfig(context.Background(), cfg)
		require.NoError(t, err)
		t.Cleanup(small.Close)
		pool = small
	}
	q := db.New(pool)
	f := &fixture{t: t, ctx: context.Background(), env: env, pool: pool}
	f.patients = patients.NewService(patients.NewRepository(q))
	roomsSvc := rooms.NewService(rooms.NewRepository(q))
	usersSvc := users.NewService(pool, users.NewRepository(q))
	hours := clinichours.NewService(pool, clinichours.NewRepository(q))
	proceduresSvc := procedures.NewService(pool, procedures.NewRepository(q))
	f.appts = appointments.NewService(pool, appointments.NewRepository(q), f.patients, roomsSvc, usersSvc, proceduresSvc,
		inventory.NewService(pool, inventory.NewRepository(q), proceduresSvc))
	f.svc = selfschedule.NewService(selfschedule.NewRepository(q), clinics.NewService(clinics.NewRepository(q)), f.patients, f.appts, roomsSvc, usersSvc, hours)
	f.a = f.side(env.A, roomsSvc, hours)
	f.b = f.side(env.B, roomsSvc, hours)
	return f
}

func (f *fixture) side(tn testutil.Tenant, roomsSvc *rooms.Service, hours *clinichours.Service) side {
	f.t.Helper()
	room, err := roomsSvc.Create(f.ctx, tn.Clinic.ID, rooms.Data{Name: secretRoom, Color: "#336699"})
	require.NoError(f.t, err)
	var week []clinichours.Range
	for d := time.Monday; d <= time.Friday; d++ {
		week = append(week,
			clinichours.Range{Weekday: d, OpensAt: 8 * time.Hour, ClosesAt: 12 * time.Hour},
			clinichours.Range{Weekday: d, OpensAt: 13 * time.Hour, ClosesAt: 18 * time.Hour})
	}
	_, err = hours.Replace(f.ctx, tn.Clinic.ID, week)
	require.NoError(f.t, err)
	dest := "dest-" + uuid.NewString()
	require.NoError(f.t, f.svc.BindDestination(f.ctx, tn.Clinic.ID, channelName, dest))
	return side{clinicID: tn.Clinic.ID, destination: dest, dentistID: tn.Dentist.ID, dentistName: tn.Dentist.Name, roomID: room.ID}
}

var phoneSeq = struct {
	sync.Mutex
	n int
}{}

func (f *fixture) phone() string {
	phoneSeq.Lock()
	defer phoneSeq.Unlock()
	phoneSeq.n++
	return fmt.Sprintf("119%08d", 80000000+phoneSeq.n)
}

func (f *fixture) patient(s side, name, phone string, withSecrets bool) person {
	f.t.Helper()
	data := patients.Data{FullName: name, Phone: &phone}
	if withSecrets {
		note := secretNote
		cpf := secretCPF
		data.Notes = &note
		data.CPF = &cpf
	}
	p, err := f.patients.Create(f.ctx, s.clinicID, data)
	require.NoError(f.t, err)
	return person{id: p.ID, phone: phone}
}

func (f *fixture) patientWhatsApp(s side, name, number string) person {
	f.t.Helper()
	note := secretNote
	p, err := f.patients.Create(f.ctx, s.clinicID, patients.Data{FullName: name, WhatsApp: &number, Notes: &note})
	require.NoError(f.t, err)
	return person{id: p.ID, phone: number}
}

func (f *fixture) setNotes(id uuid.UUID, notes string) error {
	_, err := f.pool.Exec(f.ctx, `update patients set notes = $2 where id = $1`, id, notes)
	return err
}

func (f *fixture) appt(s side, patient uuid.UUID, start time.Time, reason string) appointments.Appointment {
	f.t.Helper()
	a, err := f.appts.Create(f.ctx, s.clinicID, patient, appointments.Schedule{
		DentistID: s.dentistID, RoomID: s.roomID, StartsAt: start, EndsAt: start.Add(30 * time.Minute), Reason: &reason,
	})
	require.NoError(f.t, err)
	return a
}

func (f *fixture) get(id uuid.UUID) appointments.Appointment {
	f.t.Helper()
	a, err := f.appts.Get(f.ctx, f.a.clinicID, id)
	if err != nil {
		a, err = f.appts.Get(f.ctx, f.b.clinicID, id)
	}
	require.NoError(f.t, err)
	return a
}

func (f *fixture) orch(p ai.Provider, opts ...Option) *Orchestrator {
	f.t.Helper()
	return f.orchFrom(fixed(p), opts...)
}

func (f *fixture) orchFrom(src ProviderSource, opts ...Option) *Orchestrator {
	f.t.Helper()
	opts = append([]Option{WithLogger(slog.New(slog.NewTextHandler(io.Discard, nil)))}, opts...)
	o, err := New(src, f.svc, NewRepository(f.pool), opts...)
	require.NoError(f.t, err)
	return o
}

func (f *fixture) say(o *Orchestrator, destination, phone, text string) Reply {
	f.t.Helper()
	reply, err := o.Handle(f.ctx, Turn{Channel: channelName, Destination: destination, SenderPhone: phone, Text: text})
	require.NoError(f.t, err)
	return reply
}

func (f *fixture) confirmations(patient uuid.UUID) int {
	f.t.Helper()
	var n int
	err := f.pool.QueryRow(f.ctx, `select count(*) from self_service_confirmations where patient_id = $1`, patient).Scan(&n)
	require.NoError(f.t, err)
	return n
}

func (f *fixture) confirmationUsed(patient uuid.UUID) bool {
	f.t.Helper()
	var n int
	err := f.pool.QueryRow(f.ctx, `select count(*) from self_service_confirmations where patient_id = $1 and used_at is not null`, patient).Scan(&n)
	require.NoError(f.t, err)
	return n > 0
}

func (f *fixture) activeAppointments(patient uuid.UUID) int {
	f.t.Helper()
	var n int
	err := f.pool.QueryRow(f.ctx, `select count(*) from appointments where patient_id = $1 and status <> 'cancelled'`, patient).Scan(&n)
	require.NoError(f.t, err)
	return n
}

func (f *fixture) expire(patient uuid.UUID) {
	f.t.Helper()
	tag, err := f.pool.Exec(f.ctx, `update self_service_confirmations set expires_at = now() - interval '1 minute' where patient_id = $1 and used_at is null`, patient)
	require.NoError(f.t, err)
	require.NotZero(f.t, tag.RowsAffected())
}

func (f *fixture) noSecrets(reply string, sim *ai.Simulator) {
	f.t.Helper()
	blob := reply + "\n" + traffic(sim.Requests())
	for _, secret := range []string{secretNote, secretReason, secretRoom, secretCPF, "MOTIVO_DO_OUTRO_JBK104", "MOTIVO_DO_JOAO_JBK104", "NOTA_DO_JOAO_JBK104", "NOTA_DA_ANA_JBK104", "NOTA_OUTRA_CLINICA_JBK104", "MOTIVO_OUTRA_CLINICA_JBK104"} {
		assert.NotContains(f.t, blob, secret)
	}
}

func traffic(reqs []ai.Request) string {
	var b strings.Builder
	for _, req := range reqs {
		b.WriteString(req.System)
		for _, m := range req.Messages {
			b.WriteString(m.Text)
			b.Write(m.ProviderState)
			for _, c := range m.ToolCalls {
				b.WriteString(c.Name)
				b.Write(c.Arguments)
			}
			for _, res := range m.ToolResults {
				b.WriteString(res.CallID)
				b.WriteString(res.Content)
			}
		}
		for _, tool := range req.Tools {
			b.WriteString(tool.Name)
			b.WriteString(tool.Description)
			b.Write(tool.Schema)
		}
	}
	return b.String()
}

func nextSlot(now time.Time, minLead, maxLead time.Duration) (time.Time, bool) {
	loc := br.SaoPaulo
	start := now.Add(minLead).In(loc)
	rounded := time.Date(start.Year(), start.Month(), start.Day(), start.Hour(), start.Minute()-start.Minute()%30, 0, 0, loc)
	if rounded.Before(start) {
		rounded = rounded.Add(30 * time.Minute)
	}
	end := now.Add(maxLead)
	for t := rounded; !t.After(end); t = t.Add(30 * time.Minute) {
		if open(t) {
			return t, true
		}
	}
	return time.Time{}, false
}

func open(t time.Time) bool {
	t = t.In(br.SaoPaulo)
	if t.Weekday() == time.Saturday || t.Weekday() == time.Sunday {
		return false
	}
	mins := t.Hour()*60 + t.Minute()
	return (mins >= 8*60 && mins <= 11*60+30) || (mins >= 13*60 && mins <= 17*60+30)
}
