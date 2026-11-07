//go:build integration

package assist

import (
	"context"
	"errors"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jardelkuhnen/odontoluna/api/internal/ai"
	"github.com/jardelkuhnen/odontoluna/api/internal/platform/br"
	"github.com/jardelkuhnen/odontoluna/api/internal/selfschedule"
)

// Provas da JBK-108 (ADR 0010): a chamada ao provedor roda sem transação nem
// trava de linha, e a reserva da conversa garante exclusão, resultado
// obsoleto descartado e recuperação. Tudo offline: o provedor é um dublê que
// bloqueia em canal, e o relógio é injetado.

const waitFor = 10 * time.Second

// gateProvider bloqueia o Generate de toda mensagem cujo texto começa com
// "slow" até release ser fechado (ou o contexto vencer). Os demais respondem
// na hora. Mede quantos Generate rodam ao mesmo tempo.
type gateProvider struct {
	entered chan string
	release chan struct{}
	answer  func(req ai.Request, text string) *ai.Response
	calls   atomic.Int32
	active  atomic.Int32
	peak    atomic.Int32
}

func newGate(answer func(ai.Request, string) *ai.Response) *gateProvider {
	return &gateProvider{entered: make(chan string, 64), release: make(chan struct{}), answer: answer}
}

func (g *gateProvider) Generate(ctx context.Context, req ai.Request) (*ai.Response, error) {
	text := req.Messages[0].Text
	g.calls.Add(1)
	n := g.active.Add(1)
	defer g.active.Add(-1)
	for {
		p := g.peak.Load()
		if n <= p || g.peak.CompareAndSwap(p, n) {
			break
		}
	}
	if strings.HasPrefix(text, "slow") {
		g.entered <- text
		select {
		case <-g.release:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	return g.answer(req, text), nil
}

// proposeOnAgenda propõe um agendamento quando o texto cita "agenda" e
// encerra o turno depois do resultado da função.
func proposeOnAgenda(slot time.Time) func(ai.Request, string) *ai.Response {
	args := `{"starts_at":"` + slot.Format(time.RFC3339) + `"}`
	return func(req ai.Request, text string) *ai.Response {
		last := req.Messages[len(req.Messages)-1]
		if last.Role == ai.RoleTool || !strings.Contains(text, "agenda") {
			return endTurn()
		}
		return toolCall("propose-"+uuid.NewString(), toolProposeSchedule, args)
	}
}

type fakeClock struct {
	mu sync.Mutex
	t  time.Time
}

func newFakeClock() *fakeClock { return &fakeClock{t: time.Now()} }

func (c *fakeClock) now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.t
}

func (c *fakeClock) advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.t = c.t.Add(d)
}

type handled struct {
	reply Reply
	err   error
}

// handleAsync roda Handle em outra goroutine e devolve o canal do resultado.
func (f *fixture) handleAsync(ctx context.Context, o *Orchestrator, destination, phone, text string) <-chan handled {
	out := make(chan handled, 1)
	go func() {
		r, err := o.Handle(ctx, Turn{Channel: channelName, Destination: destination, SenderPhone: phone, Text: text})
		out <- handled{r, err}
	}()
	return out
}

func recvT[T any](t *testing.T, ch <-chan T) T {
	t.Helper()
	select {
	case v := <-ch:
		return v
	case <-time.After(waitFor):
		t.Fatal("timeout esperando o canal")
		panic("unreachable")
	}
}

// noneWithin confirma que nada chega ao canal durante d.
func noneWithin[T any](t *testing.T, ch <-chan T, d time.Duration, msg string) {
	t.Helper()
	select {
	case v := <-ch:
		t.Fatalf("%s: recebeu %v", msg, v)
	case <-time.After(d):
	}
}

func (f *fixture) leaseOf(clinic uuid.UUID) (token *uuid.UUID, until *time.Time, rows int) {
	f.t.Helper()
	require.NoError(f.t, f.env.Pool.QueryRow(f.ctx,
		`select count(*), max(processing_token::text)::uuid, max(processing_until) from assist_sessions where clinic_id = $1`, clinic,
	).Scan(&rows, &token, &until))
	return token, until, rows
}

