//go:build integration

package assist

import (
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jardelkuhnen/odontoluna/api/internal/ai"
)

func TestPersistentRestartReplayAndPrivacy(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.patient(f.a, "Helena Sigilosa", f.phone(), true)
	slot, ok := nextSlot(time.Now(), 3*time.Hour, 4*24*time.Hour)
	require.True(t, ok)
	utterance := "agenda SEM_GRAVAR_JBK105"
	args := `{"starts_at":"` + slot.Format(time.RFC3339) + `"}`

	var calls int
	sim := f.script(func(_ ai.Request, last ai.Message) *ai.Response {
		calls++
		if last.Role == ai.RoleTool {
			return endTurn()
		}
		return toolCall("propose-restart", toolProposeSchedule, args)
	})
	first := f.say(f.orch(sim), f.a.destination, p.phone, utterance)
	require.Contains(t, first.Text, "uso único")
	require.Equal(t, 1, f.confirmations(p.id))
	f.assertStoredText(t)

	var replayed int
	again := f.say(f.orch(f.script(func(ai.Request, ai.Message) *ai.Response {
		replayed++
		return toolCall("propose-replay", toolProposeSchedule, args)
	})), f.a.destination, p.phone, utterance)
	assert.Equal(t, first.Text, again.Text)
	assert.Zero(t, replayed)
	assert.Equal(t, 1, f.confirmations(p.id))

	booked := f.say(f.orch(f.silent()), f.a.destination, p.phone, "sim")
	assert.Contains(t, booked.Text, "Consulta agendada")
	assert.Equal(t, 1, f.activeAppointments(p.id))
	f.assertStoredText(t)

	same := f.say(f.orch(f.silent()), f.a.destination, p.phone, "sim")
	assert.Equal(t, booked.Text, same.Text)
	assert.Equal(t, 1, f.activeAppointments(p.id))

	f.say(f.orch(f.script(func(_ ai.Request, last ai.Message) *ai.Response {
		if last.Role == ai.RoleTool {
			return endTurn()
		}
		return toolCall("propose-restart", toolProposeSchedule, args)
	})), f.a.destination, p.phone, "quero outro texto")
	assert.Equal(t, 1, f.confirmations(p.id))
	assert.Equal(t, 1, f.activeAppointments(p.id))
	assert.NotZero(t, calls)
}

func TestOpenSessionStillConfirmsAndAbsoluteLifeDoesNot(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	openPatient := f.patient(f.a, "Helena Sigilosa", f.phone(), false)
	dead := f.patient(f.a, "Joao Outra Ficha", f.phone(), false)
	slot, ok := nextSlot(time.Now(), 3*time.Hour, 4*24*time.Hour)
	require.True(t, ok)
	args := `{"starts_at":"` + slot.Format(time.RFC3339) + `"}`
	propose := func(phone string) {
		prov := scripted{fn: sequenced(toolCall("p1", toolProposeSchedule, args), endTurn())}
		require.Contains(t, f.say(f.orch(prov), f.a.destination, phone, "agenda").Text, "uso único")
	}
	propose(openPatient.phone)
	propose(dead.phone)

	now := time.Now().UTC().Truncate(time.Microsecond)
	tag, err := f.pool.Exec(f.ctx, `update assist_sessions set created_at = $1, expires_at = $2 where phone = $3`,
		now, now.Add(time.Microsecond), storedPhone(openPatient.phone))
	require.NoError(t, err)
	require.Equal(t, int64(1), tag.RowsAffected())
	tag, err = f.pool.Exec(f.ctx, `update assist_sessions set created_at = $1, expires_at = $2 where phone = $3`,
		now.Add(-sessionMaxLifetime), now.Add(time.Minute), storedPhone(dead.phone))
	require.NoError(t, err)
	require.Equal(t, int64(1), tag.RowsAffected())

	clock := func() time.Time { return now }
	booked := f.say(f.orch(f.silent(), WithClock(clock)), f.a.destination, openPatient.phone, "sim")
	assert.Contains(t, booked.Text, "Consulta agendada")
	assert.Equal(t, 1, f.activeAppointments(openPatient.id))

	late := f.say(f.orch(f.silent(), WithClock(clock)), f.a.destination, dead.phone, "sim")
	assert.NotContains(t, late.Text, "Consulta agendada")
	assert.Equal(t, 0, f.activeAppointments(dead.id))
	assert.False(t, f.confirmationUsed(dead.id))
}

func TestExpiredSessionDoesNotConfirm(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.patient(f.a, "Helena Sigilosa", f.phone(), false)
	slot, ok := nextSlot(time.Now(), 3*time.Hour, 4*24*time.Hour)
	require.True(t, ok)
	args := `{"starts_at":"` + slot.Format(time.RFC3339) + `"}`
	prov := scripted{fn: sequenced(toolCall("p1", toolProposeSchedule, args), endTurn())}
	o := f.orch(prov)
	require.Contains(t, f.say(o, f.a.destination, p.phone, "agenda").Text, "uso único")

	frozen := time.Now().UTC().Truncate(time.Microsecond)
	tag, err := f.pool.Exec(f.ctx, `update assist_sessions set expires_at = $1, created_at = $1 where phone = $2`, frozen, storedPhone(p.phone))
	require.NoError(t, err)
	require.Equal(t, int64(1), tag.RowsAffected())
	late := f.orch(f.silent(), WithClock(func() time.Time { return frozen }))
	got := f.say(late, f.a.destination, p.phone, "sim")
	assert.NotContains(t, got.Text, "Consulta agendada")
	assert.Equal(t, 0, f.activeAppointments(p.id))
	assert.False(t, f.confirmationUsed(p.id))
}

