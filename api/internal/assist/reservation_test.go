package assist

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jardelkuhnen/odontoluna/api/internal/ai"
	"github.com/jardelkuhnen/odontoluna/api/internal/selfschedule"
)

func TestLeaseTTL(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		max  time.Duration
		want time.Duration
	}{
		{"padrão", 20 * time.Second, 35 * time.Second},
		{"curto", 300 * time.Millisecond, 15*time.Second + 300*time.Millisecond},
		{"zero fica só a folga", 0, 15 * time.Second},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tc.want, leaseTTL(tc.max))
		})
	}
	assert.Greater(t, leaseTTL(defaultMaxDuration), defaultMaxDuration+finalizeTimeout,
		"a reserva precisa cobrir o processamento e a finalização")
}

func TestReserveBackoff(t *testing.T) {
	t.Parallel()
	tests := []struct {
		attempt int
		want    time.Duration
	}{
		{-3, 20 * time.Millisecond},
		{0, 20 * time.Millisecond},
		{1, 40 * time.Millisecond},
		{2, 80 * time.Millisecond},
		{3, 160 * time.Millisecond},
		{4, 250 * time.Millisecond},
		{5, 250 * time.Millisecond},
		{1000, 250 * time.Millisecond},
	}
	for _, tc := range tests {
		assert.Equal(t, tc.want, reserveBackoff(tc.attempt), "tentativa %d", tc.attempt)
	}
}

func TestSameIdentity(t *testing.T) {
	t.Parallel()
	c1, c2, p1, p2 := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	tests := []struct {
		name           string
		ca, pa, cb, pb uuid.UUID
		want           bool
	}{
		{"igual", c1, p1, c1, p1, true},
		{"outro paciente", c1, p1, c1, p2, false},
		{"outra clínica", c1, p1, c2, p1, false},
		{"sem paciente", c1, uuid.Nil, c1, uuid.Nil, false},
		{"sem clínica", uuid.Nil, p1, uuid.Nil, p1, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tc.want, sameIdentity(tc.ca, tc.pa, tc.cb, tc.pb))
		})
	}
}

func TestChecksNilSafe(t *testing.T) {
	t.Parallel()
	var nilChecks *checks
	assert.NoError(t, nilChecks.checkLease(context.Background()))
	assert.NoError(t, nilChecks.checkIdentity(context.Background(), selfschedule.Identity{}))
	empty := &checks{}
	assert.NoError(t, empty.checkLease(context.Background()))
	assert.NoError(t, empty.checkIdentity(context.Background(), selfschedule.Identity{}))

	boom := errors.New("boom")
	full := &checks{
		lease:    func(context.Context) error { return boom },
		identity: func(context.Context, selfschedule.Identity) error { return errIdentityChanged },
	}
	assert.ErrorIs(t, full.checkLease(context.Background()), boom)
	assert.ErrorIs(t, full.checkIdentity(context.Background(), selfschedule.Identity{}), errIdentityChanged)
}

func newUnitOrchestrator(t *testing.T, p ai.Provider) *Orchestrator {
	t.Helper()
	o, err := New(fixed(p), &selfschedule.Service{}, &Repository{})
	require.NoError(t, err)
	return o
}

func TestConfirmDoesNotActWithoutReservation(t *testing.T) {
	t.Parallel()
	// schedule é um Service zerado: se Confirm fosse chamado, entraria em pânico.
	o := newUnitOrchestrator(t, scripted{})
	sess := &session{pending: &selfschedule.Proposal{
		ConfirmationID: uuid.New(), ExpiresAt: o.now().Add(time.Minute),
	}}
	lost := &checks{lease: func(context.Context) error { return ErrSessionConflict }}
	reply, err := o.confirm(context.Background(), sess, selfschedule.Identity{}, lost)
	assert.ErrorIs(t, err, ErrSessionConflict)
	assert.Equal(t, Reply{}, reply)
}