func (f *fixture) slot() time.Time {
	f.t.Helper()
	s, ok := nextSlot(time.Now(), 3*time.Hour, 4*24*time.Hour)
	require.True(f.t, ok)
	return s
}

// Critério 1 e 5: com o Generate preso, não há transação, trava de linha nem
// conexão ocupada; a conexão única do pool é reutilizada por outras conversas.
func TestGenerateBlockedHoldsNoTransactionLockOrConnection(t *testing.T) {
	t.Parallel()
	f := newFixtureConns(t, 1)
	slow := f.patient(f.a, "Ana Lenta", f.phone(), false)
	other := f.patient(f.a, "Bia Livre", f.phone(), false)
	foreign := f.patient(f.b, "Caio Outra", f.phone(), false)
	g := newGate(proposeOnAgenda(f.slot()))
	o := f.orch(g)

	done := f.handleAsync(f.ctx, o, f.a.destination, slow.phone, "slow agenda")
	assert.Equal(t, "slow agenda", recvT(t, g.entered), "o Generate está preso")

	// Nenhuma conexão do pool está emprestada.
	assert.Zero(t, f.pool.Stat().AcquiredConns(), "o pool não pode ter conexão emprestada durante o Generate")

	// Nenhuma transação aberta no banco (visto por outra conexão).
	var open int
	require.NoError(t, f.env.Pool.QueryRow(f.ctx, `
		select count(*) from pg_stat_activity
		where datname = current_database() and pid <> pg_backend_pid()
		  and (xact_start is not null or state like 'idle in transaction%')`).Scan(&open))
	assert.Zero(t, open, "nenhuma transação aberta durante o Generate")

	// Nenhuma trava na linha da sessão: um for update nowait passa na hora.
	var sessionID uuid.UUID
	require.NoError(t, f.env.Pool.QueryRow(f.ctx,
		`select id from assist_sessions where clinic_id = $1`, f.a.clinicID).Scan(&sessionID))
	tx, err := f.env.Pool.Begin(f.ctx)
	require.NoError(t, err)
	var locked uuid.UUID
	require.NoError(t, tx.QueryRow(f.ctx,
		`select id from assist_sessions where id = $1 for update nowait`, sessionID).Scan(&locked),
		"a linha da sessão não pode estar travada")
	require.NoError(t, tx.Rollback(f.ctx))
	// A reserva, por outro lado, existe e está no prazo.
	token, until, _ := f.leaseOf(f.a.clinicID)
	require.NotNil(t, token)
	require.NotNil(t, until)
	assert.True(t, until.After(time.Now()))

	// Conversas independentes (mesma clínica e outra clínica) concluem pela
	// mesma e única conexão do pool.
	r1 := f.say(o, f.a.destination, other.phone, "oi")
	assert.Equal(t, msgHelp, r1.Text)
	r2 := f.say(o, f.b.destination, foreign.phone, "oi")
	assert.Equal(t, msgHelp, r2.Text)
	stat := f.pool.Stat()
	assert.EqualValues(t, 1, stat.NewConnsCount(), "a mesma conexão foi reutilizada")
	assert.LessOrEqual(t, stat.TotalConns(), int32(1))

	// Liberado o Generate, a mensagem lenta conclui normalmente.
	close(g.release)
	res := recvT(t, done)
	require.NoError(t, res.err)
	assert.Contains(t, res.reply.Text, "uso único")
	assert.Equal(t, 1, f.confirmations(slow.id))
	token, _, _ = f.leaseOf(f.a.clinicID)
	assert.Nil(t, token, "reserva liberada no Commit")
}