func TestSessionExpiryBoundaryAndCleanup(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	live := f.patient(f.a, "Helena Sigilosa", f.phone(), false)
	idle := f.patient(f.a, "Joao Outra Ficha", f.phone(), false)
	old := f.patient(f.a, "Ana Fora", f.phone(), false)
	other := f.patient(f.b, "Outra Clinica", f.phone(), false)
	for _, who := range []person{live, idle, old, other} {
		dest := f.a.destination
		if who.id == other.id {
			dest = f.b.destination
		}
		f.say(f.orch(f.silent()), dest, who.phone, "oi "+who.phone)
	}
	now := time.Now().UTC().Truncate(time.Microsecond)
	tag, err := f.pool.Exec(f.ctx, `update assist_sessions set expires_at = $1 where phone = $2`, now, storedPhone(idle.phone))
	require.NoError(t, err)
	require.Equal(t, int64(1), tag.RowsAffected())
	tag, err = f.pool.Exec(f.ctx, `update assist_sessions set created_at = $1, expires_at = $2 where phone = $3`,
		now.Add(-sessionMaxLifetime), now.Add(time.Minute), storedPhone(old.phone))
	require.NoError(t, err)
	require.Equal(t, int64(1), tag.RowsAffected())
	tag, err = f.pool.Exec(f.ctx, `update assist_sessions set expires_at = $1 where phone = $2`, now.Add(-time.Minute), storedPhone(other.phone))
	require.NoError(t, err)
	require.Equal(t, int64(1), tag.RowsAffected())

	tag, err = f.pool.Exec(f.ctx, `update assist_sessions set name_hint = 'vazou' where clinic_id = $1 and phone = $2`, f.b.clinicID, storedPhone(live.phone))
	require.NoError(t, err)
	assert.Equal(t, int64(0), tag.RowsAffected())

	require.NoError(t, f.orch(f.silent()).DeleteExpired(f.ctx))
	assert.Equal(t, 1, f.sessionCount(f.a.clinicID))
	assert.Equal(t, 0, f.sessionCount(f.b.clinicID))
	assert.Equal(t, storedPhone(live.phone), f.onlyPhone(f.a.clinicID))
}

func TestConcurrentConfirmIsSingleUse(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.patient(f.a, "Helena Sigilosa", f.phone(), false)
	slot, ok := nextSlot(time.Now(), 3*time.Hour, 4*24*time.Hour)
	require.True(t, ok)
	args := `{"starts_at":"` + slot.Format(time.RFC3339) + `"}`
	prov := scripted{fn: sequenced(toolCall("p1", toolProposeSchedule, args), endTurn())}
	require.Contains(t, f.say(f.orch(prov), f.a.destination, p.phone, "agenda").Text, "uso único")

	var wg sync.WaitGroup
	start := make(chan struct{})
	errs := make(chan error, 2)
	for range 2 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			_, err := f.orch(f.silent()).Handle(f.ctx, Turn{
				Channel: channelName, Destination: f.a.destination, SenderPhone: p.phone, Text: "sim",
			})
			errs <- err
		}()
	}
	close(start)
	wg.Wait()
	close(errs)
	for err := range errs {
		require.NoError(t, err)
	}
	assert.Equal(t, 1, f.activeAppointments(p.id))
}

func (f *fixture) assertStoredText(t *testing.T) {
	t.Helper()
	rows, err := f.pool.Query(f.ctx, `
		select coalesce(name_hint, ''), coalesce(pending_summary, ''), coalesce(last_reply, ''), coalesce(phone, '')
		from assist_sessions
		union all
		select call_id, '', '', '' from assist_session_calls`)
	require.NoError(t, err)
	defer rows.Close()
	var blob string
	for rows.Next() {
		var a, b, c, d string
		require.NoError(t, rows.Scan(&a, &b, &c, &d))
		blob += a + "\n" + b + "\n" + c + "\n" + d + "\n"
	}
	require.NoError(t, rows.Err())
	for _, secret := range []string{secretNote, secretReason, secretCPF, secretInject, providerState, "SEM_GRAVAR_JBK105"} {
		assert.NotContains(t, blob, secret)
	}
	var columns []string
	colRows, err := f.pool.Query(f.ctx, `
		select column_name from information_schema.columns
		where table_name in ('assist_sessions', 'assist_session_calls')`)
	require.NoError(t, err)
	defer colRows.Close()
	for colRows.Next() {
		var name string
		require.NoError(t, colRows.Scan(&name))
		columns = append(columns, name)
	}
	require.NoError(t, colRows.Err())
	for _, forbidden := range []string{"provider_state", "message", "messages", "transcript", "notes", "cpf", "reason"} {
		assert.NotContains(t, columns, forbidden)
	}
}

func (f *fixture) sessionCount(clinic uuid.UUID) int {
	f.t.Helper()
	var n int
	err := f.pool.QueryRow(f.ctx, `select count(*) from assist_sessions where clinic_id = $1`, clinic).Scan(&n)
	require.NoError(f.t, err)
	return n
}

func (f *fixture) onlyPhone(clinic uuid.UUID) string {
	f.t.Helper()
	var phone string
	err := f.pool.QueryRow(f.ctx, `select phone from assist_sessions where clinic_id = $1`, clinic).Scan(&phone)
	require.NoError(f.t, err)
	return phone
}