func TestConfirmExpiredSkipsLeaseCheck(t *testing.T) {
	t.Parallel()
	o := newUnitOrchestrator(t, scripted{})
	sess := &session{pending: &selfschedule.Proposal{ExpiresAt: o.now().Add(-time.Second)}}
	called := false
	ck := &checks{lease: func(context.Context) error { called = true; return nil }}
	reply, err := o.confirm(context.Background(), sess, selfschedule.Identity{}, ck)
	require.NoError(t, err)
	assert.Equal(t, msgExpired, reply.Text)
	assert.False(t, called, "proposta vencida não precisa de reserva")
}

func toolTurn() scripted {
	return scripted{fn: func(ai.Request) (*ai.Response, error) {
		return &ai.Response{
			StopReason: ai.StopToolUse,
			ToolCalls:  []ai.ToolCall{{ID: "c1", Name: toolNextAppointment, Arguments: []byte(`{}`)}},
		}, nil
	}}
}

func TestConverseStopsBeforeActingWhenReservationLost(t *testing.T) {
	t.Parallel()
	o := newUnitOrchestrator(t, toolTurn())
	sess := &session{}
	ck := &checks{lease: func(context.Context) error { return ErrSessionConflict }}
	reply, err := o.converse(context.Background(), sess, selfschedule.Identity{}, "oi", ck)
	assert.ErrorIs(t, err, ErrSessionConflict)
	assert.Equal(t, Reply{}, reply)
	assert.Empty(t, sess.results, "nenhuma chamada executada")
	assert.Len(t, sess.messages, 1, "só a mensagem do paciente; a resposta obsoleta do modelo não entra")
}

func TestConverseIdentityChangedHandsOff(t *testing.T) {
	t.Parallel()
	o := newUnitOrchestrator(t, toolTurn())
	sess := &session{pending: &selfschedule.Proposal{ConfirmationID: uuid.New()}}
	ck := &checks{identity: func(context.Context, selfschedule.Identity) error { return errIdentityChanged }}
	reply, err := o.converse(context.Background(), sess, selfschedule.Identity{}, "oi", ck)
	require.NoError(t, err)
	assert.Equal(t, Reply{Text: msgHandoff, Outcome: OutcomeHandoff}, reply)
	assert.True(t, sess.drop)
	assert.Nil(t, sess.pending)
	assert.Empty(t, sess.results)
}

func TestConverseIdentityCheckFailurePropagates(t *testing.T) {
	t.Parallel()
	o := newUnitOrchestrator(t, toolTurn())
	boom := errors.New("db down")
	ck := &checks{identity: func(context.Context, selfschedule.Identity) error { return boom }}
	sess := &session{}
	_, err := o.converse(context.Background(), sess, selfschedule.Identity{}, "oi", ck)
	assert.ErrorIs(t, err, boom)
	assert.False(t, sess.drop)
}

func TestConverseChecksRunBeforeEveryExecution(t *testing.T) {
	t.Parallel()
	o := newUnitOrchestrator(t, toolTurn())
	var order []string
	ck := &checks{
		lease:    func(context.Context) error { order = append(order, "lease"); return nil },
		identity: func(context.Context, selfschedule.Identity) error { order = append(order, "identity"); return nil },
	}
	sess := &session{}
	_, err := o.converse(context.Background(), sess, selfschedule.Identity{}, "oi", ck)
	require.NoError(t, err)
	require.GreaterOrEqual(t, len(order), 2)
	assert.Equal(t, []string{"lease", "identity"}, order[:2], "reserva primeiro, depois a identidade")
	assert.Zero(t, len(order)%2, "os dois checks rodam juntos a cada resposta com chamadas")
}

func TestConverseCancelledAfterGenerateDoesNotAct(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(context.Background())
	p := scripted{fn: func(ai.Request) (*ai.Response, error) {
		cancel() // o contexto vence enquanto o modelo respondia
		return toolTurn().fn(ai.Request{})
	}}
	o := newUnitOrchestrator(t, p)
	leaseCalled := false
	ck := &checks{lease: func(context.Context) error { leaseCalled = true; return nil }}
	sess := &session{}
	reply, err := o.converse(ctx, sess, selfschedule.Identity{}, "oi", ck)
	require.NoError(t, err)
	assert.Equal(t, OutcomeHandoff, reply.Outcome)
	assert.False(t, leaseCalled)
	assert.Empty(t, sess.results)
}