// Critério 2: um processamento que perdeu a reserva não age nem grava.
func TestStaleWorkerNeitherActsNorOverwritesNewerState(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	clock := newFakeClock()
	p := f.patient(f.a, "Ana Lenta", f.phone(), false)
	g := newGate(proposeOnAgenda(f.slot()))
	o := f.orch(g, WithClock(clock.now))

	stale := f.handleAsync(f.ctx, o, f.a.destination, p.phone, "slow agenda")
	recvT(t, g.entered)
	clock.advance(leaseTTL(defaultMaxDuration) + time.Second) // a reserva do primeiro venceu

	// Outra execução assume e conclui.
	newer := f.say(o, f.a.destination, p.phone, "oi")
	assert.Equal(t, msgHelp, newer.Text)

	// O Generate antigo volta pedindo uma proposta.
	close(g.release)
	res := recvT(t, stale)
	assert.ErrorIs(t, res.err, ErrSessionConflict)
	assert.Equal(t, Reply{}, res.reply)
	assert.Zero(t, f.confirmations(p.id), "a execução obsoleta não executou a função do modelo")

	var fp string
	require.NoError(t, f.env.Pool.QueryRow(f.ctx,
		`select last_message_sha256 from assist_sessions where clinic_id = $1`, f.a.clinicID).Scan(&fp))
	assert.Equal(t, messageFingerprint("oi"), fp, "o estado mais novo não foi sobrescrito")
	token, _, _ := f.leaseOf(f.a.clinicID)
	assert.Nil(t, token)
}

// Critério 2: se o telefone deixa de ser o mesmo paciente durante o Generate,
// nenhuma função é executada.
func TestIdentityChangedDuringGenerateDoesNotAct(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.patient(f.a, "Ana Lenta", f.phone(), false)
	g := newGate(proposeOnAgenda(f.slot()))
	o := f.orch(g)

	done := f.handleAsync(f.ctx, o, f.a.destination, p.phone, "slow agenda")
	recvT(t, g.entered)
	newPhone, ok := br.NormalizePhone(f.phone())
	require.True(t, ok)
	_, err := f.pool.Exec(f.ctx, `update patients set phone = $2 where id = $1`, p.id, newPhone)
	require.NoError(t, err)
	close(g.release)

	res := recvT(t, done)
	require.NoError(t, res.err)
	assert.Equal(t, OutcomeHandoff, res.reply.Outcome)
	assert.Equal(t, msgHandoff, res.reply.Text)
	assert.Zero(t, f.confirmations(p.id))
	assert.Zero(t, f.sessionCount(f.a.clinicID), "identidade perdida descarta a sessão")
}

// Critério 3: mensagens da mesma conversa não correm juntas, e a reentrega
// idêntica em voo recebe a resposta já gravada sem outra chamada ao modelo.
func TestSameConversationSerializesAndInFlightRedeliveryReplays(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.patient(f.a, "Ana Lenta", f.phone(), false)
	g := newGate(proposeOnAgenda(f.slot()))
	o := f.orch(g)

	const n = 4
	outs := make([]<-chan handled, 0, n)
	for range n {
		outs = append(outs, f.handleAsync(f.ctx, o, f.a.destination, p.phone, "slow agenda"))
	}
	recvT(t, g.entered)
	noneWithin(t, g.entered, 300*time.Millisecond, "só uma mensagem da conversa chama o modelo por vez")
	close(g.release)

	var first string
	for i, ch := range outs {
		res := recvT(t, ch)
		require.NoError(t, res.err)
		if i == 0 {
			first = res.reply.Text
		}
		assert.Equal(t, first, res.reply.Text, "todas recebem a mesma resposta")
	}
	assert.Contains(t, first, "uso único")
	assert.EqualValues(t, 2, g.calls.Load(), "uma execução (proposta + fim), as reentregas não chamam o modelo")
	assert.EqualValues(t, 1, g.peak.Load())
	assert.Equal(t, 1, f.confirmations(p.id))
}

// Critério 3: textos diferentes da mesma conversa são tratados um de cada vez.
func TestDifferentMessagesOfSameConversationAreOrderedByReservation(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.patient(f.a, "Ana Lenta", f.phone(), false)
	g := newGate(func(ai.Request, string) *ai.Response { return endTurn() })
	o := f.orch(g)

	first := f.handleAsync(f.ctx, o, f.a.destination, p.phone, "slow um")
	assert.Equal(t, "slow um", recvT(t, g.entered))
	second := f.handleAsync(f.ctx, o, f.a.destination, p.phone, "slow dois")
	noneWithin(t, g.entered, 300*time.Millisecond, "a segunda mensagem espera a reserva da primeira")
	close(g.release)
	require.NoError(t, recvT(t, first).err)
	assert.Equal(t, "slow dois", recvT(t, g.entered), "só depois da primeira a segunda chama o modelo")
	require.NoError(t, recvT(t, second).err)
	assert.EqualValues(t, 1, g.peak.Load())
}

// Critério 3 (isolamento): conversas de clínicas diferentes, mesmo telefone,
// não se bloqueiam nem enxergam a reserva uma da outra.
func TestReservationIsolationBetweenClinics(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	phone := f.phone()
	a := f.patient(f.a, "Ana A", phone, false)
	b := f.patient(f.b, "Ana B", phone, false)
	g := newGate(proposeOnAgenda(f.slot()))
	o := f.orch(g)

	blocked := f.handleAsync(f.ctx, o, f.a.destination, a.phone, "slow agenda")
	recvT(t, g.entered)
	other := f.say(o, f.b.destination, b.phone, "oi")
	assert.Equal(t, msgHelp, other.Text, "a clínica B conclui com a conversa da A presa")
	tokenA, _, rowsA := f.leaseOf(f.a.clinicID)
	tokenB, _, rowsB := f.leaseOf(f.b.clinicID)
	require.Equal(t, 1, rowsA)
	require.Equal(t, 1, rowsB)
	assert.NotNil(t, tokenA)
	assert.Nil(t, tokenB)
	close(g.release)
	require.NoError(t, recvT(t, blocked).err)
	assert.Zero(t, f.confirmations(b.id))
}

// A posse de uma clínica não vale para a linha de outra, nem com o token certo.
func TestReservationTokenIsScopedToClinic(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	repo := NewRepository(f.pool)
	keyA := SessionKey{ClinicID: f.a.clinicID, Channel: channelName, Destination: f.a.destination, Phone: "11999990001"}
	keyB := SessionKey{ClinicID: f.b.clinicID, Channel: channelName, Destination: f.b.destination, Phone: "11999990001"}
	now := time.Now()
	rvA, sessA, err := repo.Reserve(f.ctx, keyA, now, time.Minute)
	require.NoError(t, err)
	rvB, _, err := repo.Reserve(f.ctx, keyB, now, time.Minute)
	require.NoError(t, err)

	forged := *rvA
	forged.clinic = f.b.clinicID // token e id da A, clínica da B
	assert.ErrorIs(t, forged.Renew(f.ctx, now, time.Minute), ErrSessionConflict)
	sessA.drop = true
	assert.ErrorIs(t, forged.Commit(f.ctx, sessA, now), ErrSessionConflict)
	_ = forged.Release(f.ctx)

	tokenA, _, _ := f.leaseOf(f.a.clinicID)
	tokenB, _, _ := f.leaseOf(f.b.clinicID)
	assert.Equal(t, rvA.token, *tokenA)
	assert.Equal(t, rvB.token, *tokenB)
	assert.Equal(t, 1, f.sessionCount(f.a.clinicID))
	assert.Equal(t, 1, f.sessionCount(f.b.clinicID))
}

// Critério 4: cercamento no repositório. Quem foi substituído não renova,
// não grava, não apaga e não libera a reserva do novo dono.
func TestRepositoryFencesReplacedOwner(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	repo := NewRepository(f.pool)
	key := SessionKey{ClinicID: f.a.clinicID, Channel: channelName, Destination: f.a.destination, Phone: "11999990002"}
	t0 := time.Now()
	old, oldSess, err := repo.Reserve(f.ctx, key, t0, time.Minute)
	require.NoError(t, err)

	_, _, err = repo.Reserve(f.ctx, key, t0.Add(30*time.Second), time.Minute)
	assert.ErrorIs(t, err, ErrSessionBusy, "reserva dentro do prazo")
	assert.NoError(t, old.Renew(f.ctx, t0.Add(30*time.Second), time.Minute), "dono atual renova")

	replacement, newSess, err := repo.Reserve(f.ctx, key, t0.Add(2*time.Minute), time.Minute)
	require.NoError(t, err, "reserva vencida pode ser tomada")
	assert.Greater(t, replacement.version, old.version)

	assert.ErrorIs(t, old.Renew(f.ctx, t0.Add(2*time.Minute), time.Minute), ErrSessionConflict)
	oldSess.awaitingName = true
	assert.ErrorIs(t, old.Commit(f.ctx, oldSess, t0.Add(2*time.Minute)), ErrSessionConflict)
	oldSess.drop = true
	assert.ErrorIs(t, old.Commit(f.ctx, oldSess, t0.Add(2*time.Minute)), ErrSessionConflict)
	require.NoError(t, old.Release(f.ctx))

	token, _, rows := f.leaseOf(f.a.clinicID)
	require.Equal(t, 1, rows)
	require.NotNil(t, token)
	assert.Equal(t, replacement.token, *token, "o Release do dono antigo não solta a reserva do novo")
	var awaiting bool
	require.NoError(t, f.env.Pool.QueryRow(f.ctx, `select awaiting_name from assist_sessions where clinic_id = $1`, f.a.clinicID).Scan(&awaiting))
	assert.False(t, awaiting, "o Commit obsoleto não gravou")

	require.NoError(t, replacement.Commit(f.ctx, newSess, t0.Add(2*time.Minute)))
	token, _, _ = f.leaseOf(f.a.clinicID)
	assert.Nil(t, token)
}

// Um dono vencido que ninguém substituiu ainda pode gravar: o estado não foi tocado.
func TestExpiredButUnreplacedOwnerCanStillCommit(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	repo := NewRepository(f.pool)
	key := SessionKey{ClinicID: f.a.clinicID, Channel: channelName, Destination: f.a.destination, Phone: "11999990003"}
	t0 := time.Now()
	rv, sess, err := repo.Reserve(f.ctx, key, t0, time.Minute)
	require.NoError(t, err)
	sess.awaitingName = true
	require.NoError(t, rv.Commit(f.ctx, sess, t0.Add(10*time.Minute)))
	var awaiting bool
	require.NoError(t, f.env.Pool.QueryRow(f.ctx, `select awaiting_name from assist_sessions where clinic_id = $1`, f.a.clinicID).Scan(&awaiting))
	assert.True(t, awaiting)
}

// A retenção não apaga sessão reservada e apaga a vencida sem reserva.
func TestDeleteExpiredSkipsActiveReservation(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	repo := NewRepository(f.pool)
	key := SessionKey{ClinicID: f.a.clinicID, Channel: channelName, Destination: f.a.destination, Phone: "11999990004"}
	t0 := time.Now()
	rv, _, err := repo.Reserve(f.ctx, key, t0, 5*time.Hour)
	require.NoError(t, err)

	late := t0.Add(3 * time.Hour) // sessão vencida (ociosidade e vida máxima), reserva ainda ativa
	require.NoError(t, repo.DeleteExpired(f.ctx, late))
	assert.Equal(t, 1, f.sessionCount(f.a.clinicID), "reserva ativa não é apagada")

	require.NoError(t, rv.Release(f.ctx))
	require.NoError(t, repo.DeleteExpired(f.ctx, late))
	assert.Zero(t, f.sessionCount(f.a.clinicID))

	// Reserva que venceu (worker morto) não segura a retenção.
	_, _, err = repo.Reserve(f.ctx, key, t0, time.Minute)
	require.NoError(t, err)
	require.NoError(t, repo.DeleteExpired(f.ctx, late))
	assert.Zero(t, f.sessionCount(f.a.clinicID))
}

// Critério 4: worker que reservou e sumiu não prende a conversa para sempre.
func TestCrashedWorkerReservationExpires(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	clock := newFakeClock()
	p := f.patient(f.a, "Ana Lenta", f.phone(), false)
	g := newGate(proposeOnAgenda(f.slot()))
	limits := Limits{MaxDuration: time.Second}
	short := f.orch(g, WithClock(clock.now), WithLimits(limits)) // só para esperar pouco a reserva ocupada
	o := f.orch(g, WithClock(clock.now))

	key := SessionKey{ClinicID: f.a.clinicID, Channel: channelName, Destination: f.a.destination, Phone: storedPhone(p.phone)}
	dead, deadSess, err := NewRepository(f.pool).Reserve(f.ctx, key, clock.now(), leaseTTL(limits.MaxDuration))
	require.NoError(t, err) // o worker some aqui: nunca grava nem libera

	_, err = short.Handle(f.ctx, Turn{Channel: channelName, Destination: f.a.destination, SenderPhone: p.phone, Text: "agenda"})
	assert.ErrorIs(t, err, ErrSessionBusy, "dentro do prazo da reserva, sem efeito")
	assert.Zero(t, g.calls.Load())
	assert.Zero(t, f.confirmations(p.id))

	clock.advance(leaseTTL(limits.MaxDuration) + time.Second)
	reply := f.say(o, f.a.destination, p.phone, "agenda")
	assert.Contains(t, reply.Text, "uso único", "depois do prazo a conversa volta")
	assert.Equal(t, 1, f.confirmations(p.id))

	// Se o worker "morto" voltasse, seria recusado.
	assert.ErrorIs(t, dead.Commit(f.ctx, deadSess, clock.now()), ErrSessionConflict)
	token, _, _ := f.leaseOf(f.a.clinicID)
	assert.Nil(t, token)
}

// Critério 4: o worker morre depois de consumir a confirmação e antes do
// Commit. A operação não é reaplicada.
func TestWorkerDeathAfterConfirmationNeverReappliesOperation(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.patient(f.a, "Ana Lenta", f.phone(), false)
	g := newGate(proposeOnAgenda(f.slot()))
	o := f.orch(g)
	require.Contains(t, f.say(o, f.a.destination, p.phone, "agenda").Text, "uso único")

	var confirmationID uuid.UUID
	require.NoError(t, f.pool.QueryRow(f.ctx, `select id from self_service_confirmations where patient_id = $1`, p.id).Scan(&confirmationID))
	res, err := f.svc.Resolve(f.ctx, channelName, f.a.destination, p.phone, "")
	require.NoError(t, err)
	require.Equal(t, selfschedule.Identified, res.Outcome)
	_, err = f.svc.Confirm(f.ctx, res.Identity, confirmationID) // o worker morreu logo depois disto
	require.NoError(t, err)
	require.Equal(t, 1, f.activeAppointments(p.id))

	again := f.say(o, f.a.destination, p.phone, "sim")
	assert.Contains(t, again.Text, "já foi usada")
	assert.Equal(t, 1, f.activeAppointments(p.id), "nenhuma consulta duplicada")
}

// Critério 4: timeout, falha, cancelamento e pânico não deixam a conversa
// reservada, e a resposta calculada é gravada com contexto destacado.
func TestTimeoutFailureCancelAndPanicReleaseReservation(t *testing.T) {
	t.Parallel()
	t.Run("timeout do Generate", func(t *testing.T) {
		t.Parallel()
		f := newFixture(t)
		p := f.patient(f.a, "Ana Lenta", f.phone(), false)
		g := newGate(proposeOnAgenda(f.slot()))
		o := f.orch(g, WithLimits(Limits{MaxDuration: time.Second}))
		reply := f.say(o, f.a.destination, p.phone, "slow agenda")
		assert.Equal(t, OutcomeHandoff, reply.Outcome)
		assert.Equal(t, msgUnsafe, reply.Text)
		token, _, rows := f.leaseOf(f.a.clinicID)
		assert.Equal(t, 1, rows)
		assert.Nil(t, token)
		calls := g.calls.Load()
		again := f.say(o, f.a.destination, p.phone, "slow agenda")
		assert.Equal(t, reply, again, "a reentrega idêntica recebe a resposta gravada")
		assert.Equal(t, calls, g.calls.Load())
		assert.Zero(t, f.confirmations(p.id))
	})
	t.Run("erro do provedor", func(t *testing.T) {
		t.Parallel()
		f := newFixture(t)
		p := f.patient(f.a, "Ana Lenta", f.phone(), false)
		o := f.orch(scripted{fn: func(ai.Request) (*ai.Response, error) { return nil, errors.New("boom") }})
		reply := f.say(o, f.a.destination, p.phone, "oi")
		assert.Equal(t, OutcomeHandoff, reply.Outcome)
		token, _, _ := f.leaseOf(f.a.clinicID)
		assert.Nil(t, token)
	})
	t.Run("cancelamento do chamador", func(t *testing.T) {
		t.Parallel()
		f := newFixture(t)
		p := f.patient(f.a, "Ana Lenta", f.phone(), false)
		g := newGate(proposeOnAgenda(f.slot()))
		o := f.orch(g)
		ctx, cancel := context.WithCancel(f.ctx)
		defer cancel()
		done := f.handleAsync(ctx, o, f.a.destination, p.phone, "slow agenda")
		recvT(t, g.entered)
		cancel()
		res := recvT(t, done)
		require.NoError(t, res.err)
		assert.Equal(t, OutcomeHandoff, res.reply.Outcome)
		token, _, _ := f.leaseOf(f.a.clinicID)
		assert.Nil(t, token, "cancelar não deixa a reserva presa")
		var fp string
		require.NoError(t, f.pool.QueryRow(f.ctx, `select last_message_sha256 from assist_sessions where clinic_id = $1`, f.a.clinicID).Scan(&fp))
		assert.Equal(t, messageFingerprint("slow agenda"), fp, "a resposta foi gravada mesmo com o contexto cancelado")
		assert.Zero(t, f.confirmations(p.id))
	})
	t.Run("pânico no provedor", func(t *testing.T) {
		t.Parallel()
		f := newFixture(t)
		p := f.patient(f.a, "Ana Lenta", f.phone(), false)
		o := f.orch(scripted{fn: func(ai.Request) (*ai.Response, error) { panic("provedor quebrou") }})
		func() {
			defer func() { assert.NotNil(t, recover()) }()
			_, _ = o.Handle(f.ctx, Turn{Channel: channelName, Destination: f.a.destination, SenderPhone: p.phone, Text: "oi"})
		}()
		token, _, rows := f.leaseOf(f.a.clinicID)
		assert.Equal(t, 1, rows)
		assert.Nil(t, token, "o defer devolve a reserva mesmo em pânico")
		assert.Equal(t, msgHelp, f.say(o2(f), f.a.destination, p.phone, "oi").Text, "a conversa segue funcionando")
	})
}

func o2(f *fixture) *Orchestrator { return f.orch(f.silent()) }

// A espera por uma conversa ocupada termina com ErrSessionBusy no prazo da
// mensagem e sem efeito, e uma mensagem de outra conversa nunca espera.
func TestBusyConversationTimesOutWithoutEffect(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.patient(f.a, "Ana Lenta", f.phone(), false)
	q := f.patient(f.a, "Bia Livre", f.phone(), false)
	g := newGate(proposeOnAgenda(f.slot()))
	short := f.orch(g, WithLimits(Limits{MaxDuration: time.Second}))
	o := f.orch(g)
	// Reserva externa (outro processo) cobrindo a conversa de p.
	key := SessionKey{ClinicID: f.a.clinicID, Channel: channelName, Destination: f.a.destination, Phone: storedPhone(p.phone)}
	rv, _, err := NewRepository(f.pool).Reserve(f.ctx, key, time.Now(), time.Minute)
	require.NoError(t, err)

	start := time.Now()
	_, err = short.Handle(f.ctx, Turn{Channel: channelName, Destination: f.a.destination, SenderPhone: p.phone, Text: "agenda"})
	assert.ErrorIs(t, err, ErrSessionBusy)
	assert.GreaterOrEqual(t, time.Since(start), 800*time.Millisecond, "esperou até o prazo da mensagem")
	assert.Zero(t, g.calls.Load())

	assert.Equal(t, msgHelp, f.say(o, f.a.destination, q.phone, "oi").Text, "outra conversa não espera")
	require.NoError(t, rv.Release(f.ctx))
	assert.Contains(t, f.say(o, f.a.destination, p.phone, "agenda").Text, "uso único")
}
